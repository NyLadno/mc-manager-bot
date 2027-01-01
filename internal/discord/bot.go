package discord

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/service"
	"github.com/bwmarrin/discordgo"
)

type Bot struct {
	session            *discordgo.Session
	service            *service.ServerService
	guildID            string
	adminRoleID        string
	commands           []*discordgo.ApplicationCommand
	registeredCommands []*discordgo.ApplicationCommand
	statusMu           sync.Mutex
	statusCancel       context.CancelFunc
}

func New(token string, srv *service.ServerService, guildID string, adminRoleID string) (*Bot, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return &Bot{}, fmt.Errorf("Не удалось создать бота: %v", err)
	}

	return &Bot{
		session:     session,
		service:     srv,
		guildID:     guildID,
		adminRoleID: adminRoleID,
		commands:    InitCommand(),
	}, nil
}

func (b *Bot) Start() error {
	b.session.AddHandler(b.onInteractionCreate)

	err := b.session.Open()
	if err != nil {
		return fmt.Errorf("не удалось подключиться к Discord: %v", err)
	}

	for _, cmd := range b.commands {
		registered, err := b.session.ApplicationCommandCreate(b.session.State.User.ID, b.guildID, cmd)
		if err != nil {
			return fmt.Errorf("ошибка при регистрации команды %q: %v", cmd.Name, err)
		}
		b.registeredCommands = append(b.registeredCommands, registered)
	}

	for _, loader := range []string{"VANILLA", "FORGE", "FABRIC"} {
		go func(loader string) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			_, err := service.MinecraftVersions(ctx, loader)
			if err != nil {
				log.Printf("Не удалось получить версии %s: %v", loader, err)
			}
		}(loader)
	}

	return nil
}

func (b *Bot) Stop() error {
	b.statusMu.Lock()
	if b.statusCancel != nil {
		b.statusCancel()
		b.statusCancel = nil
	}
	b.statusMu.Unlock()
	if b.session.State.User != nil {
		for _, cmd := range b.registeredCommands {
			err := b.session.ApplicationCommandDelete(b.session.State.User.ID, b.guildID, cmd.ID)
			if err != nil {
				return fmt.Errorf("ошибка при удалении команды %q: %v", cmd.Name, err)
			}
		}
	}

	err := b.session.Close()
	if err != nil {
		return fmt.Errorf("не удалось отключиться от Discord: %v", err)
	}
	return nil
}
