package docker

import (
	"strings"
	"testing"
	"time"
)

func TestPlayersFromLogs(t *testing.T) {
	logs := `2026-01-02T10:00:00Z [10:00:00] [Server thread/INFO]: Alex joined the game
2026-01-02T10:01:00Z [10:01:00 INFO]: Steve joined the game
2026-01-02T10:02:00Z [10:02:00] [Server thread/INFO]: Alex left the game
2026-01-02T10:03:00Z [10:03:00] [Server thread/INFO]: Alex joined the game
2026-01-02T10:03:10Z [10:03:10] [Server thread/INFO] (Minecraft) Alex left the game
2026-01-02T10:03:20Z [10:03:20] [Server thread/INFO] [minecraft/MinecraftServer]: Alex joined the game
2026-01-02T10:04:00Z [10:04:00] [Server thread/INFO]: <Steve> [Server thread/INFO]: Alex left the game
`
	players, err := playersFromLogs(strings.NewReader(logs))
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 2 || players[0].Name != "Alex" || players[1].Name != "Steve" {
		t.Fatalf("неверный список игроков: %+v", players)
	}
	if !players[0].JoinedAt.Equal(time.Date(2026, 1, 2, 10, 3, 20, 0, time.UTC)) {
		t.Fatalf("неверное время повторного входа: %v", players[0].JoinedAt)
	}
}
