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

// What an envelope is refused with, in the order of the checks.
var (
	ErrRecipient   = refuse(errorx.KindPermissionDenied, "recipient", "the envelope is not for this device")
	ErrSender      = refuse(errorx.KindPermissionDenied, "sender", "the sender is not a device of this list")
	ErrRole        = refuse(errorx.KindPermissionDenied, "role", "neither of the two devices is a host")
	ErrListUnknown = refuse(errorx.KindFailedPrecondition, "list_unknown", "the sender knows an entry this device does not have")
	ErrSuite       = refuse(errorx.KindUnimplemented, "suite", "the suite is not one of this device's")
	ErrCiphertext  = refuse(errorx.KindDataLoss, "ciphertext", "the ciphertext is not the one that was signed for")
	ErrClass       = refuse(errorx.KindInvalidArgument, "class", "the class does not allow this number or end")
	ErrClock       = refuse(errorx.KindFailedPrecondition, "clock", "a clock is wrong")
	ErrNotEnded    = refuse(errorx.KindFailedPrecondition, "not_ended", "the envelope may still come")
	ErrSeen        = refuse(errorx.KindAlreadyExists, "seen", "a later number was taken")
	ErrKey         = refuse(errorx.KindNotFound, "key", "this device does not have the key any longer")
	ErrOpen        = refuse(errorx.KindPermissionDenied, "open", "the envelope does not open")
	ErrUnknownWord = refuse(errorx.KindUnimplemented, "unknown_word", "the word is not known")
	ErrWord        = refuse(errorx.KindPermissionDenied, "word", "the sender may not say this word so")
)

// What a word is refused with once it was opened.
var (
	ErrNumberUsed = refuse(errorx.KindDataLoss, "number_used", "the number was used for another word: approve the device anew")
	ErrIDUsed     = refuse(errorx.KindAlreadyExists, "id_used", "the word's ID was used under another number")
	// ErrAgain says that the word was taken before: it gets the receipt
	// it got then, and nothing is done.
	ErrAgain    = refuse(errorx.KindAlreadyExists, "again", "the word was taken before")
	ErrApproval = refuse(errorx.KindPermissionDenied, "approval", "the approval does not hold")
)
