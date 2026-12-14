// Command default is the default cluster's connector: one connector run
// by garam that holds an identity for every organization's default
// instance, reads each one's declarations and reports on each
// (ADR-0246 decision 3). It applies each organization's declarations in
// a namespace of its own under a quota at the organization's plan.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	defaultfile "github.com/garamsh/garam/connector/internal/defaultcluster/file"
	"github.com/garamsh/garam/connector/internal/defaultcluster/kubeapi"
	"github.com/garamsh/garam/connector/internal/identity/clusterconnection"
	identityfile "github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/lib/errorx"
)

// version is the connector's version, sent at registration and set at
// link time.
var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	kube, err := kubeapi.InCluster(os.Getenv)
	if err == nil {
		err = run(ctx, log, kube)
	}
	stop()
	if err != nil {
		log.Error("default cluster connector stopped", "error", err)
		os.Exit(1)
	}
}

// run composes the connector over kube and runs it until ctx ends.
func run(ctx context.Context, log *slog.Logger,
	kube defaultcluster.Cluster) (err error) {
	cfg, err := connector.LoadDefault(os.Getenv)
	if err != nil {
		return err
	}
	var root []byte
	if cfg.CAFile != "" {
		if root, err = os.ReadFile(cfg.CAFile); err != nil {
			return errorx.Wrap(err, "read the root file",
				errorx.KindInvalidArgument)
		}
	}
	limits, err := connector.LoadLimits(cfg.LimitsFile, os.ReadFile)
	if err != nil {
		return err
	}
	garam, err := clusterconnection.New(clusterconnection.Config{
		BaseURL: cfg.ServerURL, RootPEM: root, Version: version})
	if err != nil {
		return err
	}
	operator, err := defaultcluster.NewOperatorIdentity(ctx,
		defaultcluster.OperatorKey{GRN: cfg.Operator,
			TokenURL: cfg.OperatorTokenURL, File: cfg.OperatorKeyFile},
		garam, log)
	if err != nil {
		return err
	}
	files, err := identityfile.Open(cfg.StateDir, log)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, files.Close()) }()
	service, err := defaultcluster.NewService(ctx, defaultcluster.Config{
		Store: defaultfile.New(files), Operator: garam, Token: operator,
		Garam: garam, Version: version, Log: log,
		Applier: defaultcluster.NewContained(kube, limits, cfg.ManagerRelease)})
	if err != nil {
		return err
	}
	log.Info("default cluster connector started", "version", version,
		"server", cfg.ServerURL, "operator", cfg.Operator)
	if err := service.Run(ctx); !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
