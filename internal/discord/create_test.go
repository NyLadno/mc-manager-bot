package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/domain"
	"github.com/NyLadno/mc-manager-bot/internal/service"
	"github.com/bwmarrin/discordgo"
)

type createTransport func(*http.Request) (*http.Response, error)

func (f createTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCreateAccessAndRequiredOptions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		roles   []string
		options []*discordgo.ApplicationCommandInteractionDataOption
		want    string
	}{
		{
			"без роли",
			nil,
			nil,
			"Команда доступна только администратору",
		},
		{
			"нет загрузчика",
			[]string{"admin"},
			nil,
			"Ты не указал загрузчик",
		},
		{
			"нет версии",
			[]string{"admin"},
			[]*discordgo.ApplicationCommandInteractionDataOption{
				{
					Name:  "loader",
					Type:  discordgo.ApplicationCommandOptionString,
					Value: "FORGE",
				},
			},
			"Ты не указал версию Minecraft",
		},
		{
			"нет имени",
			[]string{"admin"},
			[]*discordgo.ApplicationCommandInteractionDataOption{
				{
					Name:  "loader",
					Type:  discordgo.ApplicationCommandOptionString,
					Value: "FORGE",
				},
				{
					Name:  "version",
					Type:  discordgo.ApplicationCommandOptionString,
					Value: "1.20.1",
				},
			},
			"Ты не указал имя контейнера",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, err := discordgo.New("Bot test")
			if err != nil {
				t.Fatal(err)
			}
			var responses []string
			session.Client = &http.Client{
				Transport: createTransport(func(r *http.Request) (*http.Response, error) {
					body, _ := io.ReadAll(r.Body)
					responses = append(responses, string(body))
					if r.Method == http.MethodPatch {
						return &http.Response{
							StatusCode: 200,
							Header:     make(http.Header),
							Body:       io.NopCloser(strings.NewReader(`{}`)),
						}, nil
					}
					return &http.Response{
						StatusCode: 204,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				}),
			}
			bot := &Bot{
				adminRoleID: "admin",
			}
			bot.onInteractionCreate(session, &discordgo.InteractionCreate{
				Interaction: &discordgo.Interaction{
					Type:  discordgo.InteractionApplicationCommand,
					ID:    "1",
					AppID: "2",
					Token: "test",
					Member: &discordgo.Member{
						Roles: tc.roles,
					},
					Data: discordgo.ApplicationCommandInteractionData{
						Name:    "createcontainer",
						Options: tc.options,
					},
				},
			})
			combined := strings.Join(responses, " ")
			var decoded any
			if len(responses) == 0 || json.Unmarshal([]byte(responses[len(responses)-1]), &decoded) != nil || !strings.Contains(combined, tc.want) {
				t.Fatalf("ответы: %v", responses)
			}
		})
	}
}

type createManager struct {
	domain.ContainerManager
	loader, version, name string
	java                  int
	running               bool
	starts                int
	startedAt             time.Time
}

func (m *createManager) GetStatus(_ context.Context, name string) (domain.ServerStatus, error) {
	return domain.ServerStatus{
		ID:        "123456789012345",
		Name:      m.name,
		IsRunning: m.running,
		StartedAt: m.startedAt,
	}, nil
}

func (m *createManager) WatchServer(ctx context.Context, name string, changes chan<- struct{}) error {
	<-ctx.Done()
	return ctx.Err()
}

func (m *createManager) Start(_ context.Context, name string) error {
	m.running = true
	m.starts++
	return nil
}

func (m *createManager) Create(_ context.Context, loader, version, name string, java int) (int, error) {
	m.loader, m.version, m.name, m.java = loader, version, name, java
	return 25570, nil
}

func TestCreateCommand(t *testing.T) {
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{
		Transport: createTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"versions":[{"id":"1.20.1","type":"release","url":"https://example.test/version"}]}`
			if r.URL.Host == "example.test" {
				body = `{"javaVersion":{"majorVersion":17},"downloads":{"server":{"url":"https://example.test/server"}}}`
			}
			return &http.Response{
				StatusCode: 200,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	session, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	var result, response string
	session.Client = &http.Client{
		Transport: createTransport(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			if r.Method == http.MethodPatch {
				result = string(body)
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{}`)),
				}, nil
			}
			response = string(body)
			return &http.Response{
				StatusCode: 204,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}),
	}
	manager := &createManager{}
	bot := &Bot{
		adminRoleID: "admin",
		service:     service.New(manager),
	}
	bot.onInteractionCreate(session, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type:  discordgo.InteractionApplicationCommand,
			ID:    "1",
			AppID: "2",
			Token: "test",
			Member: &discordgo.Member{
				Roles: []string{"admin"},
			},
			Data: discordgo.ApplicationCommandInteractionData{
				Name: "createcontainer",
				Options: []*discordgo.ApplicationCommandInteractionDataOption{
					{
						Name:  "loader",
						Type:  discordgo.ApplicationCommandOptionString,
						Value: "VANILLA",
					},
					{
						Name:  "version",
						Type:  discordgo.ApplicationCommandOptionString,
						Value: "1.20.1",
					},
					{
						Name:  "name",
						Type:  discordgo.ApplicationCommandOptionString,
						Value: "game",
					},
				},
			},
		},
	})
	if manager.loader != "VANILLA" || manager.version != "1.20.1" || manager.name != "game" || manager.java != 17 || !strings.Contains(result, "25570") {
		t.Fatalf("создание: %+v, ответ: %s", manager, result)
	}
	if !strings.Contains(result, "Запустить") || !strings.Contains(result, "status:start:123456789012") {
		t.Fatalf("в ответе нет кнопки запуска: %s", result)
	}

	bot.onInteractionCreate(session, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type:  discordgo.InteractionMessageComponent,
			ID:    "3",
			AppID: "2",
			Token: "test",
			Member: &discordgo.Member{
				JoinedAt: time.Now(),
			},
			Data: discordgo.MessageComponentInteractionData{
				CustomID: "status:start:123456789012",
			},
		},
	})
	if manager.starts != 0 || !strings.Contains(response, "Доступ запрещён") {
		t.Fatalf("новый участник получил доступ: %+v, ответ: %s", manager, response)
	}

	bot.onInteractionCreate(session, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type:  discordgo.InteractionMessageComponent,
			ID:    "4",
			AppID: "2",
			Token: "test",
			Member: &discordgo.Member{
				JoinedAt: time.Now().Add(-25 * time.Hour),
			},
			Data: discordgo.MessageComponentInteractionData{
				CustomID: "status:start:123456789012",
			},
		},
	})
	if manager.starts != 1 || !strings.Contains(result, "Остановить") {
		t.Fatalf("сервер не запущен или кнопка не обновилась: %+v, ответ: %s", manager, result)
	}
}

func TestCreateButtonStartsLiveStatus(t *testing.T) {
	session, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	updates := make(chan string, 3)
	var publicCard, privateAnswer string
	session.Client = &http.Client{
		Transport: createTransport(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			switch {
			case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/channels/"):
				publicCard = string(body)
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"id":"99","channel_id":"88"}`)),
				}, nil
			case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/channels/"):
				updates <- string(body)
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{}`)),
				}, nil
			case r.Method == http.MethodPatch:
				privateAnswer = string(body)
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{}`)),
				}, nil
			default:
				return &http.Response{
					StatusCode: 204,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
		}),
	}
	manager := &createManager{
		name:      "game",
		startedAt: time.Now().Add(-time.Minute),
	}
	bot := &Bot{
		service: service.New(manager),
	}
	bot.onInteractionCreate(session, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type:      discordgo.InteractionMessageComponent,
			ID:        "4",
			AppID:     "2",
			Token:     "test",
			ChannelID: "88",
			Member: &discordgo.Member{
				JoinedAt: time.Now().Add(-25 * time.Hour),
			},
			Message: &discordgo.Message{
				Content: "Контейнер game создан",
				Flags:   discordgo.MessageFlagsEphemeral,
			},
			Data: discordgo.MessageComponentInteractionData{
				CustomID: "status:start:123456789012",
			},
		},
	})
	t.Cleanup(func() {
		bot.statusMu.Lock()
		if bot.statusCancel != nil {
			bot.statusCancel()
		}
		bot.statusMu.Unlock()
	})
	if manager.starts != 1 || !strings.Contains(publicCard, "Остановить") || !strings.Contains(privateAnswer, "отправлен в канал") {
		t.Fatalf("сервер=%d карточка=%s ответ=%s", manager.starts, publicCard, privateAnswer)
	}
	var first, second string
	select {
	case first = <-updates:
	case <-time.After(4 * time.Second):
		t.Fatal("карточка не обновилась")
	}
	select {
	case second = <-updates:
	case <-time.After(4 * time.Second):
		t.Fatal("карточка не обновилась повторно")
	}
	if !strings.Contains(first, "Работает") || first == second {
		t.Fatalf("таймер не меняется: %s %s", first, second)
	}
}
