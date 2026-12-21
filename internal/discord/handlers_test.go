package discord

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func TestStatusButtons(t *testing.T) {
	tests := []struct {
		name    string
		status  domain.ServerStatus
		buttons []discordgo.MessageComponent
	}{
		{
			name:   "stopped with short ID",
			status: domain.ServerStatus{ID: "short"},
			buttons: []discordgo.MessageComponent{
				discordgo.Button{Label: "Запустить", Style: discordgo.SuccessButton, CustomID: "status:start:short"},
			},
		},
		{
			name:   "running with long ID",
			status: domain.ServerStatus{ID: "123456789012345", IsRunning: true},
			buttons: []discordgo.MessageComponent{
				discordgo.Button{Label: "Остановить", Style: discordgo.DangerButton, CustomID: "status:stop:123456789012"},
				discordgo.Button{Label: "Обновить", Style: discordgo.SecondaryButton, CustomID: "status:refresh:123456789012"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := []discordgo.MessageComponent{discordgo.ActionsRow{Components: tt.buttons}}
			if got := statusButtons(tt.status); !reflect.DeepEqual(got, want) {
				t.Fatalf("statusButtons() = %#v, want %#v", got, want)
			}
		})
	}
}

func TestStatusUpdates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time)
	syncTicks := make(chan time.Time)
	changes := make(chan struct{}, 1)
	type result struct {
		status domain.ServerStatus
		err    error
		calls  int
	}
	rendered := make(chan result)
	done := make(chan struct{})
	started := time.Now().Add(-time.Hour)
	joined := time.Now().Add(-time.Minute)
	initial := domain.ServerStatus{ID: "one", IsRunning: true, StartedAt: started, PlayersAvailable: true, Players: []domain.Player{{Name: "Alex", JoinedAt: joined}}}
	go func() {
		defer close(done)
		calls := 0
		runStatusUpdates(ctx, initial, ticks, syncTicks, changes,
			func(context.Context) (domain.ServerStatus, error) {
				calls++
				switch calls {
				case 1:
					return domain.ServerStatus{ID: "one", IsRunning: false}, nil
				case 2:
					return domain.ServerStatus{}, errors.New("sync failed")
				default:
					return domain.ServerStatus{ID: "one", IsRunning: true, StartedAt: started.Add(time.Minute)}, nil
				}
			},
			func(status domain.ServerStatus, err error) error {
				rendered <- result{status, err, calls}
				return nil
			})
	}()
	defer func() { cancel(); <-done }()

	ticks <- time.Now()
	r := <-rendered
	if r.calls != 0 || !reflect.DeepEqual(r.status, initial) {
		t.Fatalf("tick requested new status or changed snapshot: %+v", r)
	}
	embed := statusEmbed(r.status)
	if !strings.Contains(embed.Description, "**Работает:** 01:") || !strings.Contains(embed.Description, "Alex") {
		t.Fatalf("missing calculated timers: %s", embed.Description)
	}
	changes <- struct{}{}
	r = <-rendered
	if r.calls != 1 || r.status.IsRunning {
		t.Fatalf("event did not synchronize stopped status: %+v", r)
	}
	syncTicks <- time.Now()
	r = <-rendered
	if r.calls != 2 || r.err == nil {
		t.Fatalf("periodic sync did not report failure: %+v", r)
	}
	ticks <- time.Now()
	r = <-rendered
	if r.calls != 2 || r.err == nil {
		t.Fatalf("tick hid failed synchronization: %+v", r)
	}
	syncTicks <- time.Now()
	r = <-rendered
	if r.calls != 3 || r.err != nil || !r.status.IsRunning || !r.status.StartedAt.Equal(started.Add(time.Minute)) {
		t.Fatalf("periodic sync did not recover restarted server: %+v", r)
	}
}

func TestStatusUpdatesChangeDuringSyncAndCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	changes := make(chan struct{}, 1)
	started := make(chan int)
	release := make(chan struct{})
	rendered := make(chan int)
	done := make(chan struct{})
	go func() {
		defer close(done)
		calls := 0
		runStatusUpdates(ctx, domain.ServerStatus{}, nil, nil, changes,
			func(ctx context.Context) (domain.ServerStatus, error) {
				calls++
				started <- calls
				select {
				case <-release:
					return domain.ServerStatus{}, nil
				case <-ctx.Done():
					return domain.ServerStatus{}, ctx.Err()
				}
			},
			func(domain.ServerStatus, error) error {
				rendered <- calls
				return nil
			})
	}()
	changes <- struct{}{}
	<-started
	changes <- struct{}{}
	release <- struct{}{}
	if calls := <-rendered; calls != 1 {
		t.Fatalf("unexpected first render: %d", calls)
	}
	if calls := <-started; calls != 2 {
		t.Fatalf("change during sync did not trigger another sync: %d", calls)
	}
	cancel()
	<-done
}
