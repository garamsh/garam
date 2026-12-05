package bottoken

// Bots is what the connector itself applied at the place (BOT-1).
type Bots interface {
	// Applied answers the declaration id of the garam-owned Bot the
	// connector applied under its current registration.
	Applied(namespace, name string) (declarationID string, ok bool)
}
