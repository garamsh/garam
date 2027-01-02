//go:build !windows

package bridge

import (
	"fmt"
	"io/fs"
	"os"
)

func ours(folder string, closed fs.FileMode) error {
	info, err := os.Stat(folder)
	if err != nil {
		return err
	}
	if by, ok := owner(info); !ok || by != 0 && by != os.Geteuid() {
		return fmt.Errorf("%s belongs to an account that is neither root nor this one", folder)
	}
	if mode := info.Mode().Perm(); mode&closed != 0 {
		return fmt.Errorf("%s is open to other accounts: its mode is %#o", folder, mode)
	}
	return nil
}
