// Command body-adapter serves the agent interface, v1alpha1, for a bot that runs on Adam's body: the
// first process of the adapter container of a body's Pod (ADR 0153).
//
// It exits with an error once the body's core has not answered for too long, so the Pod fails and is
// made again.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/internal/bodyadapter/nodeapi"
)

// readAfterHung is how long the caller has to read that a task failed before the program ends.
const readAfterHung = 10 * time.Second

// maxMessage is the most bytes one message of the Body contract has.
const maxMessage = 16 << 20

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], log)
	stop()
	if err != nil {
		log.Error("body-adapter stops", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, log *slog.Logger) error {
	flags := flag.NewFlagSet("body-adapter", flag.ContinueOnError)
	folder := flags.String("body", "", "the body's folder, which holds the core's socket")
	spec := flags.String("spec", "", "the file of the body's spec without the bot's instructions and model")
	computer := nodeapi.Computer{}
	flags.StringVar(&computer.URL, "node-url", "", "the node API's https URL")
	flags.StringVar(&computer.Namespace, "namespace", "", "the namespace of the computer's Sandbox")
	flags.StringVar(&computer.Sandbox, "sandbox", "", "the computer's Sandbox")
	flags.StringVar(&computer.TokenFile, "computer-token-file", "", "the file of what is sent as the node API's token")
	flags.StringVar(&computer.Gateway, "gateway", "", "the socket of this container's gateway, empty for none")
	flags.StringVar(&computer.CAFile, "node-ca-file", "", "the node API's authority where there is no gateway")
	if err := flags.Parse(args); err != nil {
		return err
	}
	for name, value := range map[string]string{
		"body": *folder, "spec": *spec, "node-url": computer.URL, "namespace": computer.Namespace,
		"sandbox": computer.Sandbox, "computer-token-file": computer.TokenFile,
	} {
		if value == "" {
			return errors.New("--" + name + " is needed")
		}
	}
	socket := agentserver.TakeSocket()
	quick := backoff.DefaultConfig
	quick.BaseDelay, quick.MaxDelay = 100*time.Millisecond, time.Second
	conn, err := grpc.NewClient("unix://"+filepath.Join(*folder, "body.sock"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: quick}),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxMessage)))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	hung := make(chan struct{})
	adapter := bodyadapter.New(bodyadapter.Config{
		Body: bodyv1.NewBodyServiceClient(conn), Computer: computer,
		SpecFile: *spec, StateFile: filepath.Join(*folder, "adapter.json"),
		Version: version(), Hung: func() { close(hung) }, Log: log,
	})
	go adapter.Watch(ctx)
	srv := &http.Server{
		Handler:           agentserver.New(adapter, agentserver.Config{Log: log}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := agentserver.Listen(ctx, socket)
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(listener) }()
	select {
	case err := <-errc:
		return err
	case <-hung:
		time.Sleep(readAfterHung)
		_ = srv.Close()

		return errors.New("the body's core does not answer")
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}

	return nil
}

// version is the revision the program was built from.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}

	return info.Main.Version
}
