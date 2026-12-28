package page

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// lockRetry is how long a held lock is left before it is asked again.
const lockRetry = 10 * time.Millisecond

// Lock holds name against every other holder over this folder, in this
// program or another, until release is called. A holder that ends lets
// it go. A held lock is asked for again until ctx is done, since the
// system waits for one without it.
func (v *Vault) Lock(ctx context.Context, name string) (release func() error, err error) {
	if err := v.Locked(); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(v.files.root, "."+name+".lock"), os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, errorx.Wrap(err, "open a Cowork lock")
	}
	for {
		held, err := tryLock(file)
		if err != nil {
			return nil, errors.Join(errorx.Wrap(err, "take a Cowork lock"), file.Close())
		}
		if !held {
			return file.Close, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(errorx.Wrap(ctx.Err(), "take a Cowork lock"), file.Close())
		case <-time.After(lockRetry):
		}
	}
}
