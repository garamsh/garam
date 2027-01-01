package bot

// ControllerIdentity is the bot's controller token and the key it is bound to, which a call to its
// controller presents (ADR 0042). TokenSource is one.
type ControllerIdentity interface {
	// Token answers the token held, empty where none lives.
	Token() string
	// Obtained is a channel closed once a token is obtained after this call.
	Obtained() <-chan struct{}
	// Refused is told that the controller answered 401 to token.
	Refused(token string)
	// Proof signs a DPoP proof of a request of method to url, bound to token (RFC 9449 §4.2).
	Proof(method, url, token string) (string, error)
}
