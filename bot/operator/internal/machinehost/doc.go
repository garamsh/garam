// Package machinehost runs each Bot of the default cluster as one mvmd Machine, made, started and
// deleted through the workspace provider with the cluster's own credential (garam ADR-0246
// decision 4). It holds the cluster's cap of concurrent machines and its memory, and the queue a
// Bot waits in past them (garam ADR-0247 decision 1), and it says when the provider cannot host a
// Bot at all, so that the Bot is refused and no Pod runs it.
package machinehost
