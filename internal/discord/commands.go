package discord

import "github.com/bwmarrin/discordgo"


func InitCommand() []*discordgo.ApplicationCommand{
	commands := []*discordgo.ApplicationCommand{
	{
		Name: "start",
		Description: "Запустить сервер",
		Options: []*discordgo.ApplicationCommandOption {
			{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "string-option",
				Description: "String option",
				Required:    true,
			},
		},
	},
	{
		Name: "stop",
		Description: "Остановить сервер",
		Options: []*discordgo.ApplicationCommandOption {
			{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "string-option",
				Description: "String option",
				Required:    true,
			},
		},
	},
		{
		Name: "getstatus",
		Description: "Получить данные о сервере",
		Options: []*discordgo.ApplicationCommandOption {
			{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "string-option",
				Description: "String option",
				Required:    true,
			},
		},
	},
}

	return commands
}
