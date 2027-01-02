package main

import (
	"cmp"
	"context"
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// openBotEvent asks the page to open the screen of the Bot it names.
// frontend/src/core/place.ts spells it and the one below too.
const openBotEvent = "open-bot"

// openChatEvent asks the page to open the chat and the message a
// chatOpened names.
const openChatEvent = "open-chat"

// The notification's data: the Bot's name or the chat's participant
// and message.
const (
	botKey     = "bot"
	chatKey    = "chat"
	messageKey = "message"
	threadKey  = "thread"
)

// chatOpened is what openChatEvent carries: the participant whose chat
// with the person to open, and the message in it to show.
type chatOpened struct {
	Participant string `json:"participant"`
	Message     string `json:"message"`
	// Chat is which of the participant's chats holds it, absent where
	// that is not known.
	Chat string `json:"chat,omitempty"`
}

// botNotifications runs the notifiers for as long as the app runs. A
// desktop without a notification bus leaves the app running without
// notifications, where Wails' service registered by itself would end
// the start.
type botNotifications struct {
	// gate says which kinds the person wants raised.
	gate     *app.NotifyGate
	list     func(context.Context) ([]place.Bot, error)
	messages message.Service
	// participants names the bot a notification is about.
	participants app.Named
	// given says which bots others' work waits for.
	given *givenwork.Service
	// organizations is read for the stops that tell the person's
	// organizations' administrators.
	organizations organization.Service
	// usageTold keeps which stops were told of.
	usageTold app.UsageTold
	// speech picks the language a notification is worded in.
	speech *app.Speech
	// open raises the window and emits event with data.
	open func(event string, data any)
	// system is nil until this service started, and where the desktop
	// has no notification bus.
	system atomic.Pointer[notifications.NotificationService]
}

// errNoNotifications is a notification with nothing to raise it by.
var errNoNotifications = errorx.New(errorx.KindUnavailable, "this desktop raises no notifications")

// sendAlways raises n whatever kinds the person turned off.
func (b *botNotifications) sendAlways(n app.Notification) error {
	system := b.system.Load()
	if system == nil {
		return errNoNotifications
	}
	return raise(system, n)
}

func raise(system *notifications.NotificationService, n app.Notification) error {
	return system.SendNotification(notifications.NotificationOptions{
		ID:    cmp.Or(n.ID, n.Bot),
		Title: n.Title,
		Body:  n.Body,
		Data:  data(n),
	})
}

// ServiceStartup implements application.ServiceStartup. ctx ends when
// the app does.
func (b *botNotifications) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	system := notifications.New()
	if err := system.ServiceStartup(ctx, options); err != nil {
		log.Printf("no notifications: %v", err)
		return nil
	}
	b.system.Store(system)
	system.OnNotificationResponse(func(result notifications.NotificationResult) {
		if event, data, ok := opened(result.Response.UserInfo); ok {
			b.open(event, data)
		}
	})
	// The person's settings are read before anything is told, so one they
	// turned off is not raised by this run's first pass; a read that
	// fails leaves every kind raised.
	if err := b.gate.Refresh(ctx); err != nil && !errorx.IsKind(err, errorx.KindUnauthenticated) {
		log.Printf("notify: %v", err)
	}
	send := func(n app.Notification) error {
		if !b.gate.Allows(n) {
			return nil
		}
		return raise(system, n)
	}
	go b.gate.Run(ctx, place.ClockSleep, func(err error) {
		log.Printf("notify: %v", err)
	})
	go app.NewNotifier(b.list, send, place.ClockSleep, b.speech).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	go app.NewUsageNotifier(b.organizations, b.usageTold, send, place.ClockSleep, b.speech).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	go app.NewReplyNotifier(b.messages, send, place.ClockSleep, b.speech).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	go app.NewWakeNotifier(b.messages, b.participants, send, place.ClockSleep, b.speech).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	go app.NewGivenNotifier(b.given, b.participants, send, place.ClockSleep, b.speech).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	return nil
}

// ServiceShutdown implements application.ServiceShutdown.
func (b *botNotifications) ServiceShutdown() error {
	system := b.system.Load()
	if system == nil {
		return nil
	}
	return system.ServiceShutdown()
}

// data is what a click on n carries back: the chat and message it
// tells of, or else its Bot.
func data(n app.Notification) map[string]interface{} {
	if n.Chat != "" {
		return map[string]interface{}{chatKey: n.Chat, messageKey: n.ID, threadKey: n.Thread}
	}
	return map[string]interface{}{botKey: n.Bot}
}

// opened is the event a click on a notification carrying data emits,
// and what the event carries: the chat and message it tells of, or
// else its Bot.
func opened(data map[string]interface{}) (event string, carried any, ok bool) {
	chat, isChat := data[chatKey].(string)
	id, hasID := data[messageKey].(string)
	if isChat && hasID {
		thread, _ := data[threadKey].(string)
		return openChatEvent, chatOpened{Participant: chat, Message: id, Chat: thread}, true
	}
	if bot, ok := data[botKey].(string); ok {
		return openBotEvent, bot, true
	}
	return "", nil, false
}
