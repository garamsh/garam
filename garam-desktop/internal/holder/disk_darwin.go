package holder

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// noBackup has Time Machine and what goes by its mark leave the file at path
// out, wherever it is moved: the mark is the file's own. It is what
// `tmutil addexclusion` writes, a property list that holds one string.
func noBackup(path string) error {
	const mark, by = "com.apple.metadata:com_apple_backup_excludeItem", "com.apple.backupd"
	list := append([]byte("bplist00_\x10"), byte(len(by)))
	list = append(list, by...)
	table := byte(len(list))
	list = append(list, 8, // where the string begins
		0, 0, 0, 0, 0, 0, // the trailer: unused, and one byte for an offset and a reference
		1, 1,
		0, 0, 0, 0, 0, 0, 0, 1, // one object
		0, 0, 0, 0, 0, 0, 0, 0, // which is the first
		0, 0, 0, 0, 0, 0, 0, table)
	if err := unix.Setxattr(path, mark, list, 0); err != nil {
		return fmt.Errorf("leave the disk of the logins out of backups: %w", err)
	}
	return nil
}
