//go:build !linux

package hostworkspace

import (
	"context"
	"errors"
)

func (p *Provider) openCode(context.Context, layout, openCodeStore, string) (openCode, error) {
	return openCode{}, errors.New("this system runs no sandbox")
}
