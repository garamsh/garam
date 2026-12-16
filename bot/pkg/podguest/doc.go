// Package podguest reaches into a workspace that runs as a Pod: a command run through the Pod's exec,
// a connection through its port-forward, and a file read or written by the workspace file helper
// (cmd/workspacefile), which an init container installs at HelperDir. The Pod provider and the
// agent-sandbox provider share it, since a Sandbox's workspace is a Pod too.
package podguest
