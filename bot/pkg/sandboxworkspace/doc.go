// Package sandboxworkspace implements interface 3, the workspace provider, over
// kubernetes-sigs/agent-sandbox: a workspace is a Sandbox (agents.x-k8s.io/v1beta1) whose Pod runs
// under the place's RuntimeClass, mvmd's on an organization's cluster, with a data volume at
// /workspace from the Sandbox's volume claim template (bot ADR 0095, mvmd ADR 0118). It runs inside
// that cluster, as the operator's or the connector's ServiceAccount, and holds rights in one
// namespace only.
package sandboxworkspace
