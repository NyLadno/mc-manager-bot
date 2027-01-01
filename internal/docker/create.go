package docker

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

var ansiPattern = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
var httpStatusPattern = regexp.MustCompile(`(?i)(?:http(?:/[0-9.]+)?|status|response|code)[^0-9\r\n]{0,30}([45][0-9]{2})\b`)
var networkErrorPattern = regexp.MustCompile(`(?i)timeout|timed out|connection refused|no such host|\beof\b`)

func installerError(output, loader, version string) error {
	// убираем цвета из логов перед поиском ошибок
	output = ansiPattern.ReplaceAllString(output, "")
	match := httpStatusPattern.FindStringSubmatch(output)
	if len(match) > 1 {
		status, _ := strconv.Atoi(match[1])
		if status == 404 {
			return fmt.Errorf("Нет версии %s %s", loader, version)
		}

		if status == 403 || status == 451 || status == 407 || status == 429 || status >= 500 && status <= 599 {
			return fmt.Errorf("Сервер загрузчика отдал %d включи VPN в режиме TUN", status)
		}
	}

	if networkErrorPattern.MatchString(output) {
		return fmt.Errorf("не удалось подключиться к серверу загрузчика, проверь сеть или включи VPN в режиме TUN")
	}

	return nil
}

func (c *Client) Create(ctx context.Context, loader, version, name string, java int) (int, error) {
	c.createMu.Lock()
	defer c.createMu.Unlock()

	_, err := c.cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err == nil {
		return 0, fmt.Errorf("контейнер %s уже существует", name)
	}
	if !errdefs.IsNotFound(err) {
		return 0, err
	}

	image := fmt.Sprintf("itzg/minecraft-server:java%d", java)
	_, err = c.cli.ImageInspect(ctx, image)
	if err != nil {
		if !errdefs.IsNotFound(err) {
			return 0, err
		}

		pull, err := c.cli.ImagePull(ctx, image, client.ImagePullOptions{})
		if err != nil {
			return 0, fmt.Errorf("не удалось скачать образ: %w", err)
		}
		defer pull.Close()

		err = pull.Wait(ctx)
		if err != nil {
			return 0, fmt.Errorf("не удалось скачать образ: %w", err)
		}
	}

	list, err := c.cli.ContainerList(ctx, client.ContainerListOptions{
		All: true,
	})
	if err != nil {
		return 0, err
	}

	used := map[string]bool{}
	for _, item := range list.Items {
		info, err := c.cli.ContainerInspect(ctx, item.ID, client.ContainerInspectOptions{})
		if err != nil {
			return 0, err
		}

		if info.Container.HostConfig != nil {
			for _, bindings := range info.Container.HostConfig.PortBindings {
				for _, binding := range bindings {
					if binding.HostPort != "" {
						used[binding.HostPort] = true
					}
				}
			}
		}
	}

	port := 0
	for candidate := 25565; candidate <= 65535; candidate++ {
		if used[strconv.Itoa(candidate)] {
			continue
		}

		listener, err := net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(candidate)))
		if err != nil {
			continue
		}
		listener.Close()

		port = candidate
		break
	}

	if port == 0 {
		return 0, fmt.Errorf("не удалось найти свободный порт")
	}

	containerPort := network.MustParsePort("25565/tcp")
	env := []string{"EULA=TRUE", "TYPE=" + loader, "VERSION=" + version}

	if loader == "FORGE" {
		env = append(env, "FORGE_VERSION=latest")
	}

	volumeName := "mc-data-" + name
	creationID := rand.Text()
	volume, err := c.cli.VolumeCreate(ctx, client.VolumeCreateOptions{
		Name: volumeName,
		Labels: map[string]string{
			managedLabel:      managedLabelValue,
			"mc-bot-creation": creationID,
		},
	})
	if err != nil {
		return 0, fmt.Errorf("не удалось создать том: %w", err)
	}

	// не трогаем чужой том с таким же именем
	if volume.Volume.Name != volumeName || volume.Volume.Labels["mc-bot-creation"] != creationID {
		return 0, fmt.Errorf("том %s уже существует", volumeName)
	}

	created := false
	setupID := ""
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if setupID != "" {
			_, err := c.cli.ContainerRemove(cleanupCtx, setupID, client.ContainerRemoveOptions{
				Force:         true,
				RemoveVolumes: false,
			})
			if err != nil {
				log.Printf("Не удалось удалить контейнер установки %s: %v", setupID, err)
			}
		}

		if !created {
			current, err := c.cli.VolumeInspect(cleanupCtx, volumeName, client.VolumeInspectOptions{})
			if err != nil {
				log.Printf("Не удалось проверить том %s: %v", volumeName, err)
			}
			if err == nil && current.Volume.Labels["mc-bot-creation"] == creationID {
				_, err = c.cli.VolumeRemove(cleanupCtx, volumeName, client.VolumeRemoveOptions{
					Force: true,
				})
				if err != nil {
					log.Printf("Не удалось удалить том %s: %v", volumeName, err)
				}
			}
		}
	}()

	setup, err := c.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config: &container.Config{
			Image: image,
			Env:   append(env, "SETUP_ONLY=TRUE"),
			Tty:   true,
		},
		HostConfig: &container.HostConfig{
			Binds: []string{volumeName + ":/data"},
		},
	})
	if err != nil {
		return 0, fmt.Errorf("не удалось начать установку: %w", err)
	}
	setupID = setup.ID

	_, err = c.cli.ContainerStart(ctx, setup.ID, client.ContainerStartOptions{})
	if err != nil {
		return 0, fmt.Errorf("не удалось начать установку: %w", err)
	}

	wait := c.cli.ContainerWait(ctx, setup.ID, client.ContainerWaitOptions{})
	select {
	case err := <-wait.Error:
		return 0, fmt.Errorf("установка не завершилась: %w", err)
	case <-ctx.Done():
		return 0, fmt.Errorf("установка не завершилась: %w", ctx.Err())
	case result := <-wait.Result:
		if result.StatusCode != 0 || result.Error != nil {
			logs, logErr := c.cli.ContainerLogs(ctx, setup.ID, client.ContainerLogsOptions{
				ShowStdout: true,
				ShowStderr: true,
				Tail:       "100",
			})
			if logErr == nil {
				defer logs.Close()
				data, _ := io.ReadAll(io.LimitReader(logs, 256*1024))

				err = installerError(string(data), loader, version)
				if err != nil {
					return 0, err
				}

				log.Printf("Ошибка установки %s: %s", name, strings.TrimSpace(string(data)))
			}

			return 0, fmt.Errorf("установка не завершилась. Проверь логи бота")
		}
	}

	_, err = c.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image: image,
			Env:   env,
			Labels: map[string]string{
				managedLabel: managedLabelValue,
			},
			ExposedPorts: network.PortSet{containerPort: {}},
			Tty:          true,
			OpenStdin:    true,
		},
		HostConfig: &container.HostConfig{
			Binds: []string{volumeName + ":/data"},
			PortBindings: network.PortMap{
				containerPort: {
					{
						HostPort: strconv.Itoa(port),
					},
				},
			},
		},
	})
	if err != nil {
		return 0, fmt.Errorf("не удалось создать контейнер: %w", err)
	}

	created = true
	return port, nil
}
