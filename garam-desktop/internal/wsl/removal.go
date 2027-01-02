package wsl

import (
	"context"
	"errors"
)

// RemoveAll unregisters every distribution that garam made here, with all
// that is on its disk. One that only has such a name is left as it is and
// answered in left. One whose mark cannot be read is left too, and is an
// error: it may hold the work.
func (d Distributions) RemoveAll(ctx context.Context) (left []string, err error) {
	if _, err := d.folder(); err != nil {
		return nil, err
	}
	names, err := registered(ctx, d.WSL)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if !d.ours(name) {
			continue
		}
		switch e := d.Remove(ctx, name); {
		case errors.Is(e, ErrNotOurs):
			left = append(left, name)
		case e != nil:
			err = errors.Join(err, e)
		}
	}
	return left, err
}
