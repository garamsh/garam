// Package usage takes the egress gateway's usage and limit events in the cluster and holds them for the
// connector's reports (operator ADR 0119, cluster-connection REP-14). The gateway, sluice, posts them as
// CloudEvents (sluice ADR 0006) with a projected ServiceAccount token of an audience of their own; the
// package admits the ServiceAccounts the chart names, names each event's workspace, a Pod's UID, as the
// garam-owned Bot it runs (operator ADR 0132), and holds the event until a report garam accepted carried it.
package usage
