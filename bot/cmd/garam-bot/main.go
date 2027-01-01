// Command garam-bot runs Bots of interface 1 v1alpha1: "garam-bot run" reads one Bot from a file, or
// hosts each Bot of a directory in a part of its own, obtains each bot's garam token from its place's
// connector and runs it, and "garam-bot probe" answers the status contract a container's probe asks
// (ADR 0033, ADR 0042, ADR 0047). "garam-bot workspace" serves a
// workspace's gRPC data plane (files and exec), whose operations its subcommands call, and its MCP
// server, the in-workspace tools a harness may be given (ADR 0027, ADR 0028, ADR 0040).
// "garam-bot daemon" serves one place's local API, interface 12, on its socket, and runs its Bots in
// one host child "garam-bot run" (ADR 0047, ADR 0051). "garam-bot sandbox-guest" is the host
// sandbox's guest helper, which the host sandbox provider runs in each workspace (ADR 0220).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/workspace/shell"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
	"github.com/garamsh/garam/bot/pkg/tracing"
)

// version is the binary's build version, which the package build sets from the package version
// (Makefile §packages, garam-bot#1449). A build that sets none reports the module's own, "(devel)".
var version = ""

func main() {
	os.Exit(run())
}

// run is the binary's whole behaviour, returned as its exit status.
func run() int {
	// The workspace's executor execs this binary as its resource-limit shim for every untrusted
	// child (ADR 0008). The verb short-circuits the command tree: the shim caps itself and execs
	// the child's command, so it never returns to run a subcommand.
	// The host sandbox shows this binary at a path of its own as what an engine puts before every
	// command (garam ADR-0469). It runs the command and answers its end, so it runs none of this program's.
	// So too, by its name, as what a command puts before another to run it big.
	if len(os.Args) > 0 {
		if code, ok := guest.Named(os.Args[0], os.Args[1:], os.Stderr); ok {
			return code
		}
	}
	shell.ShimIfRequested()
	// The host sandbox runs this binary as its guest helper, whose stages take their own arguments
	// and end the process, so they never reach the command tree either (ADR 0220).
	if len(os.Args) > 1 && os.Args[1] == guestCommand {
		return guest.Main(os.Args[2:], os.Stderr)
	}
	// And as the runner of one workspace (garam ADR-0395), which is no command of a person's.
	if len(os.Args) > 1 && os.Args[1] == runnerCommand {
		return hostworkspace.RunnerMain(os.Args[2:], os.Stderr)
	}

	err := NewRootCommand().Execute()
	reportCommandError(err)

	return exitStatus(err)
}

// reportCommandError prints the error of a command that is not a workspace operation as one
// "Error: <message>" line on stderr, which is the only diagnosis a failed start has. An operation
// prints its own JSON failure object, so it is not printed twice.
func reportCommandError(err error) {
	var op *operationError
	if err == nil || errors.As(err, &op) {
		return
	}
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
}

// NewRootCommand builds the garam-bot command tree. It is the package's one export: main runs it,
// and the package's tests drive the binary through it.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "garam-bot",
		Short:         "Run one Bot from a file, or host the Bots of a directory, and probe whether they run",
		SilenceUsage:  true,
		SilenceErrors: true,
		// `--version` prints it, by which garam's app tells that a version it brought to the PC runs there
		// (garam ADR-0395).
		Version: version,
	}
	root.AddCommand(newRunCommand(), newProbeCommand(), newSendCommand(), newStatusCommand(), newWorkspaceCommand(), newDaemonCommand(), newAdmitCommand(),
		newSystemStateCommand(), newDiskCommand())
	root.AddCommand(newIsolationCommands()...)

	return root
}

// guestCommand is the verb the host sandbox provider runs this binary with as its guest helper.
const guestCommand = "sandbox-guest"

// runnerCommand is the verb the host sandbox provider runs this binary with as a workspace's runner.
const runnerCommand = "workspace-runner"

// defaultInboxDir is where the manager mounts a Bot's inbox, and where send writes by default.
const defaultInboxDir = "/run/garam-bot/inbox"

// defaultStatusFile is where run writes the status and probe reads it, on a volume both share.
const defaultStatusFile = "/run/garam-bot/status.json"

// taskWait is how long after SIGTERM the process of one Bot lets its task in hand go on. Kubernetes gives a Pod 30
// seconds to end, so it leaves the time to answer the task and write the last status.
const taskWait = 20 * time.Second

func newRunCommand() *cobra.Command {
	var options bot.Options
	var terminationLog string
	command := &cobra.Command{
		Use:   "run",
		Short: "Run the one Bot in --bot-file, or host each Bot in --bots-dir or assigned at --hosting-url, until SIGTERM",
		RunE: func(command *cobra.Command, _ []string) error {
			logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
			options.Logger = logger
			options.Now = time.Now
			options.HeartbeatInterval = bot.HeartbeatInterval
			options.BotsInterval = bot.BotsInterval
			options.TaskWait = taskWait
			ctx, stop := signal.NotifyContext(command.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			// Each task's span goes where the standard OTEL_* variables name, and nowhere where they name
			// no endpoint (garam#2961).
			stopTracing, err := tracing.Start(ctx, "garam-bot")
			if err != nil {
				return fmt.Errorf("start tracing: %w", err)
			}
			defer flushTraces(ctx, stopTracing)

			// Not cobra's required flag: its refusal would exit before the termination message is
			// written, and a container started with no --bot-file would report no reason.
			if options.BotFile == "" && options.BotsDir == "" && options.HostingURL == "" {
				err = fmt.Errorf("%w: none of --bot-file, --bots-dir and --hosting-url given", bot.ErrBotInvalid)
			} else {
				err = bot.NewService(options).Run(ctx)
			}
			if err == nil {
				return nil
			}
			logger.Error("bot not started", "reason", bot.ReasonOf(err), "error", err)
			// The kubelet reports this file as the container's termination message.
			message := fmt.Sprintf("%s: %v", bot.ReasonOf(err), err)
			if writeErr := os.WriteFile(terminationLog, []byte(message), 0o644); writeErr != nil {
				logger.Error("termination message not written", "path", terminationLog, "error", writeErr)
			}

			return err
		},
	}
	flags := command.Flags()
	flags.StringVar(&options.BotFile, "bot-file", "", "file holding the one Bot to run; it, --bots-dir or --hosting-url is required")
	flags.StringVar(&options.BotsDir, "bots-dir", "", "directory of Bot files, one Bot each, hosted a part each and read again every 5 seconds; it excludes --bot-file")
	flags.StringVar(&options.Namespace, "namespace", "", "the one namespace a host of --bots-dir runs Bots of; a Bot of another is not started")
	flags.StringVar(&options.HostingURL, "hosting-url", "", "https base URL of the place's server of interface 9, which assigns the host its Bots; it excludes --bots-dir and --namespace. With --bot-file it assigns none, and takes the one Bot's availability alone")
	flags.StringVar(&options.HostingTrustFile, "hosting-trust-file", "", "file holding the certificates the --hosting-url server is trusted by, read again as it changes")
	flags.StringVar(&options.HostingCredentialFile, "hosting-credential-file", "", "file holding the place's credential naming the host, read again for each request")
	flags.StringVar(&options.BindingCredentialDir, "binding-credential-dir", "", "directory holding the place's credential for each controller binding's interface 6 server, one file named by the binding, read again for each request; given with --hosting-url")
	flags.StringVar(&options.ConnectorURL, "connector-url", "", "base URL of the place's connector, which answers the bot's controller token and serves its workspace; unset runs the bot with neither")
	flags.StringVar(&options.ConnectorTrustFile, "connector-trust-file", "", "file holding the certificates the connector is trusted by, read again as it changes")
	flags.StringVar(&options.CredentialFile, "credential-file", "", "file holding the place's credential naming the bot for its controller token, read again for each request; unset runs the bot with no controller token")
	flags.StringVar(&options.WorkspaceCredentialFile, "workspace-credential-file", "", "file holding the place's credential naming the bot for its workspace, read again for each request; unset, or for a Bot with no workspace, runs the bot with no workspace")
	flags.StringVar(&options.ToolSubjectDir, "tool-subject-dir", "", "directory holding the bot's own token for each federated tool of its workspace, one file named by the tool, read again for each session tokens call; unset, or for a tool with no file, the call carries no subject and the tool waits")
	flags.StringVar(&options.InboxDir, "inbox-dir", "", "directory of message files the bot's workspace is given tasks from, one per file, its name the task's identifier and its content the input, deleted once the task is done; a host of --bots-dir gives each bot <dir>/<name>; unset gives no task, and it excludes --controller-binding-file")
	flags.StringVar(&options.MessagesDir, "messages-dir", "", "directory of the message records a daemon keeps, in which each task's outcome and result are recorded before its message leaves the inbox; a host of --bots-dir records each bot's in <dir>/<name>; unset records none")
	flags.BoolVar(&options.LoginFolders, "login-folders", false, "the daemon that keeps --messages-dir runs its bots on login folders: keep there that a task called a tool, which is then not run again after the engine's login ended")
	flags.StringVar(&options.ControllerBindingFile, "controller-binding-file", "", "file holding the controller binding of a Bot of a binding (runtime.md §The controller binding): its name, its message source's URL and origin, and the file of its trust; the Bot's chat is read from that source under its source; given with --credential-file, and excluding --inbox-dir")
	flags.StringVar(&options.StatusFile, "status-file", defaultStatusFile, "file the status is written to")
	flags.StringVar(&terminationLog, "termination-log", "/dev/termination-log", "file a failed start writes its reason to")

	return command
}

func newProbeCommand() *cobra.Command {
	var statusFile, name string
	var available, hosting bool
	command := &cobra.Command{
		Use:   "probe",
		Short: "Exit 0 while the host runs, with --hosting while it runs every bot, or with --available while a bot can take a message, by the status files run writes",
		RunE: func(command *cobra.Command, _ []string) error {
			var err error
			switch {
			case available && hosting:
				err = errors.New("--available and --hosting are two probes; give one")
			case available:
				err = bot.ProbeBotAvailable(statusFile, name, time.Now())
			case name != "":
				err = errors.New("--bot names the bot --available answers for")
			case hosting:
				err = bot.ProbeHosting(statusFile, time.Now())
			default:
				err = bot.Probe(statusFile, time.Now())
			}
			if err != nil {
				fmt.Fprintln(command.OutOrStdout(), err)

				return err
			}

			return nil
		},
	}
	command.Flags().StringVar(&statusFile, "status-file", defaultStatusFile, "file run writes the status to")
	command.Flags().BoolVar(&available, "available", false, "exit 0 only while the bot is available and its heartbeat is fresh, and print the reason otherwise")
	command.Flags().BoolVar(&hosting, "hosting", false, "exit 0 only while the host also runs a part for every Bot it was given")
	command.Flags().StringVar(&name, "bot", "", "the bot --available answers for; a host of several needs it")

	return command
}

func newStatusCommand() *cobra.Command {
	var statusFile, name string
	command := &cobra.Command{
		Use:   "status",
		Short: "Print the status file run writes, or with --bot that bot's of a host of several, as it holds it",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			path := statusFile
			if name != "" {
				var err error
				if path, err = bot.BotStatusFile(statusFile, name); err != nil {
					return err
				}
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read the status: %w", err)
			}
			_, err = command.OutOrStdout().Write(data)

			return err
		},
	}
	command.Flags().StringVar(&statusFile, "status-file", defaultStatusFile, "file run writes the status to")
	command.Flags().StringVar(&name, "bot", "", "the hosted bot whose status to print, beside --status-file")

	return command
}

func newSendCommand() *cobra.Command {
	var inboxDir, name string
	command := &cobra.Command{
		Use:   "send ID",
		Short: "Give the bot's inbox one message, read from stdin, under the task identifier ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			dir := inboxDir
			if name != "" {
				var err error
				if dir, err = bot.BotInboxDir(inboxDir, name); err != nil {
					return err
				}
			}
			return bot.PutMessage(dir, args[0], command.InOrStdin())
		},
	}
	command.Flags().StringVar(&inboxDir, "inbox-dir", defaultInboxDir, "the inbox directory run reads its messages from")
	command.Flags().StringVar(&name, "bot", "", "the hosted bot whose inbox, <--inbox-dir>/<name>, takes the message")

	return command
}

// flushTimeout bounds how long a stopping process waits for its last spans to be sent.
const flushTimeout = 5 * time.Second

// flushTraces sends the spans still held and stops tracing, on a context of its own: the process's has
// ended by then.
func flushTraces(ctx context.Context, stop func(context.Context) error) {
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	if err := stop(flush); err != nil {
		slog.Warn("traces not flushed", "error", err)
	}
}
