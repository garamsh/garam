package remote

import "github.com/garamsh/garam/lib/errorx"

// refuse makes the error of one reason the specification names. Its
// code is that reason after "remote.".
func refuse(kind errorx.Kind, reason, message string) error {
	return errorx.NewWithCode(kind, "remote."+reason, message, nil)
}

// What a document is refused with.
var (
	ErrForm      = refuse(errorx.KindInvalidArgument, "form", "the document is not in its one form")
	ErrSize      = refuse(errorx.KindInvalidArgument, "size", "the size is not one that is allowed")
	ErrVersion   = refuse(errorx.KindUnimplemented, "version", "this version is not known: update the app")
	ErrSignature = refuse(errorx.KindPermissionDenied, "signature", "the signature does not hold")
	ErrAccount   = refuse(errorx.KindPermissionDenied, "account", "this is another account's")
	ErrDevice    = refuse(errorx.KindInvalidArgument, "device", "the device breaks a rule of its kind")
)

// What an entry of the list, or the list as a whole, is refused with.
var (
	ErrFirst         = refuse(errorx.KindInvalidArgument, "first", "a list begins with the device that signs it")
	ErrPrevious      = refuse(errorx.KindAborted, "previous", "the entry does not go on from the last one")
	ErrSigner        = refuse(errorx.KindPermissionDenied, "signer", "the signer is not in the list")
	ErrSignerKind    = refuse(errorx.KindPermissionDenied, "signer_kind", "a browser signs no entry")
	ErrDeviceKnown   = refuse(errorx.KindAlreadyExists, "device_known", "the device was in the list before")
	ErrDeviceUnknown = refuse(errorx.KindNotFound, "device_unknown", "the device is not in the list")
	ErrTooMany       = refuse(errorx.KindResourceExhausted, "too_many", "the list is full")
	ErrFork          = refuse(errorx.KindDataLoss, "fork", "two lists part from each other")
	ErrOlder         = refuse(errorx.KindDataLoss, "older", "the list ends before the last entry that was taken")
)

// What a key document is refused with.
var (
	ErrSequenceLow  = refuse(errorx.KindAborted, "sequence_low", "a newer key document was taken already")
	ErrSequenceSame = refuse(errorx.KindDataLoss, "sequence_same", "two key documents have the same sequence")
)

// What a step of an approval is refused with.
var (
	ErrOffer        = refuse(errorx.KindPermissionDenied, "offer", "the offer is not of this approval")
	ErrKind         = refuse(errorx.KindFailedPrecondition, "kind", "the new device is of another kind than was chosen")
	ErrQRCode       = refuse(errorx.KindInvalidArgument, "code", "the code is not one of this approval")
	ErrProof        = refuse(errorx.KindPermissionDenied, "proof", "the other device did not scan this code")
	ErrCommitment   = refuse(errorx.KindPermissionDenied, "commit", "the offer is not the one that was committed to")
	ErrNumber       = refuse(errorx.KindPermissionDenied, "number", "the number is wrong")
	ErrTries        = refuse(errorx.KindResourceExhausted, "tries", "too many wrong numbers: approve by numbers again in an hour")
	ErrApprovalList = refuse(errorx.KindPermissionDenied, "approval_list", "the list is not the one of this approval")
)

// ErrEnded refuses what comes after its time, or a second time where
// it is worth something once.
var ErrEnded = refuse(errorx.KindDeadlineExceeded, "ended", "the time for this is over")

// ErrClaim refuses a session claim for another session or device.
var ErrClaim = refuse(errorx.KindPermissionDenied, "claim", "the claim is not for this session")
