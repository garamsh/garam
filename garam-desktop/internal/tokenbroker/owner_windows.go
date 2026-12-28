package tokenbroker

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ownersAlone says whether dir is this account's. Windows keeps no mode
// that says who may open a folder, and the app's folders lie under the
// account's own %LocalAppData%, which no other account reads.
func ownersAlone(dir string) bool {
	info, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := info.Owner()
	if err != nil {
		return false
	}
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return false
	}
	if owner.Equals(user.User.Sid) {
		return true
	}
	// An elevated process makes folders that the Administrators own.
	var buffer [128]uint64
	var length uint32
	err = windows.GetTokenInformation(token, windows.TokenOwner, (*byte)(unsafe.Pointer(&buffer)),
		uint32(unsafe.Sizeof(buffer)), &length)
	if err != nil {
		return false
	}
	// TOKEN_OWNER is the one pointer to the SID.
	return owner.Equals(*(**windows.SID)(unsafe.Pointer(&buffer)))
}
