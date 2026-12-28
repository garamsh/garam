package page

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/lib/errorx"
)

// Lock holds name against every other holder over this folder, in this
// program or another, until release is called. A holder that ends lets
// it go.
func (v *Vault) Lock(name string) (release func() error, err error) {
	if err := v.Locked(); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(v.files.root, "."+name+".lock"), os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, errorx.Wrap(err, "open a Cowork lock")
	}
	if err := lockFile(file); err != nil {
		return nil, errors.Join(errorx.Wrap(err, "take a Cowork lock"), file.Close())
	}
	return file.Close, nil
}
