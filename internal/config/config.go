package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken string
	GuildID      string
	AdminRoleID  string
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

	adminRoleID := os.Getenv("ADMIN_ROLE_ID")
	if adminRoleID == "" {
		return Config{}, errors.New("нету ADMIN_ROLE_ID")
	}

	return Config{
		DiscordToken: token,
		GuildID:      guildID,
		AdminRoleID:  adminRoleID,
	}, nil
}
