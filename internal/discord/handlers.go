package discord

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/service"
	"github.com/bwmarrin/discordgo"
)

const (
	colorGreen = 0x2ecc71
	colorRed   = 0xe74c3c
)

func (b *Bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionApplicationCommandAutocomplete:
		b.handleAutocomplete(s, i)
	case discordgo.InteractionApplicationCommand:
		b.handleCommand(s, i)
	}
}

func (b *Bot) handleAutocomplete(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()

	var filter service.ServerFilter
	switch data.Name {
	case "start":
		filter = service.FilterStopped
	case "stop":
		filter = service.FilterRunning
	default:
		filter = service.FilterAll
	}

	var typed string
	if len(data.Options) > 0 {
		typed = strings.ToLower(data.Options[0].StringValue())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	servers, err := b.service.ListServers(ctx, filter)
	if err != nil {
		log.Printf("Не удалось получить список серверов: %v", err)
		return
	}

	choices := make([]*discordgo.ApplicationCommandOptionChoice, 0, len(servers))
	for _, srv := range servers {
		if srv.Name == "" {
			continue
		}
		if typed != "" && !strings.Contains(strings.ToLower(srv.Name), typed) {
			continue
		}

		label := srv.Name
		if filter == service.FilterAll {
			if srv.IsRunning {
				label = fmt.Sprintf("%s [ON]", srv.Name)
			} else {
				label = fmt.Sprintf("%s [OFF]", srv.Name)
			}
		}

		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{
			Name:  label,
			Value: srv.Name,
		})

		if len(choices) == 25 {
			break
		}
	}

	err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionApplicationCommandAutocompleteResult,
		Data: &discordgo.InteractionResponseData{
			Choices: choices,
		},
	})
	if err != nil {
		log.Printf("Не удалось отправить список серверов: %v", err)
	}
}

func (b *Bot) handleCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	if (data.Name == "start" || data.Name == "stop") &&
		(i.Member == nil || i.Member.JoinedAt.IsZero() || time.Since(i.Member.JoinedAt) < 24*time.Hour) {
		message := "не удалось узнать, когда вы вступили на сервер"
		if i.Member != nil && !i.Member.JoinedAt.IsZero() {
			remaining := time.Until(i.Member.JoinedAt.Add(24 * time.Hour))
			minutes := int((remaining + time.Minute - 1) / time.Minute)
			if minutes < 1 {
				minutes = 1
			}
			message = fmt.Sprintf("до доступа к /start и /stop осталось %d ч. %d мин.", minutes/60, minutes%60)
		}
		err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Flags: discordgo.MessageFlagsEphemeral,
				Embeds: []*discordgo.MessageEmbed{
					errorEmbed("Доступ запрещён", errors.New(message)),
				},
			},
		})
		if err != nil {
			log.Printf("Ошибка при отправке отказа в доступе: %v", err)
		}
		return
	}

	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
	})
	if err != nil {
		log.Printf("Не удалось ответить на команду: %v", err)
		return
	}

	if len(data.Options) == 0 {
		return
	}
	serverName := data.Options[0].StringValue()

	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()

	var embed *discordgo.MessageEmbed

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
