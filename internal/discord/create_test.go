package discord

import (
	"context"
	"encoding/json"
	"github.com/NyLadno/mc-manager-bot/internal/domain"
	"github.com/NyLadno/mc-manager-bot/internal/service"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

type createTransport func(*http.Request) (*http.Response, error)

func (f createTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCreateAccessAndRequiredOptions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		roles   []string
		options []*discordgo.ApplicationCommandInteractionDataOption
		want    string
	}{
		{"без роли", nil, nil, "Команда доступна только администратору"},
		{"нет загрузчика", []string{"admin"}, nil, "Ты не указал загрузчик"},
		{"нет версии", []string{"admin"}, []*discordgo.ApplicationCommandInteractionDataOption{{Name: "loader", Type: discordgo.ApplicationCommandOptionString, Value: "FORGE"}}, "Ты не указал версию Minecraft"},
		{"нет имени", []string{"admin"}, []*discordgo.ApplicationCommandInteractionDataOption{{Name: "loader", Type: discordgo.ApplicationCommandOptionString, Value: "FORGE"}, {Name: "version", Type: discordgo.ApplicationCommandOptionString, Value: "1.20.1"}}, "Ты не указал имя контейнера"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, err := discordgo.New("Bot test")
			if err != nil {
				t.Fatal(err)
			}
			var responses []string
			session.Client = &http.Client{Transport: createTransport(func(r *http.Request) (*http.Response, error) {
				body, _ := io.ReadAll(r.Body)
				responses = append(responses, string(body))
				if r.Method == http.MethodPatch {
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
				}
				return &http.Response{StatusCode: 204, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
			})}
			bot := &Bot{adminRoleID: "admin"}
			bot.onInteractionCreate(session, &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
				Type: discordgo.InteractionApplicationCommand, ID: "1", AppID: "2", Token: "test",
				Member: &discordgo.Member{Roles: tc.roles}, Data: discordgo.ApplicationCommandInteractionData{Name: "createcontainer", Options: tc.options},
			}})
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
}

func (m *createManager) Create(_ context.Context, loader, version, name string, java int) (int, error) {
	m.loader, m.version, m.name, m.java = loader, version, name, java
	return 25570, nil
}

func TestCreateCommand(t *testing.T) {
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	http.DefaultClient = &http.Client{Transport: createTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"versions":[{"id":"1.20.1","type":"release","url":"https://example.test/version"}]}`
		if r.URL.Host == "example.test" {
			body = `{"javaVersion":{"majorVersion":17},"downloads":{"server":{"url":"https://example.test/server"}}}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	session, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	var result string
	session.Client = &http.Client{Transport: createTransport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if r.Method == http.MethodPatch {
			result = string(body)
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		}
		return &http.Response{StatusCode: 204, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	manager := &createManager{}
	bot := &Bot{adminRoleID: "admin", service: service.New(manager)}
	bot.onInteractionCreate(session, &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		Type: discordgo.InteractionApplicationCommand, ID: "1", AppID: "2", Token: "test",
		Member: &discordgo.Member{Roles: []string{"admin"}}, Data: discordgo.ApplicationCommandInteractionData{Name: "createcontainer", Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{Name: "loader", Type: discordgo.ApplicationCommandOptionString, Value: "VANILLA"},
			{Name: "version", Type: discordgo.ApplicationCommandOptionString, Value: "1.20.1"},
			{Name: "name", Type: discordgo.ApplicationCommandOptionString, Value: "game"},
		}},
	}})
	if manager.loader != "VANILLA" || manager.version != "1.20.1" || manager.name != "game" || manager.java != 17 || !strings.Contains(result, "25570") {
		t.Fatalf("создание: %+v, ответ: %s", manager, result)
	}
}
