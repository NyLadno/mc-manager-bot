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
	var volumeLabels map[string]string
	volumeRemoved := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/volumes/create"):
			var data struct {
				Name   string
				Labels map[string]string
			}
			err := json.NewDecoder(r.Body).Decode(&data)
			if err != nil {
				t.Error(err)
			}
			if data.Name != "mc-data-game" || data.Labels[managedLabel] != managedLabelValue || data.Labels["mc-bot-creation"] == "" {
				t.Errorf("неверные настройки тома: %+v", data)
			}
			volumeLabels = data.Labels
			json.NewEncoder(w).Encode(map[string]any{
				"Name":   data.Name,
				"Labels": data.Labels,
			})
		case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/volumes/mc-data-game"):
			volumeRemoved = true
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/containers/game/json"):
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"not found"}`)
		case strings.HasSuffix(r.URL.Path, "/images/itzg/minecraft-server:java8/json"):
			fmt.Fprint(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			fmt.Fprint(w, `[]`)
		case strings.HasSuffix(r.URL.Path, "/containers/create"):
			var data map[string]any
			err := json.NewDecoder(r.Body).Decode(&data)
			if err != nil {
				t.Error(err)
			}
			created = append(created, struct {
				Name   string
				Config map[string]any
			}{
				r.URL.Query().Get("name"),
				data,
			})
			fmt.Fprintf(w, `{"Id":"%d","Warnings":[]}`, len(created))
		case strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/containers/1"):
			if r.URL.Query().Get("v") == "1" {
				t.Error("setup-контейнер удаляется вместе с томами")
			}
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
	port, err := (&Client{
		cli: cli,
	}).Create(context.Background(), "FORGE", "1.12.2", "game", 8)
	if err != nil {
		t.Fatal(err)
	}
	if port < 25565 || len(created) != 2 || created[1].Name != "game" {
		t.Fatalf("port=%d created=%v", port, created)
	}
	if volumeRemoved || volumeLabels == nil {
		t.Fatal("том не создан или был удалён")
	}
	for _, item := range created {
		host, ok := item.Config["HostConfig"].(map[string]any)
		if !ok {
			t.Fatalf("нет HostConfig: %v", item.Config)
		}
		binds, ok := host["Binds"].([]any)
		if !ok || len(binds) != 1 || binds[0] != "mc-data-game:/data" {
			t.Errorf("неверное подключение тома: %v", host["Binds"])
		}
		from, ok := host["VolumesFrom"].([]any)
		if ok && len(from) > 0 {
			t.Errorf("используется VolumesFrom: %v", from)
		}
		volumes, ok := item.Config["Volumes"].(map[string]any)
		if ok && len(volumes) > 0 {
			t.Errorf("создан анонимный том: %v", volumes)
		}
	}
	data, _ := json.Marshal(created)
	for _, value := range []string{
		"managed-by",
		"mc-bot",
		"EULA=TRUE",
		"FORGE_VERSION=latest",
		"SETUP_ONLY=TRUE",
	} {
		if !strings.Contains(string(data), value) {
			t.Errorf("не найдено %s в настройках контейнеров", value)
		}
	}
}

func TestCreateInstallerError(t *testing.T) {
	creates := 0
	setupRemoved := false
	volumeRemoved := false
	var volumeLabels map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/volumes/create"):
			var data struct {
				Name   string
				Labels map[string]string
			}
			err := json.NewDecoder(r.Body).Decode(&data)
			if err != nil {
				t.Error(err)
			}
			volumeLabels = data.Labels
			json.NewEncoder(w).Encode(map[string]any{
				"Name":   data.Name,
				"Labels": data.Labels,
			})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/volumes/mc-data-game"):
			json.NewEncoder(w).Encode(map[string]any{
				"Name":   "mc-data-game",
				"Labels": volumeLabels,
			})
		case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/volumes/mc-data-game"):
			volumeRemoved = r.URL.Query().Get("force") == "1"
			w.WriteHeader(http.StatusNoContent)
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
		case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/containers/setup"):
			setupRemoved = r.URL.Query().Get("force") == "1" && r.URL.Query().Get("v") != "1"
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
	_, err = (&Client{
		cli: cli,
	}).Create(context.Background(), "FORGE", "1.12.2", "game", 8)
	if err == nil || !strings.Contains(err.Error(), "отдал 403") || !strings.Contains(err.Error(), "VPN") {
		t.Fatalf("ошибка: %v", err)
	}
	if creates != 1 || !setupRemoved || !volumeRemoved {
		t.Fatalf("создано контейнеров: %d, setup удалён: %v, том удалён: %v", creates, setupRemoved, volumeRemoved)
	}
}

func TestInstallerError(t *testing.T) {
	for _, tc := range []struct {
		log  string
		want string
	}{
		{
			"download: HTTP status \x1b[31m403\x1b[0m Forbidden",
			"отдал 403",
		},
		{
			"HTTP/1.1 503 Service Unavailable",
			"отдал 503",
		},
		{
			"status 404 Not Found",
			"Нет версии FORGE 1.17.1",
		},
		{
			"connection refused",
			"проверь сеть или включи VPN",
		},
		{
			"request timeout",
			"проверь сеть или включи VPN",
		},
		{
			"no such host",
			"проверь сеть или включи VPN",
		},
		{
			"unexpected EOF",
			"проверь сеть или включи VPN",
		},
		{
			"HTTP status 400",
			"",
		},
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

func TestCreateVolumeCleanup(t *testing.T) {
	for _, tc := range []struct {
		name              string
		existing          bool
		failSetupCreate   bool
		failFinalCreate   bool
		replaceVolume     bool
		wantSetupRemoved  bool
		wantVolumeRemoved bool
	}{
		{
			name:     "том уже существует",
			existing: true,
		},
		{
			name:              "ошибка создания setup",
			failSetupCreate:   true,
			wantVolumeRemoved: true,
		},
		{
			name:              "ошибка создания сервера",
			failFinalCreate:   true,
			wantSetupRemoved:  true,
			wantVolumeRemoved: true,
		},
		{
			name:            "том заменён",
			failSetupCreate: true,
			replaceVolume:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var labels map[string]string
			setupRemoved, volumeRemoved := false, false
			creates := 0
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
				case strings.HasSuffix(r.URL.Path, "/volumes/create"):
					var data struct {
						Name   string
						Labels map[string]string
					}
					err := json.NewDecoder(r.Body).Decode(&data)
					if err != nil {
						t.Error(err)
					}
					labels = data.Labels
					if tc.existing {
						labels = map[string]string{
							"managed-by": "mc-bot",
						}
					}
					json.NewEncoder(w).Encode(map[string]any{
						"Name":   data.Name,
						"Labels": labels,
					})
				case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/volumes/mc-data-game"):
					if tc.replaceVolume {
						labels = map[string]string{
							"managed-by":      "mc-bot",
							"mc-bot-creation": "other",
						}
					}
					json.NewEncoder(w).Encode(map[string]any{
						"Name":   "mc-data-game",
						"Labels": labels,
					})
				case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/volumes/mc-data-game"):
					volumeRemoved = r.URL.Query().Get("force") == "1"
					w.WriteHeader(http.StatusNoContent)
				case strings.HasSuffix(r.URL.Path, "/containers/create"):
					creates++
					if tc.failSetupCreate || (tc.failFinalCreate && creates == 2) {
						w.WriteHeader(http.StatusInternalServerError)
						fmt.Fprint(w, `{"message":"ошибка"}`)
						return
					}
					fmt.Fprint(w, `{"Id":"setup","Warnings":[]}`)
				case strings.HasSuffix(r.URL.Path, "/start"):
					w.WriteHeader(http.StatusNoContent)
				case strings.HasSuffix(r.URL.Path, "/wait"):
					fmt.Fprint(w, `{"StatusCode":0}`)
				case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/containers/setup"):
					setupRemoved = r.URL.Query().Get("v") != "1"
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
			_, err = (&Client{
				cli: cli,
			}).Create(context.Background(), "FORGE", "1.12.2", "game", 8)
			if err == nil {
				t.Fatal("ожидалась ошибка")
			}
			if setupRemoved != tc.wantSetupRemoved || volumeRemoved != tc.wantVolumeRemoved {
				t.Fatalf("setup удалён: %v, том удалён: %v", setupRemoved, volumeRemoved)
			}
		})
	}
}
