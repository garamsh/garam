package bridge

import (
	"fmt"
	"io/fs"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ours reads who owns folder and who may open it, which Windows says in
// an access list and not in a mode. The account, the system and its
// administrators stand where an account and root do elsewhere. With any
// right closed, no other account is let in at all.
func ours(folder string, closed fs.FileMode) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("find the account: %w", err)
	}
	trusted := func(sid *windows.SID) bool {
		return sid.Equals(user.User.Sid) || sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
	}
	sd, err := windows.GetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read who may open %s: %w", folder, err)
	}
	by, _, err := sd.Owner()
	if err != nil {
		return fmt.Errorf("read who owns %s: %w", folder, err)
	}
	if !trusted(by) {
		return fmt.Errorf("%s belongs to another account", folder)
	}
	if closed == 0 {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("read who may open %s: %w", folder, err)
	}
	if dacl == nil {
		return fmt.Errorf("%s is open to every account", folder)
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("read who may open %s: %w", folder, err)
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			if sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)); !trusted(sid) {
				return fmt.Errorf("%s is open to another account, %s", folder, sid)
			}
		default:
			return fmt.Errorf("%s has an access list that cannot be read", folder)
		}
	}
	return nil
}
