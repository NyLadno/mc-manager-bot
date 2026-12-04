package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"github.com/NyLadno/mc-manager-bot/internal/config"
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

	//Запускаем WebSocket 
	err = discord.Open()
	if err != nil {
		log.Fatalf("Ошибка при запуске бота: %v", err)
	}

	stop := make(chan os.Signal, 1)
	//при плучеини сигналов остановки останавливаем бота
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	closeWebScoket := <- stop
	fmt.Printf("Получен сигнал %v, останавливаем бота\n", closeWebScoket)

	err = discord.Close()
	if err != nil {
		log.Fatalf("Ошибка при остановке бота: %v", err)
	}
}
