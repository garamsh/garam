// Package livechannel is the connector's end of interface 4's live channel, v1alpha2 (operator ADR
// 0117, root ADR-0338): it opens the channel to garam, outbound, and keeps it open, and serves on it
// the calls of a fixed table on the workspaces of the Bots it applied, each passed to mvmd's node API
// with the connector's own ServiceAccount token. It reads no body and logs none, and makes no
// Kubernetes call but a read of the one Sandbox a call names.
package livechannel
