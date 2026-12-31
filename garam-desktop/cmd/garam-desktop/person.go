package main

import (
	"cmp"
	"os/user"
	"strings"
)

// personName is what the person at this computer is called: their full
// name, or their account's where the system keeps none. Windows writes
// an account's name after its domain (DOMAIN\name).
func personName(goos string, current *user.User) string {
	account := current.Username
	if goos == "windows" {
		account = account[strings.LastIndexByte(account, '\\')+1:]
	}
	return cmp.Or(current.Name, account)
}
