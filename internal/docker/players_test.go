package docker

import (
	"bytes"
	"encoding/binary"
	"io"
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

func TestPlayersFromSystemChat(t *testing.T) {
	logs := `2026-01-02T10:00:00Z [10:00:00] [Server thread/INFO]: System chat: Alex joined the game
2026-01-02T10:00:01Z [10:00:01] [Server thread/INFO]: <Steve> System chat: Alex left the game
2026-01-02T10:00:02Z [10:00:02] [Server thread/INFO]: System chat: Steve joined the game
2026-01-02T10:00:03Z [10:00:03] [Server thread/INFO]: System chat: Steve left the game
`
	players, err := playersFromLogs(strings.NewReader(logs))
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 1 || players[0].Name != "Alex" || !players[0].JoinedAt.Equal(time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("неверный список игроков: %+v", players)
	}
}

func TestPlayersFromDockerLogs(t *testing.T) {
	event := "2026-01-02T10:00:00Z [10:00:00 INFO]: Alex joined the game\n"
	var framed bytes.Buffer
	framed.Write(dockerTestFrame(event))
	for _, tt := range []struct {
		name string
		logs io.Reader
		tty  bool
	}{
		{"tty", strings.NewReader(event), true},
		{"multiplexed", &framed, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			players, err := playersFromDockerLogs(tt.logs, tt.tty)
			if err != nil || len(players) != 1 || players[0].Name != "Alex" {
				t.Fatalf("players = %+v, err = %v", players, err)
			}
		})
	}
}

func TestPlayersFromDockerLogsLargeAndTruncated(t *testing.T) {
	event := "2026-01-02T10:00:00Z [10:00:00 INFO]: Alex joined the game\n"
	logs := io.MultiReader(strings.NewReader(strings.Repeat("irrelevant\n", 3_100_000)), strings.NewReader(event))
	players, err := playersFromDockerLogs(logs, true)
	if err != nil || len(players) != 1 || players[0].Name != "Alex" {
		t.Fatalf("players = %+v, err = %v", players, err)
	}

	var framed bytes.Buffer
	framed.Write(dockerTestFrame(event))
	data := framed.Bytes()
	if _, err := playersFromDockerLogs(bytes.NewReader(data[:len(data)-1]), false); err == nil {
		t.Fatal("усечённый кадр должен возвращать ошибку")
	}
}

func dockerTestFrame(data string) []byte {
	frame := make([]byte, 8+len(data))
	frame[0] = 1
	binary.BigEndian.PutUint32(frame[4:8], uint32(len(data)))
	copy(frame[8:], data)
	return frame
}
