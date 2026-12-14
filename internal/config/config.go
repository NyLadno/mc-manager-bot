package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken  string
	GuildID       string
	ADMIN_ROLE_ID string
}

func New() (Config, error) {
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}

	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		return Config{}, errors.New("нету DISCORD_TOKEN")
	}

	guildID := os.Getenv("DISCORD_ID_GUILD")
	if guildID == "" {
		return Config{}, errors.New("нету DISCORD_ID_GUILD")
	}

	adminID := os.Getenv("ADMIN_ROLE_ID")
	if adminID == "" {
		return Config{}, errors.New("нету DISCORD_ID_GUILD")
	}

	return Config{
		DiscordToken:  token,
		GuildID:       guildID,
		ADMIN_ROLE_ID: adminID,
	}, nil
}
