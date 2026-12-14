// Package mvmd sets this PC up to run mvmd for garam and keeps the
// owner's HTTP secrets in mvmd's egress gateway (#2467, ADR-0263). The
// first time the app starts with mvmd installed it runs mvmd's one
// setup command as root, through pkexec, which asks the owner for admin
// rights once; a PC whose owner refuses, or that has no KVM, runs
// without mvmd as before. A PC set up keeps the caller certificate the
// setup issued, renews it in its last 30 days, and puts each HTTP
// secret, with its sites, in the caller's secrets of mvmd's Machine API,
// sealed to the gateway key the setup gave garam where the Machine API
// takes sealed values only (mvmd ADR 0081, 0083, 0089, 0104 and 0113).
package mvmd

import (
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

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

var (
	// ErrNotReady is a step that needs a Machine API on a PC that has
	// none for garam.
	ErrNotReady = errorx.NewWithCode(errorx.KindFailedPrecondition, "mvmd.not_ready",
		"this PC does not run mvmd for garam", nil)
	// ErrRelease is a Machine API older than the release a step needs:
	// 4, which keeps a caller's secrets, or 12 for a model key, which
	// mvmd's LLM gateway takes. What wraps it names the release.
	ErrRelease = errorx.NewWithCode(errorx.KindFailedPrecondition, "mvmd.release",
		"this PC's mvmd is older than the Machine API release this needs; update mvmd", nil)
	// ErrSite is a secret's site the egress gateway does not take: an
	// address rather than a host name.
	ErrSite = errorx.NewWithCode(errorx.KindInvalidArgument, "mvmd.site",
		"mvmd's egress gateway takes a host name with an optional port, and no address", nil)
	// ErrRefused is a change the Machine API refused.
	ErrRefused = errorx.NewWithCode(errorx.KindInvalidArgument, "mvmd.refused", "mvmd refused the change", nil)
	// ErrUnreachable is a Machine API that did not answer, or whose
	// answer could not be read.
	ErrUnreachable = errorx.NewWithCode(errorx.KindUnavailable, "mvmd.unreachable", "mvmd's Machine API did not answer", nil)
	// ErrGatewayKey is a Machine API of the release that takes sealed
	// values only, where the hub has no gateway key to seal to that the
	// Machine API lists as the setup gave it.
	ErrGatewayKey = errorx.NewWithCode(errorx.KindFailedPrecondition, "mvmd.gateway_key",
		"this PC's mvmd lists no gateway key garam's setup gave it to seal secrets to; turn mvmd on again", nil)
	// ErrCredential is a caller certificate, key or authority file that
	// could not be read or does not parse.
	ErrCredential = errorx.NewWithCode(errorx.KindFailedPrecondition, "mvmd.credential",
		"garam's mvmd caller files could not be read; turn mvmd on again", nil)
)
