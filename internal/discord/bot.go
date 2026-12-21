package discord

import (
	"context"
	"fmt"
	"sync"

	"github.com/NyLadno/mc-manager-bot/internal/service"
	"github.com/bwmarrin/discordgo"
)

type Bot struct {
	session            *discordgo.Session
	service            *service.ServerService
	guildID            string
	commands           []*discordgo.ApplicationCommand
	registeredCommands []*discordgo.ApplicationCommand
	statusMu sync.Mutex
	statusUpdates map[string]context.CancelFunc
}

func New(token string, srv *service.ServerService, guildID string) (*Bot, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return &Bot{}, fmt.Errorf("Не удалось создать бота: %v", err)
	}

	return &Bot{session: session, service: srv, guildID: guildID, commands: InitCommand(), statusUpdates: make(map[string]context.CancelFunc)}, nil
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

	return nil
}

func (b *Bot) Stop() error {
	b.statusMu.Lock()
	for _, cancel := range b.statusUpdates {
		cancel()
	}
	b.statusUpdates = make(map[string]context.CancelFunc)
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

