package docker

import (
	"context"
	"fmt"
	"strings"

	"github.com/NyLadno/mc-manager-bot/internal/domain"
	"github.com/moby/moby/client"
)

type Client struct {
	cli *client.Client
}

func New() (*Client, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	return &Client{cli: cli}, nil
}

func (c *Client) Close() error {
	return c.cli.Close()
}

func (c *Client) List(ctx context.Context) ([]domain.ServerStatus, error) {
	list, err := c.cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}

	srevers := []domain.ServerStatus{}


	for _, item := range list.Items {
		name := ""
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		srevers = append(srevers, domain.ServerStatus{
			Name:      name,
			Status:    item.Status,
			IsRunning: item.State == "running",
		})
	}

	return srevers, nil
}

func (c *Client) GetStatus(ctx context.Context, containerName string) (domain.ServerStatus, error) {
	info, err := c.cli.ContainerInspect(ctx, containerName, client.ContainerInspectOptions{
		Size: false,
	})
	if err != nil {
		return domain.ServerStatus{}, fmt.Errorf("Ошикаб %w", err)
	}

	//привел к типу string
	status := string(info.Container.State.Status)
	//убрал лишний слэш
	name := strings.TrimPrefix(info.Container.Name, "/")

	return domain.ServerStatus{
		Name:      name,
		Status:    status,
		IsRunning: info.Container.State.Running,
	}, nil
}

func (c *Client) Start(ctx context.Context, containerName string) error {
	_, err := c.cli.ContainerStart(ctx, containerName, client.ContainerStartOptions{})
	if err != nil {
		return fmt.Errorf("Ошибка при запуске контейнера %v", err)
	}

	return nil
}
func (c *Client) Stop(ctx context.Context, containerName string) error {
	timeOut := 60

	_, err := c.cli.ContainerStop(ctx, containerName, client.ContainerStopOptions{Timeout: &timeOut})
	if err != nil {
		return fmt.Errorf("Ошибка при остановке контейнера %v", err)
	}

	return nil
}
