package discord

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/NyLadno/mc-manager-bot/internal/domain"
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
	case discordgo.InteractionMessageComponent:
		b.handleStatusButton(s, i)
	}
}

func (b *Bot) handleAutocomplete(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	if data.Name == "createcontainer" {
		b.handleVersionAutocomplete(s, i)
		return
	}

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
	if data.Name == "createcontainer" {
		b.handleCreateContainer(s, i)
		return
	}
	if (data.Name == "start" || data.Name == "stop") && !allowServerControl(s, i) {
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
	var components []discordgo.MessageComponent
	var initialStatus *domain.ServerStatus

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
			embed = statusEmbed(status)
			components = statusButtons(status)
			initialStatus = &status
		}
	}

	if embed != nil {
		message, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Embeds:     &[]*discordgo.MessageEmbed{embed},
			Components: &components,
		})
		if err != nil {
			log.Printf("Не удалось обновить ответ: %v", err)
		} else if initialStatus != nil && initialStatus.ID != "" && message != nil {
			b.updateStatusCard(s, message.ChannelID, message.ID, *initialStatus)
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

// Проверяем доступ к управлению сервером для команд и кнопок.
func allowServerControl(s *discordgo.Session, i *discordgo.InteractionCreate) bool {
	if i.Member != nil && !i.Member.JoinedAt.IsZero() && time.Since(i.Member.JoinedAt) >= 24*time.Hour {
		return true
	}
	message := "не удалось узнать, когда вы вступили на сервер"
	if i.Member != nil && !i.Member.JoinedAt.IsZero() {
		remaining := time.Until(i.Member.JoinedAt.Add(24 * time.Hour))
		minutes := int((remaining + time.Minute - 1) / time.Minute)
		if minutes < 1 {
			minutes = 1
		}
		message = fmt.Sprintf("до доступа к /start и /stop осталось %d ч. %d мин.", minutes/60, minutes%60)
	}
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral, Embeds: []*discordgo.MessageEmbed{errorEmbed("Доступ запрещён", errors.New(message))}},
	}); err != nil {
		log.Printf("Ошибка при отправке отказа в доступе: %v", err)
	}
	return false
}

func statusEmbed(status domain.ServerStatus) *discordgo.MessageEmbed {
	color, state := colorRed, "Остановлен (Offline)"
	if status.IsRunning {
		color, state = colorGreen, "Работает (Online)"
	}
	description := fmt.Sprintf("**Состояние:** %s\n**Docker статус:** `%s`", state, status.Status)
	if status.IsRunning && !status.StartedAt.IsZero() {
		description += fmt.Sprintf("\n**Работает:** %s", formatDuration(time.Since(status.StartedAt)))
	}
	if status.IsRunning {
		if !status.PlayersAvailable {
			description += "\n**Игроки:** нет доступа к журналу"
		} else {
			description += fmt.Sprintf("\n**Игроков:** %d (по журналу)", len(status.Players))
			for index, player := range status.Players {
				if index == 50 {
					description += "\n…"
					break
				}
				description += fmt.Sprintf("\n• **%s** — в игре %s", player.Name, formatDuration(time.Since(player.JoinedAt)))
			}
		}
	}
	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("Статус сервера: %s", status.Name),
		Description: description,
		Color:       color,
	}
}

func formatDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	seconds := int64(duration.Seconds())
	days := seconds / 86400
	hours := seconds % 86400 / 3600
	minutes := seconds % 3600 / 60
	seconds %= 60
	if days > 0 {
		return fmt.Sprintf("%d д. %02d:%02d:%02d", days, hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

func statusButtons(status domain.ServerStatus) []discordgo.MessageComponent {
	id := status.ID
	if len(id) > 12 {
		id = id[:12]
	}
	buttons := []discordgo.MessageComponent{
		discordgo.Button{
			Label:    "Запустить",
			Style:    discordgo.SuccessButton,
			CustomID: "status:start:" + id,
		},
	}
	if status.IsRunning {
		buttons = []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Остановить",
				Style:    discordgo.DangerButton,
				CustomID: "status:stop:" + id,
			},
		}
	}

	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: buttons,
		},
	}
}

func (b *Bot) handleStatusButton(s *discordgo.Session, i *discordgo.InteractionCreate) {
	parts := strings.Split(i.MessageComponentData().CustomID, ":")
	if len(parts) != 3 || parts[0] != "status" || (parts[1] != "start" && parts[1] != "stop" && parts[1] != "refresh") {
		return
	}
	if (parts[1] == "start" || parts[1] == "stop") && !allowServerControl(s, i) {
		return
	}
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredMessageUpdate,
	})
	if err != nil {
		log.Printf("Не удалось подтвердить нажатие кнопки: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	name := parts[2]
	_, err = b.service.GetStatus(ctx, name)
	found := err == nil
	if err == nil {
		switch parts[1] {
		case "start":
			err = b.service.StartServer(ctx, name)
		case "stop":
			err = b.service.StopServer(ctx, name)
		}
	}
	if err != nil {
		_, sendErr := s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{
			Flags: discordgo.MessageFlagsEphemeral,
			Embeds: []*discordgo.MessageEmbed{
				errorEmbed("Не удалось выполнить действие", err),
			},
		})
		if sendErr != nil {
			log.Printf("Не удалось сообщить об ошибке: %v", sendErr)
		}
	}
	if !found {
		return
	}
	status, statusErr := b.service.GetStatus(ctx, name)
	if statusErr != nil {
		_, sendErr := s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{
			Flags: discordgo.MessageFlagsEphemeral,
			Embeds: []*discordgo.MessageEmbed{
				errorEmbed("Ошибка проверки статуса", statusErr),
			},
		})
		if sendErr != nil {
			log.Printf("Не удалось сообщить об ошибке статуса: %v", sendErr)
		}
		return
	}
	embeds := []*discordgo.MessageEmbed{statusEmbed(status)}
	components := statusButtons(status)
	if err == nil && parts[1] == "start" && i.Message != nil && i.Message.Flags&discordgo.MessageFlagsEphemeral != 0 {
		message, sendErr := s.ChannelMessageSendComplex(i.ChannelID, &discordgo.MessageSend{
			Embeds:     embeds,
			Components: components,
		})
		if sendErr != nil {
			log.Printf("Не удалось отправить карточку статуса: %v", sendErr)
			_, followupErr := s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{
				Flags:   discordgo.MessageFlagsEphemeral,
				Content: "Не удалось отправить карточку статуса в канал",
			})
			if followupErr != nil {
				log.Printf("Не удалось сообщить об ошибке: %v", followupErr)
			}
		}

		if sendErr == nil && message != nil && message.ID != "" && message.ChannelID != "" {
			b.updateStatusCard(s, message.ChannelID, message.ID, status)
			content := i.Message.Content + "\nСтатус сервера отправлен в канал."
			empty := []discordgo.MessageComponent{}
			_, editErr := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
				Content:    &content,
				Components: &empty,
			})
			if editErr != nil {
				log.Printf("Не удалось обновить ответ: %v", editErr)
			}
			return
		}
	}
	_, editErr := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Embeds:     &embeds,
		Components: &components,
	})
	if editErr != nil {
		log.Printf("Не удалось обновить статус: %v", editErr)
	}
}

// Обновляем только последнюю карточку статуса пока бот работает
func (b *Bot) updateStatusCard(s *discordgo.Session, channelID, messageID string, initialStatus domain.ServerStatus) {
	b.statusMu.Lock()
	if b.statusCancel != nil {
		b.statusCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.statusCancel = cancel
	b.statusMu.Unlock()

	changes := make(chan struct{}, 1)
	go func() {
		for ctx.Err() == nil {
			if err := b.service.WatchServer(ctx, initialStatus.ID, changes); err != nil && ctx.Err() == nil {
				log.Printf("Не удалось следить за журналом сервера: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()

	go func() {
		defer cancel()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		syncTicker := time.NewTicker(10 * time.Second)
		defer syncTicker.Stop()
		runStatusUpdates(ctx, initialStatus, ticker.C, syncTicker.C, changes,
			func(ctx context.Context) (domain.ServerStatus, error) {
				requestCtx, stop := context.WithTimeout(ctx, 10*time.Second)
				defer stop()
				return b.service.GetStatus(requestCtx, initialStatus.ID)
			},
			func(status domain.ServerStatus, statusErr error) error {
				var embeds []*discordgo.MessageEmbed
				components := []discordgo.MessageComponent{}
				if statusErr != nil {
					embeds = []*discordgo.MessageEmbed{errorEmbed("Ошибка проверки статуса", statusErr)}
				} else {
					embeds = []*discordgo.MessageEmbed{statusEmbed(status)}
					components = statusButtons(status)
				}
				b.statusMu.Lock()
				defer b.statusMu.Unlock()
				if ctx.Err() != nil {
					return ctx.Err()
				}
				_, err := s.ChannelMessageEditComplex(&discordgo.MessageEdit{
					Channel: channelID, ID: messageID, Embeds: &embeds, Components: &components,
				})
				if err != nil {
					log.Printf("Не удалось обновить карточку сервера: %v", err)
				}
				return err
			})
	}()
}

func runStatusUpdates(
	ctx context.Context,
	status domain.ServerStatus,
	ticks, syncTicks <-chan time.Time,
	changes <-chan struct{},
	getStatus func(context.Context) (domain.ServerStatus, error),
	render func(domain.ServerStatus, error) error,
) {
	var statusErr error
	for {
		refresh := false
		select {
		case <-ctx.Done():
			return
		case <-ticks:
		case <-syncTicks:
			refresh = true
		case <-changes:
			refresh = true
		}
		if refresh {
			status, statusErr = getStatus(ctx)
		}
		if ctx.Err() != nil || render(status, statusErr) != nil {
			return
		}
	}
}
