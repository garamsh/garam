// Package mvmd sets this PC up to run mvmd for garam (#2467, ADR-0263).
// The first time the app starts with mvmd installed it runs mvmd's one
// setup command as root, through pkexec, which asks the owner for admin
// rights once; a PC whose owner refuses, or that has no KVM, runs
// without mvmd as before. The owner's HTTP secrets and model keys no
// longer go through mvmd's Machine API: the app runs the egress gateway
// on its own (package egress, bot ADR 0096), so it calls no Machine API
// and holds no caller certificate to renew (decision 7).
package mvmd

import "time"

// Mvmctl is the program that sets a host up, where mvmd's packages put
// it.
const Mvmctl = "/usr/bin/mvmctl"

// State is what this PC's mvmd came to for garam.
type State string

// The states of a Host.
const (
	// StateUnasked is a PC where garam has not yet run mvmd's setup.
	StateUnasked State = "unasked"
	// StateReady is a PC whose Machine API answers garam's caller.
	StateReady State = "ready"
	// StateNoKVM is a PC without /dev/kvm; setup changed nothing.
	StateNoKVM State = "noKvm"
	// StateHostUnfit is a PC with KVM that lacks another condition mvmd
	// runs under; setup changed nothing.
	StateHostUnfit State = "hostUnfit"
	// StateFailed is a setup a step of which failed, or whose answer
	// garam could not read.
	StateFailed State = "failed"
	// StateRefused is a setup the owner dismissed at the admin prompt,
	// or that pkexec could not authorise.
	StateRefused State = "refused"
	// StateNoPkexec is a PC without pkexec, so nothing was asked.
	StateNoPkexec State = "noPkexec"
	// StateNotInstalled is a PC without mvmd's packages. It is not kept:
	// the app asks again once they are installed.
	StateNotInstalled State = "notInstalled"
)

// Missing is one condition a PC does not meet, as mvmd's host check
// names it.
type Missing struct {
	Condition string `json:"condition"`
	Missing   string `json:"missing"`
}

// Host is what this PC's mvmd came to for garam, and, where it is
// ready, how garam reaches its Machine API. It holds paths and never a
// key.
type Host struct {
	State State `json:"state"`
	// MachineAPI is the Machine API's https URL.
	MachineAPI string `json:"machineApi"`
	// Certificate, Key and CA are the files of garam's caller
	// certificate, its key and the one authority the Machine API's
	// certificate chains to, all the owner's.
	Certificate string `json:"certificate"`
	Key         string `json:"key"`
	CA          string `json:"ca"`
	// Proxy is mvm-proxy's host:port on the PC's loopback, and ProxyCA
	// the file of the one authority its certificate chains to (mvmd ADR
	// 0108). Both are empty for a PC set up before setup answered them.
	Proxy   string `json:"proxy"`
	ProxyCA string `json:"proxyCa"`
	// GatewayKey is the file of the public half of the gateway key the
	// setup made, which the hub seals each HTTP secret to (mvmd ADR
	// 0113); empty where the setup gave none.
	GatewayKey string `json:"gatewayKey"`
	// NotAfter is when the caller certificate ends.
	NotAfter time.Time `json:"notAfter"`
	// Missing are the conditions a PC of StateNoKVM or StateHostUnfit
	// does not meet.
	Missing []Missing `json:"missing"`
	// Error is what a setup of StateFailed says failed.
	Error string `json:"error"`
	// At is when the setup ran, zero where it never did.
	At time.Time `json:"at"`
}

// Ready reports whether h reaches a Machine API.
func (h Host) Ready() bool { return h.State == StateReady }
