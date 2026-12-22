// Command garam-desktop is garam's desktop app: a window over the
// system's web view, a Go core that holds every socket and credential,
// and a page that calls the core's bound services (ADR-0202).
package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/frontend"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/administration"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation/filestore"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/documentask"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/engine/lookpath"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	secretkeyring "github.com/garamsh/garam/garam-desktop/internal/secret/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func main() {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	signedIn, err := account.FromEnvironment(os.Getenv, os.UserHomeDir, secretkeyring.Keyring{})
	if err != nil {
		log.Fatal(err)
	}
	updates, err := app.UpdateSourcesFromEnvironment(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	// Without its own path the app is not known to be the package's, and
	// is offered the download as before.
	executable, err := os.Executable()
	if err != nil {
		executable = ""
	}
	local := place.New(nil)
	var wails *application.App
	db, hub, cowork, automations, err := openHub(context.Background(), local, signedIn, notices{
		opened: func(n app.Notice) {
			if wails != nil {
				wails.Event.Emit(app.NoticeEvent, n)
			}
		},
		ended: func(n app.EndedNotice) {
			if wails != nil {
				wails.Event.Emit(app.EndedEvent, n)
			}
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	gate := app.NewNotifyGate(signedIn.Notifications, signedIn.SetNotification)
	speech := app.NewSpeech(signedIn.Language, systemLocale())
	var window *application.WebviewWindow
	botNotes := &botNotifications{gate: gate, list: local.Bots, messages: hub.Messages, organizations: hub.Organizations, usageTold: organizationsqlite.NewUsageTold(db), speech: speech, open: func(event string, data any) {
		window.Show()
		window.UnMinimise()
		window.Focus()
		wails.Event.Emit(event, data)
	}}
	shares := app.NewCoworkShareService(cowork, signedIn, cowork.Shares(), cowork, func(event string, data any) {
		wails.Event.Emit(event, data)
	})
	comments := app.NewCoworkCommentService(shares)
	if hub.BotComments != nil {
		hub.BotComments.Through(comments)
	}
	shareSync := app.NewCoworkShareSync(shares)
	opens := app.Opens{Access: hub.Access, Participants: hub.Participants, Notify: func(n app.Notice) { wails.Event.Emit(app.NoticeEvent, n) }}
	chats := app.WithHeldTasks(app.WithClusterChat(app.NewAccessedMessageService(hub.Messages, opens), signedIn), hub.HeldTasks)
	// The page's offers, and the ones the owner sends from the Inbox at a
	// bot's ask, go through one service (ADR-0335).
	registeredBots := app.NewRegisteredBotService(hub.Registered, hub.Access, app.DefaultIsolation(local, hub.Participants), app.IsolationOf(local))
	hub.Applications.Through(registeredBots)
	personalBots := app.NewPersonalBotService(local, hub.Registered, account.RegisteredBots{Client: signedIn}, hub.PersonalRemovals)
	// What a start missed is taken up now, and what a sign-in comes
	// after, by the account service below.
	go personalBots.Retry(context.Background())
	unsent := cowork.Unsent()
	hooks := app.AccountHooks{SignedIn: personalBots.Retry, Known: unsent.KeepFor}
	if hub.Apps != nil {
		hooks.Disconnected = hub.Apps.Unbind
	}
	coworkNodes := app.NewCoworkService(cowork, disk.OpenPins(disk.PinsPath(cowork.Location())), func(event string, data any) {
		wails.Event.Emit(event, data)
		if event == app.CoworkChanged {
			shareSync.Touch()
		}
	})
	accountService := app.NewAccountServiceWith(signedIn, gate, speech, hub.Decisions, hooks)
	closing := app.NewClosingService(func(quiet bool) { wails.Event.Emit(app.AppClosing, quiet) }, func() { wails.Quit() })
	wails = application.New(application.Options{
		Name: "garam",
		// Wails logs a bound call's arguments at debug, and the Claude
		// sign-in's code is one: the app never logs at debug (LOGIN-7).
		LogLevel: slog.LevelInfo,
		// A coded error reaches the page as its code, which the page words
		// in the person's language.
		MarshalError: app.MarshalError,
		// Signals are taken below, where no person is asked.
		DisableDefaultSignalHandler: true,
		// A quit that closes no window first is held the same way.
		ShouldQuit: func() bool { return !closing.Hold() },
		Services: []application.Service{
			application.NewService(app.NewPlaceService(local, personalBots)),
			application.NewService(app.NewBotStatusService(local, hub.Participants, hub.Board, hub.Material)),
			application.NewService(app.NewMaterialService(hub.Material)),
			application.NewService(app.NewLoginService(local)),
			application.NewService(app.NewEngineAccountService(local)),
			application.NewService(app.NewMemoryService(local)),
			application.NewService(app.NewScreenService(local, func(event string, data any) {
				wails.Event.Emit(event, data)
			})),
			application.NewService(accountService),
			application.NewService(app.NewParticipantService(hub.Participants, personalBots)),
			application.NewService(app.NewEngineService(engine.NewService(lookpath.Finder{}))),
			application.NewService(chats),
			application.NewService(app.NewSettingsService(hub.Permissions)),
			application.NewService(app.NewBotPermissionService(hub.Permissions, hub.Participants, hub.Decisions, hub.Connectors, hub.Secrets)),
			application.NewService(app.NewConnectorService(hub.Connectors)),
			application.NewService(app.NewSecretService(hub.Secrets)),
			application.NewService(&gatewayStart{secrets: hub.Secrets, gateway: gatewayProcess(), broker: hub.Broker, usage: hub.LLMUsage}),
			application.NewService(app.NewUpdateService(app.Version, updates, nil,
				app.FromRepository(executable, os.DirFS("/"), updates.Releases))),
			application.NewService(&delivery{messages: hub.Messages, tools: hub.Tools, registered: hub.Registered, access: hub.Access,
				egress: app.NewEgressNarrower(hub.Registered, hub.Decisions, local), apps: hub.Apps}),
			application.NewService(&repair{participants: hub.Participants}),
			application.NewService(app.NewAutomationService(hub.Automations, automations)),
			application.NewService(app.NewDocumentService(hub.Documents)),
			application.NewService(coworkNodes),
			application.NewService(app.WithUnlocked(app.NewCoworkPageService(cowork, signedIn, coworkNodes), func(ctx context.Context) error {
				// A locked Cowork took none of the hub's documents at start.
				return app.MoveDocuments(ctx, hub.Documents, cowork)
			})),
			application.NewService(app.NewCoworkTaskService(hub.Tasks, signedIn)),
			application.NewService(app.NewCoworkUnsentService(unsent)),
			application.NewService(shares),
			application.NewService(comments),
			application.NewService(&coworkShares{sync: shareSync}),
			application.NewService(app.NewCoworkRoomService(cowork, hub.Participants, func(event string, data any) {
				wails.Event.Emit(event, data)
			})),
			application.NewService(app.NewOrgCoworkService(signedIn)),
			application.NewService(app.NewOrgCoworkLiveService(signedIn, func(event string, data any) {
				wails.Event.Emit(event, data)
			})),
			application.NewService(app.NewDocumentAskService(documentask.New(cowork, hub.Registered, chats, signedIn, signedIn))),
			application.NewService(registeredBots),
			application.NewService(personalBots),
			application.NewService(app.NewOrganizationService(hub.Organizations, hub.Decisions, hub.Registered)),
			application.NewService(app.NewOrgMailService(signedIn)),
			application.NewService(app.NewOrgKeyService(signedIn)),
			application.NewService(app.NewAdministrationService(administration.NewService(app.AccountAdministration{Client: signedIn}))),
			application.NewService(app.NewShopService(signedIn)),
			application.NewService(app.NewMakerService(signedIn)),
			application.NewService(&scheduler{automations: hub.Automations}),
			application.NewService(&meetings{wakes: app.NewMeetingWakes(cowork, hub.Messages, hub.Participants, local, time.Now, place.ClockSleep)}),
			application.NewService(app.NewDaemonService(app.ExecRunner{}, app.UserDaemonFolders())),
			application.NewService(botNotes),
			application.NewService(closing),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(dist),
		},
	})
	window = wails.Window.NewWithOptions(windowOptions())
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if closing.Hold() {
			e.Cancel()
		}
	})
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		for range signals {
			closing.Signal()
		}
	}()
	if hub.Tasks != nil {
		// A task's move changes its page, so the screens read it again.
		hub.Tasks.OnChanged(func(page string) {
			wails.Event.Emit(app.CoworkChanged, app.CoworkNamed{Node: page})
			shareSync.Touch()
		})
	}
	err = wails.Run()
	if closeErr := db.Close(); closeErr != nil {
		log.Print(closeErr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// windowOptions is the app's one window.
func windowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:  "garam",
		URL:    "/",
		Width:  1100,
		Height: 750,
		// Narrower, Settings' list leaves its page too little room beside
		// the sidebar.
		MinWidth:  900,
		MinHeight: 600,
	}
}

// notices are what the core shows on the screen: a personal bot opening
// a registered bot's mailbox, and a registration that ended.
type notices struct {
	opened func(app.Notice)
	ended  func(app.EndedNotice)
}

// openHub opens the hub's database and wires the hub over it, with the
// operating system's user as the owner, and opens the personal Cowork
// kept beside it. It answers the folder the automations are kept in,
// beside it too.
func openHub(ctx context.Context, local *place.Client, signedIn *account.Client, notify notices) (*sql.DB, app.Hub, *disk.Store, string, error) {
	path, err := store.Path(os.Getenv, os.UserHomeDir)
	if err != nil {
		return nil, app.Hub{}, nil, "", err
	}
	current, err := user.Current()
	if err != nil {
		return nil, app.Hub{}, nil, "", err
	}
	maxAge, err := app.DecisionMaxAgeFromEnvironment(os.Getenv)
	if err != nil {
		return nil, app.Hub{}, nil, "", err
	}
	db, err := store.Open(ctx, path)
	if err != nil {
		return nil, app.Hub{}, nil, "", err
	}
	cowork, err := disk.Open(ctx, disk.Root(path), secretkeyring.Keyring{}, time.Now)
	if err != nil {
		return nil, app.Hub{}, nil, "", errors.Join(err, db.Close())
	}
	automations := filestore.Dir(path)
	services, err := tokenServices(os.Getenv)
	if err != nil {
		return nil, app.Hub{}, nil, "", errors.Join(err, db.Close())
	}
	hub, err := app.NewHub(ctx, db, cmp.Or(current.Name, current.Username), app.HubParts{
		Daemon: local, Keyring: keyring.Keyring{}, Values: secretkeyring.Keyring{}, Now: time.Now, Sleep: place.ClockSleep,
		Account: app.AccountOrganizations{Client: signedIn}, DecisionMaxAge: maxAge,
		Registered: account.RegisteredBots{Client: signedIn}, Notify: notify.opened, NotifyEnded: notify.ended,
		Isolation: app.IsolationOf(local), Egress: local, Cowork: cowork, Tasks: cowork, HeldTasks: cowork, Comments: cowork, Automations: automations,
		EgressDir: egresssocket.DefaultDir(), TokenServices: services,
		PersonalRemovals: app.OpenPersonalRemovals(filepath.Join(filepath.Dir(path), "personal-bot-removals.json")),
	})
	if err != nil {
		return nil, app.Hub{}, nil, "", err
	}
	// The hub's documents move into the personal Cowork once (ADR-0300);
	// a move cut short is taken up at the next start, and the app opens
	// meanwhile.
	if err := app.MoveDocuments(ctx, hub.Documents, cowork); err != nil {
		slog.ErrorContext(ctx, "the documents were not all moved into Cowork", "error", err)
	}
	return db, hub, cowork, automations, nil
}
