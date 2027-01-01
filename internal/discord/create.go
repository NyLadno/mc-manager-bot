package discord

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/service"
	"github.com/bwmarrin/discordgo"
)

var containerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (b *Bot) handleVersionAutocomplete(s *discordgo.Session, i *discordgo.InteractionCreate) {
	choices := []*discordgo.ApplicationCommandOptionChoice{}
	if b.adminRoleID != "" && i.Member != nil && slices.Contains(i.Member.Roles, b.adminRoleID) {
		var loader, typed string
		for _, option := range i.ApplicationCommandData().Options {
			switch option.Name {
			case "loader":
				loader = option.StringValue()
			case "version":
				typed = strings.ToLower(option.StringValue())
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		versions, err := service.MinecraftVersions(ctx, loader)
		if err != nil {
			log.Printf("Не удалось получить версии Minecraft: %v", err)
		}

		for _, version := range versions {
			if !strings.Contains(strings.ToLower(version), typed) {
				continue
			}
			choices = append(choices, &discordgo.ApplicationCommandOptionChoice{
				Name:  version,
				Value: version,
			})
			if len(choices) == 25 {
				break
			}
		}
	}

	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionApplicationCommandAutocompleteResult,
		Data: &discordgo.InteractionResponseData{
			Choices: choices,
		},
	})
	if err != nil {
		log.Printf("Не удалось отправить версии Minecraft: %v", err)
	}
}

func (b *Bot) handleCreateContainer(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if b.adminRoleID == "" || i.Member == nil || !slices.Contains(i.Member.Roles, b.adminRoleID) {
		err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Flags:   discordgo.MessageFlagsEphemeral,
				Content: "Команда доступна только администратору",
			},
		})
		if err != nil {
			log.Printf("Не удалось отправить отказ: %v", err)
		}
		return
	}

	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags: discordgo.MessageFlagsEphemeral,
		},
	})
	if err != nil {
		log.Printf("Не удалось ответить на команду: %v", err)
		return
	}

	values := map[string]string{}
	for _, option := range i.ApplicationCommandData().Options {
		values[option.Name] = strings.TrimSpace(option.StringValue())
	}

	var result string
	var components []discordgo.MessageComponent
	switch {
	case values["loader"] == "":
		result = "Ты не указал загрузчик"
	case values["version"] == "":
		result = "Ты не указал версию Minecraft"
	case values["name"] == "":
		result = "Ты не указал имя контейнера"
	case values["loader"] != "VANILLA" && values["loader"] != "FORGE" && values["loader"] != "FABRIC":
		result = "Неизвестный загрузчик"
	case !containerNamePattern.MatchString(values["name"]):
		result = "Неверное имя контейнера"
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()

		err := service.CheckMinecraftVersion(ctx, values["loader"], values["version"])
		if err != nil {
			result = err.Error()
			break
		}

		java, err := service.MinecraftJavaVersion(ctx, values["loader"], values["version"])
		if err != nil {
			result = err.Error()
			break
		}

		port, err := b.service.CreateServer(ctx, values["loader"], values["version"], values["name"], java)
		if err != nil {
			result = err.Error()
			break
		}

		result = fmt.Sprintf("Контейнер %s создан. Порт: %d", values["name"], port)
		status, err := b.service.GetStatus(ctx, values["name"])
		if err != nil {
			log.Printf("Не удалось получить статус созданного контейнера: %v", err)
			result += ". Не удалось добавить кнопку запуска"
			break
		}

		if status.ID == "" {
			result += ". Не удалось добавить кнопку запуска"
			break
		}

		components = statusButtons(status)
	}

	edit := &discordgo.WebhookEdit{
		Content: &result,
	}
	if components != nil {
		edit.Components = &components
	}

	_, err = s.InteractionResponseEdit(i.Interaction, edit)
	if err != nil {
		log.Printf("Не удалось отправить результат создания: %v", err)
	}
}
