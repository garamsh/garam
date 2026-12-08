package bottoken

import (
	"context"

	"github.com/go-jose/go-jose/v4"
)

// Place is what the daemon says of its place (interface 12 CRED-1 to
// CRED-4).
type Place interface {
	// Keys answers the issuer of the place's credentials and the keys
	// they are signed with.
	Keys(ctx context.Context) (issuer string, keys jose.JSONWebKeySet,
		err error)
	// Holder answers who the instance a credential names is, and false
	// where the place does not run it.
	Holder(ctx context.Context, instance string) (Holder, bool, error)
	// Runs reports whether the place gives instance a Bot of that name
	// in namespace that garam owns, that is not stopped and that is
	// still of that stamp.
	Runs(ctx context.Context,
		instance, namespace, name, stamp string) (bool, error)
}

// Holder is whom a place credential was issued to (CRED-1).
type Holder struct {
	Namespace string
	// Bot is the one bot a bot's own credential names, empty for a
	// host's, whose requests name each bot in Garam-Bot (BOT-3).
	Bot string
}
