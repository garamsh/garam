package wsl

import (
	"errors"
	"fmt"
	"io/fs"

	"golang.org/x/sys/windows/registry"
)

// lxss is where Windows records the account's distributions.
const lxss = `Software\Microsoft\Windows\CurrentVersion\Lxss`

// Locations answers the folder that each of the account's registrations of
// name has its disk file in.
func Locations(name string) (_ []string, err error) {
	all, err := registry.OpenKey(registry.CURRENT_USER, lxss, registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the registrations of WSL: %w", err)
	}
	defer func() { err = errors.Join(err, all.Close()) }()
	keys, err := all.ReadSubKeyNames(-1)
	if err != nil {
		return nil, fmt.Errorf("read the registrations of WSL: %w", err)
	}
	var at []string
	for _, id := range keys {
		base, found, err := location(id, name)
		if err != nil {
			return nil, fmt.Errorf("read the registration %s of WSL: %w", id, err)
		}
		// One with no folder counts too: a name registered twice is not ours.
		if found {
			at = append(at, base)
		}
	}
	return at, nil
}

// location is the folder of the registration id, where that is of name.
func location(id, name string) (_ string, found bool, err error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, lxss+`\`+id, registry.QUERY_VALUE)
	if err != nil {
		return "", false, err
	}
	defer func() { err = errors.Join(err, k.Close()) }()
	has, _, err := k.GetStringValue("DistributionName")
	if errors.Is(err, fs.ErrNotExist) || err == nil && has != name {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	base, _, err := k.GetStringValue("BasePath")
	if errors.Is(err, fs.ErrNotExist) {
		return "", true, nil
	}
	return base, err == nil, err
}
