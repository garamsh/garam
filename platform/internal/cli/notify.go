package cli

import (
	"log/slog"
	"os"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/platform/internal/notify"
	"github.com/garamsh/garam/platform/internal/user"
)

const (
	envSMTPAddr         envName = "GARAM_SMTP_ADDR"
	envSMTPFrom         envName = "GARAM_SMTP_FROM"
	envSMTPUsername     envName = "GARAM_SMTP_USERNAME"
	envSMTPPasswordFile envName = "GARAM_SMTP_PASSWORD_FILE"
	envSMTPTLS          envName = "GARAM_SMTP_TLS"
)

// notifier reads where the platform sends the mail a member asked for
// (ADR-0286): an SMTP server, the address it sends from and the
// credentials, all from the environment, the password from a file. With
// none of it set no mail is sent and the member's choices are kept; some
// of it without the rest is refused, so no deployment half-sends.
func notifier(users user.Store, log *slog.Logger) (*notify.Service, error) {
	addr, from := envOr(envSMTPAddr, ""), envOr(envSMTPFrom, "")
	username, passwordFile := envOr(envSMTPUsername, ""), envOr(envSMTPPasswordFile, "")
	if addr == "" && from == "" && username == "" && passwordFile == "" {
		return nil, nil
	}
	if addr == "" || from == "" {
		return nil, errorx.New(errorx.KindInvalidArgument,
			string(envSMTPAddr)+" and "+string(envSMTPFrom)+" are set together")
	}
	var password string
	if passwordFile != "" {
		raw, err := os.ReadFile(passwordFile)
		if err != nil {
			return nil, errorx.Wrap(err, string(envSMTPPasswordFile), errorx.KindInvalidArgument)
		}
		password = strings.TrimRight(string(raw), "\r\n")
	}
	mode, err := notify.ParseTLSMode(envOr(envSMTPTLS, ""))
	if err != nil {
		return nil, errorx.Wrap(err, string(envSMTPTLS), errorx.KindInvalidArgument)
	}
	sender, err := notify.NewSMTP(notify.SMTPConfig{
		Addr: addr, From: from, Username: username, Password: password, TLS: mode,
	})
	if err != nil {
		return nil, err
	}
	return notify.New(users, sender, log), nil
}
