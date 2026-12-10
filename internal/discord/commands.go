package discord

import "github.com/bwmarrin/discordgo"

func InitCommand() []*discordgo.ApplicationCommand {
	serverOption := &discordgo.ApplicationCommandOption{
		Type:         discordgo.ApplicationCommandOptionString,
		Name:         "server",
		Description:  "Выбери сервер из списка",
		Required:     true,
		Autocomplete: true,
	}

	return []*discordgo.ApplicationCommand{
		{
			Name:        "start",
			Description: "Запустить сервер",
			Options:     []*discordgo.ApplicationCommandOption{serverOption},
		},
		{
			Name:        "stop",
			Description: "Остановить сервер",
			Options:     []*discordgo.ApplicationCommandOption{serverOption},
		},
		{
			Name:        "getstatus",
			Description: "Получить данные о сервере",
			Options:     []*discordgo.ApplicationCommandOption{serverOption},
		},
	}
}
