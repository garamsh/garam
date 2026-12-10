package main

import (
	"cmp"
	"context"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// openBotEvent asks the page to open the screen of the Bot it names.
// frontend/src/place.ts spells it too.
const openBotEvent = "open-bot"

// botKey is the notification's data that holds the Bot's name.
const botKey = "bot"

// botNotifications runs the notifiers for as long as the app runs. A
// desktop without a notification bus leaves the app running without
// notifications, where Wails' service registered by itself would end
// the start.
type botNotifications struct {
	list     func(context.Context) ([]place.Bot, error)
	messages message.Service
	open     func(bot string)
	system   *notifications.NotificationService
}

// ServiceStartup implements application.ServiceStartup. ctx ends when
// the app does.
func (b *botNotifications) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	system := notifications.New()
	if err := system.ServiceStartup(ctx, options); err != nil {
		log.Printf("no notifications: %v", err)
		return nil
	}
	b.system = system
	system.OnNotificationResponse(func(result notifications.NotificationResult) {
		if bot, ok := result.Response.UserInfo[botKey].(string); ok {
			b.open(bot)
		}
	})
	send := func(n app.Notification) error {
		return system.SendNotification(notifications.NotificationOptions{
			ID:    cmp.Or(n.ID, n.Bot),
			Title: n.Title,
			Body:  n.Body,
			Data:  map[string]interface{}{botKey: n.Bot},
		})
	}
	go app.NewNotifier(b.list, send, place.ClockSleep).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	go app.NewReplyNotifier(b.messages, send, place.ClockSleep).Run(ctx, func(err error) {
		log.Printf("notify: %v", err)
	})
	return nil
}

// ServiceShutdown implements application.ServiceShutdown.
func (b *botNotifications) ServiceShutdown() error {
	if b.system == nil {
		return nil
	}
	return b.system.ServiceShutdown()
}
