package discord

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/bwmarrin/discordgo"
)

const (
	colorGreen = 0x2ecc71
	colorRed   = 0xe74c3c
)

func (b *Bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
	})
	if err != nil {
		log.Printf("Не удалось отправить deferred-ответ: %v", err)
		return
	}

	data := i.ApplicationCommandData()
	if len(data.Options) == 0 {
		return
	}
	serverName := data.Options[0].StringValue()

	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()

	var embed *discordgo.MessageEmbed

	// 2. Вызываем нужный метод сервиса
	switch data.Name {
	case "start":
		if err := b.service.StartServer(ctx, serverName); err != nil {
			embed = errorEmbed("Не удалось запустить сервер", err)
		} else {
			embed = successEmbed("Сервер запущен", fmt.Sprintf("Контейнер **%s** успешно стартовал.", serverName))
		}

	case "stop":
		if err := b.service.StopServer(ctx, serverName); err != nil {
			embed = errorEmbed("Не удалось остановить сервер", err)
		} else {
			embed = successEmbed("Сервер остановлен", fmt.Sprintf("Контейнер **%s** корректно выключен.", serverName))
		}

	case "getstatus":
		status, err := b.service.GetStatus(ctx, serverName)
		if err != nil {
			embed = errorEmbed("Ошибка проверки статуса", err)
		} else {
			color := colorRed
			stateText := "Остановлен (Offline)"
			if status.IsRunning {
				color = colorGreen
				stateText = "Работает (Online)"
			}
			embed = &discordgo.MessageEmbed{
				Title:       fmt.Sprintf("Статус сервера: %s", status.Name),
				Description: fmt.Sprintf("**Состояние:** %s\n**Docker статус:** `%s`", stateText, status.Status),
				Color:       color,
			}
		}
	}

	if embed != nil {
		_, err = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Embeds: &[]*discordgo.MessageEmbed{embed},
		})
		if err != nil {
			log.Printf("Не удалось обновить ответ: %v", err)
		}
	}
}

func successEmbed(title, desc string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       title,
		Description: desc,
		Color:       colorGreen,
	}
}

func errorEmbed(title string, err error) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       title,
		Description: fmt.Sprintf("`%v`", err),
		Color:       colorRed,
	}
}
