package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/client"
)

func TestCreateContainer(t *testing.T) {
	var created []struct {
		Name   string
		Config map[string]any
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/game/json"):
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"not found"}`)
		case strings.HasSuffix(r.URL.Path, "/images/itzg/minecraft-server:java8/json"):
			fmt.Fprint(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			fmt.Fprint(w, `[]`)
		case strings.HasSuffix(r.URL.Path, "/containers/create"):
			var data map[string]any
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				t.Error(err)
			}
			created = append(created, struct {
				Name   string
				Config map[string]any
			}{r.URL.Query().Get("name"), data})
			fmt.Fprintf(w, `{"Id":"%d","Warnings":[]}`, len(created))
		case strings.HasSuffix(r.URL.Path, "/start"), r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/wait"):
			fmt.Fprint(w, `{"StatusCode":0}`)
		default:
			t.Errorf("неожиданный запрос: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	cli, err := client.New(client.WithHost(server.URL), client.WithVersion("1.45"))
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	port, err := (&Client{cli: cli}).Create(context.Background(), "FORGE", "1.12.2", "game", 8)
	if err != nil {
		t.Fatal(err)
	}
	if port < 25565 || len(created) != 2 || created[1].Name != "game" {
		t.Fatalf("port=%d created=%v", port, created)
	}
	data, _ := json.Marshal(created)
	for _, value := range []string{"managed-by", "mc-bot", "EULA=TRUE", "FORGE_VERSION=latest", "SETUP_ONLY=TRUE", "VolumesFrom", "1"} {
		if !strings.Contains(string(data), value) {
			t.Errorf("не найдено %s в настройках контейнеров", value)
		}
	}
}

func TestCreateInstallerError(t *testing.T) {
	creates := 0
	removed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/game/json"):
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"not found"}`)
		case strings.Contains(r.URL.Path, "/images/"):
			fmt.Fprint(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			fmt.Fprint(w, `[]`)
		case strings.HasSuffix(r.URL.Path, "/containers/create"):
			creates++
			fmt.Fprint(w, `{"Id":"setup","Warnings":[]}`)
		case strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/wait"):
			fmt.Fprint(w, `{"StatusCode":1}`)
		case strings.HasSuffix(r.URL.Path, "/logs"):
			fmt.Fprint(w, "download failed: HTTP status 403 Forbidden")
		case r.Method == http.MethodDelete:
			removed = r.URL.Query().Get("v") == "1"
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("неожиданный запрос: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	cli, err := client.New(client.WithHost(server.URL), client.WithVersion("1.45"))
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	_, err = (&Client{cli: cli}).Create(context.Background(), "FORGE", "1.12.2", "game", 8)
	if err == nil || !strings.Contains(err.Error(), "отдал 403") || !strings.Contains(err.Error(), "VPN") {
		t.Fatalf("ошибка: %v", err)
	}
	if creates != 1 || !removed {
		t.Fatalf("создано контейнеров: %d, временный том удалён: %v", creates, removed)
	}
}

func TestInstallerError(t *testing.T) {
	for _, tc := range []struct{ log, want string }{
		{"download: HTTP status \x1b[31m403\x1b[0m Forbidden", "отдал 403"},
		{"HTTP/1.1 503 Service Unavailable", "отдал 503"},
		{"status 404 Not Found", "Нет версии FORGE 1.17.1"},
		{"connection refused", "проверь сеть или включи VPN"},
		{"request timeout", "проверь сеть или включи VPN"},
		{"no such host", "проверь сеть или включи VPN"},
		{"unexpected EOF", "проверь сеть или включи VPN"},
		{"HTTP status 400", ""},
	} {
		err := installerError(tc.log, "FORGE", "1.17.1")
		if tc.want == "" {
			if err != nil {
				t.Errorf("%q: %v", tc.log, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v", tc.log, err)
		}
	}
}
