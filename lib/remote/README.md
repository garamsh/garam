# lib/remote

What an owner's devices sign, seal and approve (ADR-0447, ADR-0457,
ADR-0459), as `specs/remote-devices/spec.md` fixes it. The doc comments
in the package are authoritative for each function, and that
specification for each byte.

- **To be imported by** garam-server's `platform/`, by version, and by
  `garam-desktop/`.
- **It does no input or output.** It draws random bytes and asks a
  `crypto.Signer` to sign. Storing, sending and showing are its caller's.
- **Cryptography is the standard library's.** What is composed here is
  what the specification composes.
- **Test vectors** are in `specs/remote-devices/vectors/`, for every
  language alike. `go test -run Vectors -update ./...` writes them
  anew, and the tests fail where they differ from what is committed.
- **The caller stores** `Entries` and `Leavings` of a list together, the
  last key document of each device, and `Tries` before what a person
  typed is answered.
- **Gate:** `make -C lib/remote ci`.

## Where each rule is

Sections are those of `spec.md`, tests those of this package, and each
file of vectors is read by the test beside it.

| Rule | Function | Test |
|---|---|---|
| 3.1 The one form of a document | `Encode`, `decode` | `TestEncode_Vectors`, `TestLeave_Vectors` |
| 3.2 Bytes, names | `Bytes.UnmarshalText`, `ValidName` | `TestBytes_OneWritingAlone`, `TestEncode_Vectors` |
| 3.3 Purposes, signatures | `Purpose.Input`, `signDocument`, `verify` | `TestEncode_Vectors`, `TestList_Vectors` |
| 4.2 The device object | `Device.check` | `TestList_Vectors` |
| 4.3 Key documents | `readKeyDocument`, `NextKeyDocument` | `TestNextKeyDocument_Vectors` |
| 5.2 Rules of a list | `List.check`, `List.Append` | `TestList_Vectors` |
| 5.3 A fork, an older list | `List.Take`, `List.GoesOnFrom` | `TestList_Vectors` |
| 5.6 A browser's leaving | `List.Leave`, `List.Reachable` | `TestLeave_Vectors`, `TestList_ABrowserThatLeftIsRemovedByAnEntry` |
| 6.1 The steps, their order and time | `approval.step`, `List.SignAdd` | `TestApproval_By…` |
| 6.1 The list a new device takes | `List.Joined` | `TestApproval_Vectors` |
| 6.2 Offers | `reading.read` | `TestApproval_Vectors` |
| 6.3 The code and its proof | `readQRCode`, `qrCode.prove` | `TestApproval_Vectors`, `TestApproval_ByACode…` |
| 6.4 The commitment and the numbers | `checkCommitment`, `numbers`, `typing.typed` | `TestApproval_Vectors`, `TestApproval_ByNumbers…` |
| 6.4 Five wrong numbers | `Tries` | `TestApproval_Vectors` |
| 11 A session claim | `List.ReadClaim` | `TestReadClaim_Vectors` |

What the caller holds and this package cannot: that a person confirms
each approval on both devices (5.2, 6.1), that a fork stops remote use
until the owner chooses (5.3), and when a receiving key is changed and
destroyed (4.3).
