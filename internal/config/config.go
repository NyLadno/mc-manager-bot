package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken string
	GuildID      string
}

func New() (Config, error) {
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}

	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		return Config{}, errors.New("не задан DISCORD_TOKEN в окружении")
	}

	guildID := os.Getenv("DISCORD_ID_GUILD")
	if guildID == "" {
		return Config{}, errors.New("не задан DISCORD_ID_GUILD в окружении")
	}

	return Config{
		DiscordToken: token,
		GuildID:      guildID,
	}, nil
}
