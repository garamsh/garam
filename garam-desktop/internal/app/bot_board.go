package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// boardOf answers the board the registered bots act on: the platform as
// each bot itself where the PC has an account, else one that asks to
// sign in.
func boardOf(platform registeredbot.Platform, acting account.Acting) bottool.Board {
	if p, ok := platform.(interface {
		Board(account.Acting) bottool.Board
	}); ok {
		return p.Board(acting)
	}
	return signedOutBoard{}
}

// signedOutBoard is the bottool.Board of a PC with no account: every
// call says to sign in.
type signedOutBoard struct{}

var _ bottool.Board = signedOutBoard{}

func (signedOutBoard) Products(context.Context, string) ([]bottool.Product, error) {
	return nil, errSignedOut
}

func (signedOutBoard) Product(context.Context, string, string) (bottool.ProductBoard, error) {
	return bottool.ProductBoard{}, errSignedOut
}

func (signedOutBoard) AddItem(context.Context, string, bottool.ItemDraft) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) ChangeItem(context.Context, string, string, string, string) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) HandOn(context.Context, string, string, []string) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) Finish(context.Context, string, string) (bottool.Item, error) {
	return bottool.Item{}, errSignedOut
}

func (signedOutBoard) Place(context.Context, string, string, bottool.OrderDraft) (bottool.Order, error) {
	return bottool.Order{}, errSignedOut
}

func (signedOutBoard) Orders(context.Context, string) ([]bottool.Order, error) {
	return nil, errSignedOut
}

func (signedOutBoard) Order(context.Context, string, string) (bottool.OrderDetail, error) {
	return bottool.OrderDetail{}, errSignedOut
}
