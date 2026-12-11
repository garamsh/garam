// Command garam-desktop is garam's desktop app: a window over the
// system's web view, a Go core that holds every socket and credential,
// and a page that calls the core's bound services (ADR-0202).
package main

import (
	"cmp"
	"context"
	"database/sql"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"os/user"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/frontend"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	automationsqlite "github.com/garamsh/garam/garam-desktop/internal/automation/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/keyring"
	connectormcp "github.com/garamsh/garam/garam-desktop/internal/connectors/mcp"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/oauth"
	connectorsqlite "github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	documentsqlite "github.com/garamsh/garam/garam-desktop/internal/document/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	productsqlite "github.com/garamsh/garam/garam-desktop/internal/product/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/registration"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func main() {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	signedIn, err := account.FromEnvironment(os.Getenv, os.UserHomeDir)
	if err != nil {
		log.Fatal(err)
	}
	local := place.New(nil)
	hub, participants, permissions, messages, err := openHub(context.Background(), local)
	if err != nil {
		log.Fatal(err)
	}
	automations := automation.NewService(automationsqlite.New(hub), participants, messages, time.Now)
	documents := document.NewService(documentsqlite.New(hub), participants, time.Now)
	products := product.NewService(productsqlite.New(hub), participants, waker{messages: messages}, time.Now)
	connected := connectors.NewService(connectorsqlite.New(hub), keyring.Keyring{}, permissions, messages,
		connectormcp.New(), oauth.New(), connectors.GitHub)
	var window *application.WebviewWindow
	var wails *application.App
	botNotes := &botNotifications{list: local.Bots, messages: messages, titles: titles(products), open: func(event, data string) {
		window.Show()
		window.UnMinimise()
		window.Focus()
		wails.Event.Emit(event, data)
	}}
	wails = application.New(application.Options{
		Name: "garam",
		// Wails logs a bound call's arguments at debug, and the Claude
		// sign-in's code is one: the app never logs at debug (LOGIN-7).
		LogLevel: slog.LevelInfo,
		Services: []application.Service{
			application.NewService(app.NewPlaceService(local)),
			application.NewService(app.NewLoginService(local)),
			application.NewService(app.NewAccountService(signedIn)),
			application.NewService(app.NewRegistrationService(registration.New(signedIn, local))),
			application.NewService(app.NewParticipantService(participants)),
			application.NewService(app.NewMessageService(messages)),
			application.NewService(app.NewSettingsService(permissions)),
			application.NewService(app.NewConnectorService(connected)),
			application.NewService(&delivery{messages: messages, tools: bottooldaemon.New(
				bottool.NewService(messages, participants, documents, products, connected), participants, local,
				place.ClockSleep)}),
			application.NewService(&repair{participants: participants}),
			application.NewService(app.NewAutomationService(automations)),
			application.NewService(app.NewDocumentService(documents)),
			application.NewService(app.NewProductService(products)),
			application.NewService(&resume{products: products}),
			application.NewService(&scheduler{automations: automations}),
			application.NewService(app.NewDaemonService(app.ExecRunner{})),
			application.NewService(botNotes),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(dist),
		},
	})
	window = wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "garam",
		URL:   "/",
	})
	err = wails.Run()
	if closeErr := hub.Close(); closeErr != nil {
		log.Print(closeErr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// openHub opens the hub's database, its participants, its permissions
// and its messages, with the operating system's user as the owner.
func openHub(ctx context.Context, local *place.Client) (
	*sql.DB, participant.Service, permission.Service, message.Service, error,
) {
	path, err := store.Path(os.Getenv, os.UserHomeDir)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	current, err := user.Current()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	db, err := store.Open(ctx, path)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	participants := participant.NewService(sqlite.New(db), daemon.New(local))
	if err := participants.EnsureOwner(ctx, cmp.Or(current.Name, current.Username)); err != nil {
		return nil, nil, nil, nil, err
	}
	kept := messagesqlite.New(db)
	permissions := permission.NewService(permissionsqlite.New(db), participants, kept, time.Now)
	messages := message.NewService(kept, participants, permissions, messagedaemon.New(local), time.Now)
	return db, participants, permissions, messages, nil
}
