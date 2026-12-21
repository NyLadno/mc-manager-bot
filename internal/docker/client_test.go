package docker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/client"
)

func TestManagedContainers(t *testing.T) {
	var actions []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			if r.URL.Query().Get("all") != "1" || !strings.Contains(r.URL.Query().Get("filters"), `"managed-by=mc-bot":true`) {
				t.Errorf("неверный фильтр: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `[]`)
		case strings.HasSuffix(r.URL.Path, "/json"):
			label := "other"
			if strings.Contains(r.URL.Path, "/game/") {
				label = "mc-bot"
			}
			fmt.Fprintf(w, `{"Id":"abc123","Name":"/game","State":{"Status":"running","Running":true},"Config":{"Labels":{"managed-by":%q}}}`, label)
		default:
			actions = append(actions, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	cli, err := client.New(client.WithHost(server.URL), client.WithVersion("1.45"))
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	c := &Client{cli: cli}
	ctx := context.Background()
	if _, err := c.List(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetStatus(ctx, "other"); err == nil {
		t.Error("получен статус контейнера без метки")
	}
	if err := c.Start(ctx, "other"); err == nil {
		t.Error("запущен контейнер без метки")
	}
	if err := c.Stop(ctx, "other"); err == nil {
		t.Error("остановлен контейнер без метки")
	}
	if len(actions) != 0 {
		t.Fatalf("отправлены команды контейнеру без метки: %v", actions)
	}
	if _, err := c.GetStatus(ctx, "game"); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(ctx, "game"); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(ctx, "game"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || !strings.HasSuffix(actions[0], "/abc123/start") || !strings.HasSuffix(actions[1], "/abc123/stop") {
		t.Errorf("неверные команды: %v", actions)
	}
}
