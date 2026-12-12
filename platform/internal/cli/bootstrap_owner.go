package cli

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/api"
	"github.com/garamsh/garam/platform/internal/authn"
	authnpg "github.com/garamsh/garam/platform/internal/authn/postgres"
	"github.com/garamsh/garam/platform/internal/org"
	orgpg "github.com/garamsh/garam/platform/internal/org/postgres"
	"github.com/garamsh/garam/platform/internal/user"
	userpg "github.com/garamsh/garam/platform/internal/user/postgres"
)

// bootstrapLockKey is the Postgres advisory lock that serializes
// `garam bootstrap-owner` runs, so two of them cannot both find the
// database empty. It is held on one connection for the whole run.
const bootstrapLockKey int64 = 0x6761_7261_6d01

// ErrDatabaseNotEmpty refuses a bootstrap against a database that
// already holds a user. The command is the way in for a database that
// has none, and a second account is invited, never bootstrapped.
var ErrDatabaseNotEmpty = errorx.New(errorx.KindFailedPrecondition,
	"the database already holds a user; bootstrap-owner only creates the first account")

// newBootstrapOwnerCommand constructs `garam bootstrap-owner`: the one
// path to the first account of an empty database (ADR-0239). It runs
// where `migrate` runs, with the database's own credentials, so what
// authorizes it is access to the database and no token.
func newBootstrapOwnerCommand() *cobra.Command {
	var username, orgName string
	cmd := &cobra.Command{
		Use:   "bootstrap-owner",
		Short: "Create the first account, with a password, as the owner of a new organization",
		Long: "Create the first account of an empty database: a local account " +
			"with a password, who owns a new organization. It refuses a " +
			"database that already holds a user.\n\n" +
			"The password is read from the first line of standard input and " +
			"is never an argument, so it reaches neither a process list nor a shell history.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			password, err := readPasswordLine(cmd.InOrStdin())
			if err != nil {
				return err
			}
			pool, err := openPool(cmd.Context())
			if err != nil {
				return err
			}
			defer pool.Close()
			orgGRN, err := bootstrapOwner(cmd.Context(), pool, username, orgName, authn.Password(password))
			if err != nil {
				return err
			}
			cmd.Printf("first owner %q created; organization %s\n", username, orgGRN)
			return nil
		},
	}
	cmd.Flags().StringVar(&username, "username", "", "username of the first account (lowercase letters, digits and '-')")
	cmd.Flags().StringVar(&orgName, "org-name", "", "name of the organization the account owns")
	_ = cmd.MarkFlagRequired("username")
	_ = cmd.MarkFlagRequired("org-name")
	return cmd
}

// readPasswordLine reads the password from the first line of r.
func readPasswordLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", errorx.New(errorx.KindInvalidArgument, "the password is read from standard input, one line")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// bootstrapOwner creates the first user, its credential, an
// organization and the user's owner membership, and returns the
// organization. Every refusal comes before the first write, so a
// refused run leaves the database as it was; a failure after the user
// is written deletes it, which takes the credential and the membership
// with it.
func bootstrapOwner(ctx context.Context, pool *pgxpool.Pool, username, orgName string, password authn.Password) (grn.GRN, error) {
	if strings.TrimSpace(orgName) == "" {
		return grn.GRN{}, errorx.New(errorx.KindInvalidArgument, "org-name is required")
	}
	g, err := api.LocalUserGRN(username)
	if err != nil {
		return grn.GRN{}, err
	}
	verifier, err := authn.NewVerifier(password)
	if err != nil {
		return grn.GRN{}, err
	}

	lock, err := pool.Acquire(ctx)
	if err != nil {
		return grn.GRN{}, errorx.Wrap(err, "postgres", errorx.KindUnavailable)
	}
	defer lock.Release()
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_lock($1)`, bootstrapLockKey); err != nil {
		return grn.GRN{}, errorx.Wrap(err, "bootstrap lock", errorx.KindUnavailable)
	}
	defer func() {
		_, _ = lock.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, bootstrapLockKey)
	}()

	var held bool
	if err := lock.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&held); err != nil {
		return grn.GRN{}, errorx.Wrap(err, "users", errorx.KindUnavailable)
	}
	if held {
		return grn.GRN{}, ErrDatabaseNotEmpty
	}

	users, orgs, credentials := userpg.New(pool), orgpg.New(pool), authnpg.NewPasswordCredentialStore(pool)
	id, err := newOrgID()
	if err != nil {
		return grn.GRN{}, err
	}
	orgGRN := grn.Org(id)
	u := user.New(g, username)
	if err := users.Create(ctx, u); err != nil {
		return grn.GRN{}, err
	}
	err = credentials.Create(ctx, g, verifier)
	if err == nil {
		err = orgs.CreateOrg(ctx, org.NewOrganization(orgGRN, orgName))
	}
	if err == nil {
		err = orgs.AddMember(ctx, org.NewMembership(orgGRN, g, org.RoleOwner))
	}
	if err != nil {
		_ = orgs.DeleteOrg(context.WithoutCancel(ctx), orgGRN)
		_ = users.Delete(context.WithoutCancel(ctx), g)
		return grn.GRN{}, err
	}
	return orgGRN, nil
}

// newOrgID draws the identifier of the organization, as the API does
// for one a signed-in user creates.
func newOrgID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", errorx.Wrap(err, "organization id")
	}
	return hex.EncodeToString(b), nil
}
