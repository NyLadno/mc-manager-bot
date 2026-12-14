package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/NyLadno/mc-manager-bot/internal/config"
	"github.com/NyLadno/mc-manager-bot/internal/discord"
	"github.com/NyLadno/mc-manager-bot/internal/docker"
	"github.com/NyLadno/mc-manager-bot/internal/service"
)

func main() {
	cnf, err := config.New()
	if err != nil {
		log.Fatalf("Ошибка при получении данных из .env: %v", err)
	}

	dockerClient, err := docker.New()
	if err != nil {
		log.Fatalf("Ошибка Docker: %v", err)
	}
	defer dockerClient.Close()

	srv := service.New(dockerClient)

	bot, err := discord.New(cnf.DiscordToken, srv, cnf.GuildID, cnf.ADMIN_ROLE_ID)
	if err != nil {
		log.Fatalf("Ошибка при создании Discord-бота: %v", err)
	}

	if err := bot.Start(); err != nil {
		log.Fatalf("Ошибка при запуске Discord-бота: %v", err)
	}
	log.Println("Бот запущен.")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	sig := <-stop
	log.Printf("Получен сигнал %v, останавливаем бота...", sig)

	if err := bot.Stop(); err != nil {
		log.Printf("Ошибка при остановке Discord-бота: %v", err)
	}
}
