package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/config"
	"github.com/NyLadno/mc-manager-bot/internal/docker"
	"github.com/bwmarrin/discordgo"
)

func main() {
	token, err := config.NewConfig()
	if err != nil {
		log.Fatalf("Ошибка получеия токена в main: %v", err)
	}

	discord, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Ошибка при создании бота: %v", err)
	}

	dockerClient, err := docker.New()
	if err != nil {
		log.Fatal(err)
	}
	defer dockerClient.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	status, err := dockerClient.GetStatus(ctx, "test-mc")
	if err != nil {
		log.Printf("Не удалось получить статус контейнера: %v", err)
	} else {
		log.Printf("Статус сервера: %+v", status)
	}

	//Запускаем WebSocket
	err = discord.Open()
	if err != nil {
		log.Fatalf("Ошибка при запуске бота: %v", err)
	}

	stop := make(chan os.Signal, 1)
	//при плучеини сигналов остановки останавливаем бота
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	closeWebScoket := <-stop
	fmt.Printf("Получен сигнал %v, останавливаем бота\n", closeWebScoket)

	err = discord.Close()
	if err != nil {
		log.Printf("Ошибка при остановке бота: %v", err)
	}
}
