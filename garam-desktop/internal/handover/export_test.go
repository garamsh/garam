package handover

// Pid is the process that was started.
func Pid(n *Next) int { return n.cmd.Process.Pid }
