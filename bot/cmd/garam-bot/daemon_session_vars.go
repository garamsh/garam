package main

import (
	"context"
	"strconv"
	"strings"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// showEnvironment is the environment of the person's service manager, which a desktop adds its session's
// variables to after the manager, and maybe this daemon, has started.
func showEnvironment() (string, error) {
	return systemctl(context.Background(), "--user", "show-environment")
}

// personsSession reads the variables of the person's session (hostworkspace.SessionNames) each time it is
// asked: from what show answers, and from the daemon's own environment, which lookup answers, where show
// fails.
func personsSession(show func() (string, error), lookup func(string) (string, bool)) func() map[string]string {
	return func() map[string]string {
		from := lookup
		if said, err := show(); err == nil {
			managers := environmentOf(said)
			from = func(name string) (string, bool) {
				value, ok := managers[name]
				return value, ok
			}
		}

		return sessionVariables(from)
	}
}

// environmentOf reads what `systemctl show-environment` prints: a NAME=value a line, a value with characters
// a shell would take for its own written as $'...'.
func environmentOf(said string) map[string]string {
	env := map[string]string{}
	for line := range strings.Lines(said) {
		name, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		if !ok {
			continue
		}
		if quoted, ok := strings.CutPrefix(value, "$'"); ok && strings.HasSuffix(quoted, "'") {
			value = unquote(strings.TrimSuffix(quoted, "'"))
		}
		env[name] = value
	}

	return env
}

// unquote undoes the C escapes of a $'...' value. What is no escape it knows stays as it is.
func unquote(quoted string) string {
	var value strings.Builder
	for quoted != "" {
		if rest, ok := strings.CutPrefix(quoted, `\"`); ok {
			value.WriteByte('"')
			quoted = rest
			continue
		}
		r, multibyte, rest, err := strconv.UnquoteChar(quoted, '\'')
		switch {
		case err != nil:
			value.WriteByte(quoted[0])
			quoted = quoted[1:]
			continue
		case r < 0x80 || multibyte:
			value.WriteRune(r)
		default:
			value.WriteByte(byte(r))
		}
		quoted = rest
	}

	return value.String()
}

// sessionVariables are those of hostworkspace.SessionNames that lookup answers.
func sessionVariables(lookup func(string) (string, bool)) map[string]string {
	env := map[string]string{}
	for _, name := range hostworkspace.SessionNames {
		if value, ok := lookup(name); ok && value != "" {
			env[name] = value
		}
	}

	return env
}
