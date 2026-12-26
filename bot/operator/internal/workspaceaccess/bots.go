package workspaceaccess

import "context"

// Bots reads what the watched namespaces declare: whether each is claimed for this release, and its
// Bots. Every Bot of a claimed namespace is served, but one marked Declared.NotFromGaram (ADR 0099
// decision 1, garam ADR 0442 decision 14).
type Bots interface {
	// Served answers whether namespace is claimed for this release.
	Served(ctx context.Context, namespace string) (bool, error)
	// Bot answers the Bot as declared, and false where its namespace declares none of that name.
	Bot(ctx context.Context, bot Bot) (Declared, bool, error)
}

// LiveBots reads a Bot from the API server as it is now, never from a cache, so the deletion sweep
// presumes no live Bot absent (ADR 0099 decision 6).
type LiveBots interface {
	// UID answers the Bot's UID, and false where the API server holds no Bot of that name.
	UID(ctx context.Context, bot Bot) (string, bool, error)
}
