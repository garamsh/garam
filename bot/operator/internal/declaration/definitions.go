package declaration

import (
	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// lowestRelease is REP-12's release of the releases the declared kinds' definitions carry, and false where
// a kind is missing from releases, which reads as the empty string, or carries no release.
func lowestRelease(releases map[string]string) (string, bool) {
	carried := make([]string, 0, len(Kinds))
	for _, kind := range Kinds {
		carried = append(carried, releases[kind])
	}
	return connection.DefinitionsRelease(carried)
}
