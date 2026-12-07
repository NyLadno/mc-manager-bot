package discord

import (
	"fmt"

	"github.com/NyLadno/mc-manager-bot/internal/service"
	"github.com/bwmarrin/discordgo"
)

type Bot struct {
	session            *discordgo.Session
	service            *service.ServerService
	guildID            string
	commands           []*discordgo.ApplicationCommand
	registeredCommands []*discordgo.ApplicationCommand
}

func New(token string, srv *service.ServerService, guildID string) (*Bot, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return &Bot{}, fmt.Errorf("Ошибка при инициализции бота: %v", err)
	}

	//обязательно загрузить в env id группы из дискорд и зпихунть его сюда (на маке нету env)
	return &Bot{session: session, service: srv, guildID: guildID, commands: InitCommand()}, nil
}

// пока пустой
func (b *Bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {}

func (b *Bot) Start() error {
	b.session.AddHandler(b.onInteractionCreate)

	err := b.session.Open()
	if err != nil {
		return fmt.Errorf("ошибка при открытии websocket-сессии: %v", err)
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
		return fmt.Errorf("ошибка при закрытии websocket-сессии: %v", err)
	}
	return nil
}