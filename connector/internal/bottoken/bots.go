package bottoken

// Bots is what the connector itself applied at the place (BOT-1).
type Bots interface {
	// Applied answers the declaration id of the garam-owned Bot the
	// connector applied under its current registration, and the
	// stamp the place answered to that write.
	Applied(namespace, name string) (declarationID, stamp string,
		ok bool)
}
