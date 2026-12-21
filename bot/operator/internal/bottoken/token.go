package bottoken

import (
	"context"
	"errors"
	"fmt"
)

// obtain is one call: the credential, the Bot it names, the proof, then the exchange (CRED-2, BOT-1,
// NONCE-1, PROOF-1, EXCH-1). htu is the URL the proof must name, the connector's own. The credential is
// spent only where a token is answered (CRED-3).
func (s *service) obtain(ctx context.Context, credential, htu string, proofHeaders, named []string) (Bot, Token, error) {
	held, err := s.credentials.take(ctx, credential)
	if err != nil {
		return Bot{}, Token{}, err
	}
	obtained := false
	defer func() { s.credentials.release(held, obtained) }()
	// The connector serves no host of Bots, so Garam-Bot, where given, names the credential's own Bot once
	// and never selects another (BOT-3).
	if len(named) > 1 || (len(named) == 1 && named[0] != held.bot.Name) {
		return held.bot, Token{}, fmt.Errorf("%w: Garam-Bot names another bot than the credential's", errUnknownBot)
	}
	subject, err := s.subject(ctx, held)
	if err != nil {
		return held.bot, Token{}, err
	}
	if len(proofHeaders) == 0 {
		return held.bot, Token{}, proofError{code: codeUseNonce}
	}
	if len(proofHeaders) != 1 {
		return held.bot, Token{}, proofError{code: codeInvalidProof}
	}
	key, err := s.proofs.verify(proofHeaders[0], htu)
	switch {
	case errors.Is(err, errNoNonce):
		return held.bot, Token{}, proofError{code: codeUseNonce}
	case err != nil:
		return held.bot, Token{}, proofError{code: codeInvalidProof}
	}
	if err := s.limits.take(held.bot); err != nil {
		return held.bot, Token{}, err
	}
	token, err := s.exchange(ctx, subject, key)
	if err != nil {
		return held.bot, Token{}, err
	}
	obtained = true
	return held.bot, token, nil
}

// subject is the GRN of the credential's Bot where the connector applied that Bot from a declaration it
// still holds, in a watched namespace, and the credential is bound to that Bot's Pod under the Bot's
// ServiceAccount (BOT-1, CRED-2). It answers errUnknownBot for a Bot the connector did not apply, and
// errCredential for a credential whose Pod is gone or is not the Bot's.
func (s *service) subject(ctx context.Context, held claim) (GRN, error) {
	bot := held.bot
	if !s.namespaces[bot.Namespace] {
		return "", fmt.Errorf("%w: %s is not watched", errUnknownBot, bot.Namespace)
	}
	applied, ok := s.cfg.Bots.Applied(bot)
	if !ok {
		return "", fmt.Errorf("%w: the connector applied no Bot %s", errUnknownBot, bot)
	}
	pod, found, err := s.cfg.Pods.Pod(ctx, bot.Namespace, held.bound.Name)
	switch {
	case err != nil:
		return "", fmt.Errorf("%w: %w", errUnavailable, err)
	case !found || pod.UID != held.bound.UID:
		return "", fmt.Errorf("%w: its pod %s/%s is gone", errCredential, bot.Namespace, held.bound.Name)
	case pod.ServiceAccount != bot.Name || pod.BotUID != applied.UID:
		return "", fmt.Errorf("%w: its pod %s/%s is not the Bot's workload", errCredential, bot.Namespace,
			held.bound.Name)
	}
	if applied.GRN != "" {
		return GRN(applied.GRN), nil
	}
	return BotGRN(s.cfg.Record, applied.DeclarationID)
}

// isProof is a refusal of the proof, which is relayed with the nonce and htu (NONCE-1, BOT-2).
func isProof(err error) (proofError, bool) {
	var refusal proofError
	ok := errors.As(err, &refusal)
	return refusal, ok
}
