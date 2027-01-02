package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	domain "github.com/garamsh/garam/garam-desktop/internal/participant"
)

// chatSide answers the other side of the chat of the owner m is in,
// empty for a message in none: mail, what bots chat to each other, and
// the line of the work a bot was given.
func chatSide(m message.Message) string {
	if m.Kind != message.KindChat && !m.Result {
		return ""
	}
	switch {
	case m.Sender == domain.OwnerID && m.Recipient != domain.OwnerID:
		return m.Recipient
	case m.Recipient == domain.OwnerID && m.Sender != domain.OwnerID:
		return m.Sender
	}
	return ""
}

// chatFor answers the chat m goes into: the one it names, or else the
// one of the turn it was sent in or the message it answers, or else the
// first chat of the other side, which it makes. A chat of another bot
// is none of m's: one named so is message.ErrUnknownChat.
func chatFor(ctx context.Context, tx *sql.Tx, m message.Message) (string, error) {
	side := chatSide(m)
	if side == "" {
		return "", nil
	}
	if m.Chat != "" && m.Chat != side {
		var of string
		err := tx.QueryRowContext(ctx, "SELECT bot FROM chats WHERE id = ?", m.Chat).Scan(&of)
		if errors.Is(err, sql.ErrNoRows) || err == nil && of != side {
			return "", message.ErrUnknownChat
		}
		return m.Chat, err
	}
	if m.Chat == "" {
		for _, from := range []string{m.Turn, m.RepliedTo} {
			var chat string
			err := tx.QueryRowContext(ctx,
				"SELECT c.id FROM messages m JOIN chats c ON c.id = m.chat WHERE m.id = ? AND c.bot = ?", from, side).Scan(&chat)
			if !errors.Is(err, sql.ErrNoRows) {
				return chat, err
			}
		}
	}
	_, err := tx.ExecContext(ctx,
		"INSERT INTO chats (id, bot, first, created_at) SELECT ?1, ?1, 1, ?2 "+
			"WHERE NOT EXISTS (SELECT 1 FROM chats WHERE id = ?1)", side, m.SentAt.UnixMilli())
	return side, err
}

// insertMessage keeps m in its chat. suffix is answered, or empty.
func insertMessage(ctx context.Context, tx *sql.Tx, m message.Message, suffix string) error {
	chat, err := chatFor(ctx, tx, m)
	if err != nil {
		return fmt.Errorf("find the chat of the message: %w", err)
	}
	_, err = tx.ExecContext(ctx, insert+suffix, append(values(m), chat, m.Writers, m.OfGiven)...)
	return err
}
