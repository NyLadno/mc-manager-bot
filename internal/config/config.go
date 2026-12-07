package config

import (
	"errors"
	"os"
	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken string
}


//получаем токен
func NewConfig() (string, error) {
	err := godotenv.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	apiKey := os.Getenv("DISCORD_TOKEN")
	if apiKey == "" {
		return "", errors.New("Нету DISCORD_TOKEN")
	}

	newConfig := Config{
		DiscordToken: apiKey,
	}

	return newConfig.DiscordToken, nil
}
