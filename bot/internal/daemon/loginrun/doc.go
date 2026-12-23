// Package loginrun runs the engines' own commands on the accounts' login folders in the host sandbox:
// their sign-ins, and the questions of who is signed in and of whether an engine takes such a folder
// (bot ADR 0109). None of them runs on the host, and nothing here opens a login.
package loginrun
