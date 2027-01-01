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

	createOptions := []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "loader",
			Description: "Выбери загрузчик",
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{
					Name:  "Vanilla",
					Value: "VANILLA",
				},
				{
					Name:  "Forge",
					Value: "FORGE",
				},
				{
					Name:  "Fabric",
					Value: "FABRIC",
				},
			},
		},
		{
			Type:         discordgo.ApplicationCommandOptionString,
			Name:         "version",
			Description:  "Выбери версию Minecraft",
			Autocomplete: true,
		},
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "name",
			Description: "Имя контейнера",
		},
	}

	return []*discordgo.ApplicationCommand{
		{
			Name:        "createcontainer",
			Description: "Создать сервер Minecraft",
			Options:     createOptions,
		},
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
