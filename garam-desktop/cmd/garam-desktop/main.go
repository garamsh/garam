// Command garam-desktop is garam's desktop app: a window over the
// system's web view, a Go core that holds every socket and credential,
// and a page that calls the core's bound services (ADR-0202).
package main

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/frontend"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/administration"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation/filestore"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/cloudkey"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/documentask"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/engine/lookpath"
	"github.com/garamsh/garam/garam-desktop/internal/engine/opencode"
	"github.com/garamsh/garam/garam-desktop/internal/fileserve"
	"github.com/garamsh/garam/garam-desktop/internal/handover"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	inboxsqlite "github.com/garamsh/garam/garam-desktop/internal/inbox/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/launched"
	messagedaemon "github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
	secretkeyring "github.com/garamsh/garam/garam-desktop/internal/secret/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
	"github.com/garamsh/garam/garam-desktop/internal/skill/catalog"
	skillgithub "github.com/garamsh/garam/garam-desktop/internal/skill/github"
	stoppedsqlite "github.com/garamsh/garam/garam-desktop/internal/stopped/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/update"
	"github.com/garamsh/garam/garam-desktop/internal/webkitgtk"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workersqlite "github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

func main() {
	// Before anything else of the app: an app that looks whether a version
	// it brought runs here asks for no more (internal/update).
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(update.VersionLine(versions.App, cmp.Or(app.Version, "none")))
		return
	}
	// The app never runs as root, whatever started it.
	if os.Geteuid() == 0 {
		log.Fatal("garam-desktop does not run as root")
	}
	if len(os.Args) > 1 && os.Args[1] == egress.KeeperCommand {
		if err := keepEgress(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	run := launched.FromEnvironment()
	// Whatever answers a command line without running the app goes above
	// the claim. A version that takes over from a running one claims
	// nothing, and waits for that one's name (desktop-update.md §The
	// button).
	links := &app.Links{}
	follow := follows{Run: run, before: handover.FromEnvironment(links.Launched)}
	if follow.before != nil {
		followInstance(links)
	} else {
		handed, err := onlyApp(run, links, os.Args)
		if err != nil {
			sayNotAnswering(systemLocale())
			log.Fatal(err)
		}
		if handed {
			return
		}
	}
	requireWebView()
	nameToastActivator("garam")
	parts := newBackground(follow.begins())
	// The work beside the parts ends with them.
	working, endWork := context.WithCancel(context.Background())
	defer endWork()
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
	hubPath, err := store.Path(os.Getenv, os.UserHomeDir)
	if err != nil {
		log.Fatal(err)
	}
	// The list of public skills is published with the releases.
	publicSkills := catalog.New(updates.Releases, filepath.Join(filepath.Dir(hubPath), "public-skills.json"), nil, time.Now)
	// Without its own path the app is not known to be the package's, and
	// is offered the download as before.
	executable, err := os.Executable()
	if err != nil {
		executable = ""
	}
	platform := app.PlatformOf(runtime.GOOS)
	// Where this PC runs no bot, no daemon is looked for, no program is
	// run for one and no egress gateway runs (ADR-0477).
	place.SetNoDaemon(!platform.BotsHere)
	local := place.New(nil)
	var runner app.Runner = app.NoRunner{}
	var gateway *egress.Runner
	if platform.BotsHere {
		runner = app.ExecRunner{}
		gateway = gatewayRunner(run.Tool() != "")
	}
	// A Mac that can hold garam's Linux is joined to it from the start, and
	// runs bots once one was set up and answers.
	linux, noLinux, system := (*macLinux)(nil), app.NoBots(""), ""
	if runtime.GOOS == "darwin" {
		linux, noLinux, system = joinLinux(working, hubPath)
	}
	egressDir, linuxEgress := gateway.Dir(), (*app.EgressLinux)(nil)
	if linux != nil {
		egressDir, linuxEgress = linuxGatewayDir(hubPath), &linux.egress
	}
	var wails *application.App
	// Asks the person where to save a file of this name, and answers
	// nothing where they chose no place.
	saveAs := func(name string) (string, error) {
		return wails.Dialog.SaveFile().SetFilename(name).PromptForSingleSelection()
	}
	speech := app.NewSpeech(signedIn.Language, systemLocale())
	clouds := cloudkey.New(os.UserHomeDir, time.Now)
	db, hub, cowork, automations, err := openHub(context.Background(), local, signedIn, egressDir, clouds, app.HubParts{
		PublicSkills: publicSkills, Tongue: speech.Tongue, OrgSkills: account.SkillAdmin{Client: signedIn},
		EgressLinux: linuxEgress,
	}, notices{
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
		workers: func() {
			if wails != nil {
				wails.Event.Emit(app.WorkersChanged)
			}
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	gate := app.NewNotifyGate(signedIn.Notifications, signedIn.SetNotification)
	var window *application.WebviewWindow
	botNotes := &botNotifications{gate: gate, list: local.Bots, messages: hub.Messages, participants: hub.Participants, given: hub.GivenWork, organizations: hub.Organizations, usageTold: organizationsqlite.NewUsageTold(db), speech: speech, open: func(event string, data any) {
		window.Show()
		window.UnMinimise()
		window.Focus()
		wails.Event.Emit(event, data)
	}}
	shares := app.NewCoworkShareService(cowork, signedIn, cowork.Shares(), cowork, hub.Messages, func(event string, data any) {
		wails.Event.Emit(event, data)
	})
	comments := app.NewCoworkCommentService(shares)
	if hub.BotComments != nil {
		hub.BotComments.Through(comments)
	}
	shareSync := app.NewCoworkShareSync(shares)
	opens := app.Opens{Access: hub.Access, Participants: hub.Participants, Notify: func(n app.Notice) { wails.Event.Emit(app.NoticeEvent, n) }}
	chats := app.WithCards(app.WithSecretGrants(app.WithHeldTasks(app.WithClusterChat(app.NewAccessedMessageService(hub.Messages, opens), signedIn), hub.HeldTasks), hub.Secrets), hub.Cards)
	// One service of the workers: its Run and every stop share a lock.
	workers := hub.Workers
	local.OnDelete(workers.BotLeaving, workers.BotGone, workers.BotStayed)
	// The page's offers, and the ones the owner sends from the Inbox at a
	// bot's ask, go through one service (ADR-0335).
	registeredBots := app.NewRegisteredBotService(hub.Registered, hub.Access)
	hub.Applications.Through(registeredBots)
	pc, err := store.PC(context.Background(), db)
	if err != nil {
		log.Fatal(err)
	}
	garam := account.RegisteredBots{Client: signedIn, PC: pc}
	personalBots := app.NewPersonalBotService(botsOf(local, linux), hub.Participants, hub.Registered, garam, hub.PersonalRemovals, hub.Errands.Removed, hub.Skills.Removed)
	app.ConnectRequests(hub, pc, garam.Webhooks(), app.RecordsOf(personalBots))
	// What a start missed is taken up now, and what a sign-in comes
	// after, by the account service below.
	go func() {
		select {
		case <-parts.ready:
			personalBots.Retry(working)
		case <-working.Done():
		}
	}()
	// The files of Cowork are served beside the app's own assets, and a
	// document framed from there reaches nothing of the app.
	files, err := fileserve.Listen(fileserve.AppOrigin(runtime.GOOS), time.Now)
	if err != nil {
		log.Fatal(err)
	}
	unsent := cowork.Unsent()
	reporter := presence.NewService(local, app.NewPresenceRoster(hub.Registered, garam, hub.PersonalRemovals),
		app.NewPresenceWork(hub.Messages, hub.HeldTasks), app.NewPresenceRunner(garam, hub.Errands.Touch, hub.Automations.Touch), hub.Registered, place.ClockSleep, time.Now)
	accountChanged := make(chan struct{}, 1)
	changed := func() {
		select {
		case accountChanged <- struct{}{}:
		default:
		}
	}
	var accountService *app.AccountService
	var noBots func() bool
	if runtime.GOOS == "darwin" {
		noBots = macHoldsNoBot(linux, noLinux)
	}
	devices := newRemoteUse(runtime.GOOS, remoteGiven{
		db: db, hub: hub, daemon: local, signedIn: signedIn, speech: speech, send: botNotes.sendAlways, noBots: noBots,
		farChanged: func() { wails.Event.Emit(app.RemoteFarChanged) },
		stopWorkers: func(ctx context.Context, bot, chat string) error {
			defer wails.Event.Emit(app.WorkersChanged)
			return workers.StopAll(ctx, bot, chat, worker.WhyByPerson)
		},
		open: func(url string) error { return wails.Browser.OpenURL(url) },
		finish: func(ctx context.Context, person string) error {
			return app.FinishSignInAs(ctx, accountService, person)
		},
	})
	hooks := app.AccountHooks{SignedIn: func(ctx context.Context) {
		devices.changed()
		reporter.Again()
		hub.Errands.Touch()
		hub.Automations.Purge()
		changed()
		// It asks garam once for each bot, which the sign-in does not
		// wait for.
		go personalBots.Retry(ctx)
	}, Known: unsent.KeepFor, Left: devices.left,
		Unfinished: app.OpenUnfinishedSignOut(filepath.Join(filepath.Dir(cowork.Location()), "sign-out-unfinished")),
		Another:    func() { wails.Event.Emit(app.RemoteAccountChanged) },
		SignedOut: func() {
			devices.changed()
			files.EndOrganizations()
			changed()
		}}
	if hub.Apps != nil {
		hooks.Unbind = hub.Apps.Unbind
	}
	coworkNodes := app.NewCoworkService(cowork, disk.OpenPins(disk.PinsPath(cowork.Location())), func(event string, data any) {
		wails.Event.Emit(event, data)
		if event == app.CoworkChanged {
			shareSync.Touch()
		}
	})
	ask := secretkeyring.Keyring{}.Unlock
	keyringLocked := secretservice.Reader(secretservice.Locked)
	accountService = app.WithOrganizationList(app.WithKeyringRead(
		app.WithKeyringAsk(app.NewAccountServiceWith(signedIn, gate, speech, hub.Decisions, hooks), ask), keyringLocked),
		hub.Organizations)
	app.FinishSignOut(working, accountService)
	moving := app.NewTaskMoving(working, parts.ready, cowork, place.ClockSleep)
	ownName := app.NewOwnName(hub.Participants, signedIn, time.Now)
	myInbox := app.NewMyInboxService(inbox.Tasks{Store: cowork.TaskRecords(), People: ownName},
		inboxsqlite.New(db), signedIn, moving, time.Now,
		app.WithWaiting(app.OwnerWaiting{Asked: chats, Sites: hub.Addresses, People: hub.Participants,
			Seats: registeredBots}),
		app.WithAnnouncements(signedIn), app.WithPageNotices(hub.Tasks))
	moving.Then(func(ctx context.Context, made []string) error {
		// What the owner did on a task as the app died wakes its bot now.
		var woke error
		if hub.TaskWakes != nil {
			woke = hub.TaskWakes.Sweep(ctx)
		}
		return errors.Join(myInbox.Settle(ctx, made), woke)
	})
	pages := app.WithKeyringAsk(app.WithUnlocked(app.NewCoworkPageService(cowork, signedIn, coworkNodes,
		disk.OpenMenus(disk.MenusPath(cowork.Location())), hub.Messages),
		func(ctx context.Context) error {
			// A locked Cowork took none of the hub's documents at start.
			return errors.Join(app.MoveDocuments(ctx, hub.Documents, cowork), moving.Move(ctx))
		}), ask)
	pages = app.WithRestored(pages, moving.Move)
	closing := app.NewClosingService(func(quiet bool) { wails.Event.Emit(app.AppClosing, quiet) }, func() { wails.Quit() },
		append(closingOptions(runtime.GOOS), app.WithRun(follow))...)
	handed := follow.handed()
	change := app.NewChangeService(app.Change{
		TurnOn: run.TurnOn, HandOver: hub.Tools.HandOver, TakeBack: hub.Tools.TakeBack,
		Window: func() app.WindowView { return viewOf(window) },
		Settle: func(ctx context.Context) {
			if err := signedIn.Settle(ctx); err != nil && errorx.KindOf(err) != errorx.KindUnauthenticated {
				slog.WarnContext(ctx, "the sign-in is not renewed before the change", "error", err)
			}
		},
		LetGo: func() {
			endWork()
			parts.handOver(partsWait)
			// It writes to the database until it ends.
			if err := personalBots.ServiceShutdown(); err != nil {
				slog.Error("what is told of the personal bots did not end", "error", err)
			}
			signedIn.Close()
			if err := db.Close(); err != nil {
				slog.Error("the hub's database is not closed", "error", err)
			}
		},
		Start: func(view handover.View, undoes string) (app.Follower, error) {
			return handover.Start(run.Tool(), view, undoes)
		},
		Forward: links.Forward,
		Copying: func(on bool) { wails.Event.Emit(app.DataCopying, on) },
		Quit: func() {
			time.AfterFunc(quitLimit, func() { os.Exit(0) })
			wails.Quit()
		},
	}, closing, handed)
	daemon := app.NewDaemonUpdate(run, runner, local, place.ClockSleep, func() { wails.Event.Emit(app.DaemonChanged) })
	stops := stoppedsqlite.New(db)
	switcher := app.NewIsolationSwitchService(runner, local, hub.Registered,
		hub.Participants, hub.Messages, hub.Automations.Purge, stops, workers)
	daemonService := app.NewDaemonService(runner, app.UserDaemonFolders())
	places := app.NewPlaceService(local, personalBots, func(folder string) error {
		return wails.Env.OpenFileManager(folder, false)
	}, hub.Registered, app.WithChats(chats), app.WithSideChats(hub.Messages.ChatOfSide), app.WithPauses(hub.Errands), app.WithSpent(hub.Secrets.Spent), app.WithSecrets(hub.Secrets), app.WithStops(stops))
	platformService := app.NewPlatformService(platform)
	if noLinux != "" {
		platformService.SetNoBots(noLinux, system)
	}
	keeper := gatewayKeeper(nil)
	if gateway != nil {
		keeper = gateway
	}
	var linuxKept *linuxGateway
	var here *app.LinuxHere
	if linux != nil {
		linux.setup.Bots = app.EveryBotOf(places, personalBots, hub.Registered, hub.Participants)
		here = app.NewLinuxHere(linux, func(is bool) {
			place.SetNoDaemon(!is)
			platformService.SetBotsHere(is)
			if is {
				reporter.Again()
				hub.Errands.Touch()
				hub.Automations.Purge()
				go personalBots.Retry(working)
			}
			if wails != nil {
				wails.Event.Emit(app.PlatformChanged)
			}
		})
		linuxKept = &linuxGateway{here: here, broker: linux.folder.TokenBroker(),
			linux: linux.follower}
		keeper = linuxKept
	}
	// The bots of a Mac run in its Linux, whose daemon fetches the engines
	// and says which it holds.
	engines, fetcher := engine.NewService(lookpath.Finder{}, opencode.Models{Program: lookpath.Opencode}), app.EngineFetcher(nil)
	if linux != nil {
		engines, fetcher = engine.NewFetchedService(app.HeldEngines(local)), local
	}
	options := application.Options{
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
		ShouldQuit: func() bool { return mayQuit(closing.Hold, func() { window.Show() }) },
		Services: []application.Service{
			app.Bound(places),
			app.Bound(app.NewBotStatusService(local, hub.Participants, hub.Board, hub.Material, hub.Apart)),
			app.Bound(switcher),
			app.Bound(app.NewMaterialService(hub.Material)),
			app.Bound(app.NewLoginService(local)),
			app.Bound(app.NewEngineAccountService(local, func(folder string) error {
				return wails.Env.OpenFileManager(folder, false)
			})),
			app.Bound(app.NewCloudService(hub.Secrets, hub.Participants, clouds, local)),
			app.Bound(app.NewMemoryService(local)),
			app.Bound(app.NewScreenService(local, func(event string, data any) {
				wails.Event.Emit(event, data)
			})),
			app.Bound(accountService),
			app.Bound(app.NewParticipantService(hub.Participants, personalBots, hub.Registered)),
			app.Bound(app.NewEngineService(engines)),
			app.Bound(app.NewEngineFetchService(fetcher)),
			app.Bound(chats),
			app.Bound(app.NewSettingsService(hub.Permissions)),
			app.Bound(app.NewWakingService(hub.Messages, hub.WakeBarrier)),
			app.Bound(app.NewGivenWorkService(hub.GivenWork)),
			app.Bound(app.NewStopSwitchService(hub.Messages)),
			app.Bound(app.NewUnknownSideService(local, worker.NewReader(workersqlite.New(db)).SideBots,
				app.ChatSides(local.Bots, hub.Messages.Chats))),
			app.Bound(app.NewWorkerService(worker.NewReader(workersqlite.New(db)),
				app.NewWorkerActs(workers, chats, messagedaemon.New(local), func() {
					if wails != nil {
						wails.Event.Emit(app.WorkersChanged)
					}
				}, places.OpenBotFolders), true)),
			app.Bound(app.NewBotPermissionService(hub.Permissions, hub.Participants, hub.Decisions, hub.Connectors, hub.Secrets)),
			app.Bound(app.WithKeyringAsk(app.NewConnectorService(hub.Connectors), ask)),
			app.Bound(hub.WorkerApps),
			app.Bound(app.NewSkillService(hub.Skills, app.SkillSources{
				List: publicSkills, GitHub: skillgithub.New(), Tongue: speech.Tongue,
				Orgs:    account.SkillAdmin{Client: signedIn},
				Applied: account.SkillAdmin{Client: signedIn},
				Listed:  hub.Organizations,
				PickFile: func() (string, error) {
					return wails.Dialog.OpenFile().AddFilter("Markdown, text", "*.md;*.txt").PromptForSingleSelection()
				},
			})),
			parts.of(&skillList{publicSkills}),
			app.Bound(app.WithKeyringAsk(app.NewSecretService(hub.Secrets, hub.Addresses), ask)),
			parts.of(&gatewayStart{secrets: hub.Secrets, addresses: hub.Addresses, gateway: keeper, broker: hub.Broker, usage: hub.LLMUsage, account: accountChanged, cloud: clouds}),
			app.Bound(app.NewUpdateService(app.Version, updates, nil,
				app.FromRepository(executable, os.DirFS("/"), updates.Releases),
				app.InApp(run, update.New(updates.Releases, versions.KeysPath), filepath.Dir(executable)), app.WithDaemon(daemon),
				app.CutsWork(gateway.CutsWork), app.OnSystem(runtime.GOOS))),
			parts.of(&daemonFollows{daemon}),
			parts.of(&delivery{messages: hub.Messages, tools: hub.Tools, registered: hub.Registered, access: hub.Access,
				egress: app.NewEgressNarrower(hub.Registered, hub.Decisions, local), apps: hub.Apps, appsHeld: appsHeld(linux), presence: reporter, errands: hub.Errands,
				tellRuns: hub.TellRuns, given: hub.GivenWork, sweep: hub.SweepRequests}),
			parts.of(&repair{participants: hub.Participants}),
			app.Bound(app.NewAutomationService(hub.Automations, automations)),
			app.Bound(app.NewAutomationListService(hub)),
			app.Bound(app.NewDocumentService(hub.Documents)),
			app.Bound(coworkNodes),
			app.Bound(app.NewCoworkFileService(cowork,
				func(org string) app.FileSpace { return signedIn.OrgFiles(org) }, files, coworkNodes,
				saveAs)),
			app.Bound(pages),
			app.Bound(app.NewErrandService(signedIn, app.WithErrands(hub.Errands, pc))),
			app.Bound(app.NewWorkTaskService(worktask.Personal{
				Store: cowork.TaskRecords(), People: ownName, Pages: bottool.PersonalCowork{Nodes: cowork},
			}, signedIn, moving, app.WithWorkErrands(hub.Errands), app.WithOwnName(ownName))),
			app.Bound(myInbox),
			app.Bound(app.NewCoworkUnsentService(unsent)),
			app.Bound(shares),
			app.Bound(comments),
			parts.of(&coworkShares{sync: shareSync}),
			app.Bound(app.NewCoworkRoomService(cowork, hub.Participants, func(event string, data any) {
				wails.Event.Emit(event, data)
			})),
			app.Bound(app.NewDirectMessageService(signedIn)),
			app.Bound(app.NewOrgCoworkService(signedIn)),
			app.Bound(app.NewSharedWithService(signedIn)),
			app.Bound(app.NewOrgCoworkLiveService(signedIn, func(event string, data any) {
				wails.Event.Emit(event, data)
			})),
			app.Bound(app.NewDocumentAskService(documentask.New(cowork, hub.Registered, app.PassedOn(chats), signedIn, signedIn))),
			app.Bound(registeredBots),
			app.Bound(app.NewSeatMemoryService(hub.Registered, local, app.PassedOn(chats))),
			app.Bound(personalBots),
			app.Bound(app.NewOrganizationService(hub.Organizations, hub.Decisions, hub.Registered, app.LeftSkills(hub.Skills, account.SkillAdmin{Client: signedIn}))),
			app.Bound(app.NewTeamService(app.AccountTeams{Client: signedIn})),
			app.Bound(app.NewSeatAdminService(account.SeatAdmin{Client: signedIn})),
			app.Bound(app.NewSkillAdminService(account.SkillAdmin{Client: signedIn})),
			app.Bound(app.NewOrgMailService(signedIn)),
			app.Bound(app.NewOrgKeyService(signedIn)),
			app.Bound(app.NewSlackLinkService(signedIn)),
			app.Bound(app.NewBotEmailService(signedIn, saveAs)),
			app.Bound(app.NewAdministrationService(administration.NewService(app.AccountAdministration{Client: signedIn}))),
			app.Bound(app.NewShopService(signedIn)),
			app.Bound(app.NewMakerService(signedIn)),
			parts.of(&online{garam: signedIn}),
			parts.of(&scheduler{automations: hub.Automations}),
			parts.of(&meetings{wakes: app.NewMeetingWakes(cowork, hub.Messages, hub.Participants, hub.WakeBarrier, time.Now, place.ClockSleep)}),
			parts.of(&githubWaits{waits: hub.GitHubWaits}),
			parts.of(&workerLoops{runs: workers, teller: worker.NewTeller(workersqlite.New(db), hub.Messages)}),
			app.Bound(daemonService),
			parts.of(botNotes),
			app.Bound(closing),
			app.Bound(change),
			app.Bound(app.NewLinkService(links)),
			app.Bound(platformService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(dist),
		},
	}
	if linux != nil {
		options.Services = append(options.Services, app.Bound(app.NewLinuxService(working, linux.setup, linux.settings)))
	}
	if devices.runs != nil {
		options.Services = append(options.Services, parts.of(devices.runs), *devices.screen)
	}
	// What ends once the window has.
	end := sync.OnceFunc(func() {
		// Work with no end of its own may be refreshing the session still.
		// A Mac's app ends for good, by a quit or by the system's end, and
		// its Linux with it. A process ends inside Run there, so what ends
		// the work beside the app is not left to main.
		if linux != nil {
			endWork()
			linux.quit()
		}
		signedIn.Close()
		if err := files.Close(); err != nil {
			log.Print(err)
		}
		if err := db.Close(); err != nil {
			log.Print(err)
		}
	})
	if runtime.GOOS == "darwin" {
		// A quit ends the process inside Run.
		options.PostShutdown = end
	}
	// An upload nothing has been sent to for a day goes.
	go func() {
		for range time.Tick(time.Hour) {
			if working.Err() != nil {
				return
			}
			if err := cowork.SweepUploads(working); err != nil {
				slog.Warn("abandoned uploads were not cleared", "error", err)
			}
		}
	}()
	// A daemon the install enabled and nothing has started yet is started.
	if platform.BotsHere {
		go app.StartUnrunDaemon(working, daemonService)
		// What a switch of isolation left stopped in an earlier run is started.
		go app.ResumeStopped(working, switcher)
		go app.WatchKept(working, switcher)
	}
	options.KeyBindings = pageKeys(runtime.GOOS)
	handKey := fileserve.Shut(&options, files.Origin())
	wails = application.New(options)
	window = wails.Window.NewWithOptions(placed(windowOptions(), handed))
	moveTo(window, handed)
	handKey(window)
	webkitgtk.ForgetPresses(window)
	wails.Event.On(screenFaultEvent, func(e *application.CustomEvent) { logScreenFault(e.Data) })
	webkitgtk.SideButtons(window, func(by int) { wails.Event.Emit(app.Walk, by) })
	links.Attach(func() {
		window.Show()
		window.UnMinimise()
		window.Focus()
	}, func() { wails.Event.Emit(app.LinkOpened) })
	// Once the window is there to be told.
	if linux != nil {
		go here.Run(working, place.ClockSleep)
		linux.start(working)
	}
	// The address this launch was made with, if any.
	links.Launched(os.Args)
	keepWindow(runtime.GOOS, wails, window, links, closing)
	go func() {
		select {
		case <-parts.ready:
		case <-working.Done():
			return
		}
		// A keyring still locked leaves it to the unlock above.
		if cowork.Locked() == nil {
			if err := moving.Move(working); err != nil {
				slog.Error("the personal tasks were not all moved", "error", err)
			}
		}
		app.WhenUnlocked(working, keyringLocked, place.ClockSleep, keyringWatch,
			app.CoworkWaiter(pages), app.GatewayWaiter(hub.Secrets))
	}()
	go func() {
		if err := run.FollowShutdown(context.Background(), dbus.ConnectSystemBus); err != nil {
			slog.Info("a restart of the PC is not told apart from a failure of the app", "error", err)
		}
	}()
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
	end()
	if err != nil {
		log.Fatal(err)
	}
}

// onlyApp is [claimInstance] for a run the launcher may watch. One that
// ends here did what it was opened for, or could not for a reason of the
// other app's, and is no failure of its version.
func onlyApp(run *launched.Run, links *app.Links, args []string) (handed bool, err error) {
	handed, err = claimInstance(links, args, run.Joins())
	if handed || err != nil {
		run.Ends()
	}
	return handed, err
}

// keyringWatch is how often what a locked keyring holds back reads
// whether it has been unlocked.
const keyringWatch = 5 * time.Second

// windowOptions is the app's one window.
func windowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:  "garam",
		URL:    pageURL(runtime.GOOS, os.Getenv),
		Width:  1100,
		Height: 750,
		// Narrower, Settings' list leaves its page too little room beside
		// the sidebar.
		MinWidth:  900,
		MinHeight: 600,
	}
}

// pageURL is the window's page. On Linux its address says that the
// engine is WebKitGTK and what GTK draws the window over, since both end
// a drag in ways of their own (frontend/src/webkit-drags.ts).
func pageURL(goos string, getenv func(string) string) string {
	if goos != "linux" {
		return "/"
	}
	backend, _, _ := strings.Cut(getenv("GDK_BACKEND"), ",")
	if backend == "" && getenv("WAYLAND_DISPLAY") == "" {
		backend = "x11"
	}
	return "/?webkitgtk=" + url.QueryEscape(cmp.Or(backend, "wayland"))
}

// pageKeys are the keys that Wails acts on by itself unless they are
// bound. On Linux it takes back writing at each Ctrl+Z, also where the
// page took back something else, so the page does it alone
// (frontend/src/undo-writing.ts).
func pageKeys(goos string) map[string]func(application.Window) {
	if goos != "linux" {
		return nil
	}
	left := func(application.Window) {}
	return map[string]func(application.Window){"Ctrl+Z": left, "Ctrl+Shift+Z": left}
}

// notices are what the core shows on the screen: a personal bot opening
// a registered bot's mailbox, and a registration that ended.
type notices struct {
	opened func(app.Notice)
	ended  func(app.EndedNotice)
	// workers says that how a worker reads has changed.
	workers func()
}

// openHub opens the hub's database and wires the hub over it, with the
// operating system's user as the owner and the egress gateway in
// egressDir, and opens the personal Cowork kept beside it. It answers
// the folder the automations are kept in, beside it too.
func openHub(ctx context.Context, local *place.Client, signedIn *account.Client, egressDir string, clouds *cloudkey.Keys, skills app.HubParts,
	notify notices,
) (*sql.DB, app.Hub, *disk.Store, string, error) {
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
	pc, err := store.PC(ctx, db)
	if err != nil {
		return nil, app.Hub{}, nil, "", errors.Join(err, db.Close())
	}
	// The start asks for a locked keyring once. Dismissed, it is asked
	// again by a step of the person's own alone, and what needs it
	// meanwhile is refused as locked.
	if err := (secretkeyring.Keyring{}).Unlock(ctx); err != nil {
		slog.WarnContext(ctx, "the keyring stays locked", "error", err)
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
	garam := account.RegisteredBots{Client: signedIn, PC: pc}
	hub, err := app.NewHub(ctx, db, personName(runtime.GOOS, current), app.HubParts{
		Daemon: local, Keyring: keyring.Keyring{}, Values: secretkeyring.Keyring{}, Now: time.Now, Sleep: place.ClockSleep,
		Cloud:   app.CloudOf(os.UserHomeDir, clouds),
		Account: app.AccountOrganizations{Client: signedIn}, DecisionMaxAge: maxAge,
		Registered: garam, Errands: garam.Errands(), Notify: notify.opened, NotifyEnded: notify.ended,
		Isolation: app.IsolationOf(local), Egress: local, Seats: local, Cowork: cowork, Tasks: cowork, TaskRecords: cowork.TaskRecords(), TasksMoved: cowork.TasksMoved, InboxMarks: inboxsqlite.New(db), HeldTasks: cowork, Comments: cowork, Automations: automations,
		EgressDir: egressDir, TokenServices: services,
		PersonalRemovals: app.OpenPersonalRemovals(filepath.Join(filepath.Dir(path), "personal-bot-removals.json")),
		PublicSkills:     skills.PublicSkills, Tongue: skills.Tongue, OrgSkills: skills.OrgSkills,
		WorkerTools:    true,
		WorkersChanged: notify.workers,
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
