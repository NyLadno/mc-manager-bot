package docker

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/domain"
	"github.com/moby/moby/client"
	"github.com/moby/moby/api/pkg/stdcopy"
)

type Client struct {
	cli *client.Client
	createMu sync.Mutex
}

const managedLabel = "managed-by"
const managedLabelValue = "mc-bot"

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
	list, err := c.cli.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", managedLabel+"="+managedLabelValue),
	})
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
			ID:        item.ID,
			Name:      name,
			Status:    item.Status,
			IsRunning: item.State == "running",
		})
	}

	return srevers, nil
}

func (c *Client) GetStatus(ctx context.Context, containerName string) (domain.ServerStatus, error) {
	info, err := c.inspectManaged(ctx, containerName)
	if err != nil {
		return domain.ServerStatus{}, err
	}

	//привел к типу string
	status := string(info.Container.State.Status)
	//убрал лишний слэш
	name := strings.TrimPrefix(info.Container.Name, "/")

	startedAt, _ := time.Parse(time.RFC3339Nano, info.Container.State.StartedAt)

	var players []domain.Player
	playersAvailable := false
	if info.Container.State.Running && !startedAt.IsZero() {
		players, err = c.players(ctx, info.Container.ID, startedAt, info.Container.Config.Tty)
		playersAvailable = err == nil
	}

	return domain.ServerStatus{
		Players: players,
		PlayersAvailable: playersAvailable,
		StartedAt: startedAt,
		ID:        info.Container.ID,
		Name:      name,
		Status:    status,
		IsRunning: info.Container.State.Running,
	}, nil
}

func (c *Client) inspectManaged(ctx context.Context, containerName string) (client.ContainerInspectResult, error) {
	info, err := c.cli.ContainerInspect(ctx, containerName, client.ContainerInspectOptions{})
	if err != nil {
		return info, err
	}
	if info.Container.Config == nil || info.Container.Config.Labels[managedLabel] != managedLabelValue {
		return client.ContainerInspectResult{}, fmt.Errorf("нет доступа к контейнеру %s", containerName)
	}
	return info, nil
}

func (c *Client) Start(ctx context.Context, containerName string) error {
	info, err := c.inspectManaged(ctx, containerName)
	if err != nil {
		return err
	}
	_, err = c.cli.ContainerStart(ctx, info.Container.ID, client.ContainerStartOptions{})
	if err != nil {
		return fmt.Errorf("Ошибка при запуске контейнера %v", err)
	}

	return nil
}
func (c *Client) Stop(ctx context.Context, containerName string) error {
	info, err := c.inspectManaged(ctx, containerName)
	if err != nil {
		return err
	}
	timeOut := 60

	_, err = c.cli.ContainerStop(ctx, info.Container.ID, client.ContainerStopOptions{Timeout: &timeOut})
	if err != nil {
		return fmt.Errorf("Ошибка при остановке контейнера %v", err)
	}

	return nil
}


var playerEvent = regexp.MustCompile(`^\S+ \[([0-9]{2}:[0-9]{2}:[0-9]{2})( INFO)?\]( \[Server thread/INFO\])?(( \([^)]+\)| \[[^]]+\])?: | \([^)]+\) )(?:System chat: )?([A-Za-z0-9_]{1,16}) (joined|left) the game(\s|$)`)

// События входа и выхода берём из журнала текущего запуска контейнера.
func (c *Client) players(ctx context.Context, id string, startedAt time.Time, tty bool) ([]domain.Player, error) {
	logs, err := c.cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Timestamps: true,
		Since: startedAt.Format(time.RFC3339Nano),
	})
	if err != nil {
		return nil, err
	}
	defer logs.Close()

	return playersFromDockerLogs(logs, tty)
}

func playersFromDockerLogs(logs io.Reader, tty bool) ([]domain.Player, error) {
	if tty {
		return playersFromLogs(logs)
	}
	reader, writer := io.Pipe()
	defer reader.Close()
	go func() {
		err := copyDockerLogs(writer, logs)
		writer.CloseWithError(err)
	}()
	return playersFromLogs(reader)
}

func copyDockerLogs(dst io.Writer, src io.Reader) error {
	var header [8]byte
	buffer := make([]byte, 32*1024)
	for {
		_, err := io.ReadFull(src, header[:])
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header[0] > 2 {
			return fmt.Errorf("неверный поток журнала Docker: %d", header[0])
		}
		size := int64(binary.BigEndian.Uint32(header[4:]))
		n, err := io.CopyBuffer(dst, io.LimitReader(src, size), buffer)
		if err != nil {
			return err
		}
		if n != size {
			return io.ErrUnexpectedEOF
		}
	}
}

func playersFromLogs(logs io.Reader) ([]domain.Player, error) {
	players := make(map[string]time.Time)
	scanner := bufio.NewScanner(logs)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		match := playerEvent.FindStringSubmatch(line)
		if len(match) == 0 {
			continue
		}
		timestamp, _, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		joinedAt, err := time.Parse(time.RFC3339Nano, timestamp)
		if err != nil {
			continue
		}
		if match[7] == "joined" {
			players[match[6]] = joinedAt
		} else {
			delete(players, match[6])
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	result := make([]domain.Player, 0, len(players))
	for name, joinedAt := range players {
		result = append(result, domain.Player{Name: name, JoinedAt: joinedAt})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

// Следим за новыми событиями, не перечитывая журнал каждую секунду.
func (c *Client) WatchServer(ctx context.Context, containerName string, changes chan<- struct{}) error {
	info, err := c.inspectManaged(ctx, containerName)
	if err != nil {
		return err
	}
	if info.Container.State == nil || !info.Container.State.Running {
		return nil
	}
	logs, err := c.cli.ContainerLogs(ctx, info.Container.ID, client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Timestamps: true, Follow: true, Tail: "0",
	})
	if err != nil {
		return err
	}
	defer logs.Close()

	var reader io.Reader = logs
	if !info.Container.Config.Tty {
		pipeReader, pipeWriter := io.Pipe()
		defer pipeReader.Close()
		go func() {
			_, err := stdcopy.StdCopy(pipeWriter, pipeWriter, logs)
			pipeWriter.CloseWithError(err)
		}()
		reader = pipeReader
	}

	// После переподключения сверяем состояние, чтобы не потерять события.
	select {
	case changes <- struct{}{}:
	default:
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		if playerEvent.MatchString(scanner.Text()) {
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	}
	if ctx.Err() == nil {
		select {
		case changes <- struct{}{}:
		default:
		}
	}
	return scanner.Err()
}
