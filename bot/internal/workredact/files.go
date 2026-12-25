package workredact

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Names of files that hold secrets, and the folders and names that make a file of a plain name one.
var (
	secretNames = []string{
		".env", ".envrc", "credentials", "credentials.json", ".credentials.json", ".netrc", ".npmrc",
		".pypirc", ".git-credentials", ".pgpass", "auth.json", "kubeconfig", "id_rsa", "id_ed25519",
		"id_ecdsa", "id_dsa",
	}
	secretEndings = []string{".pem", ".key", ".p12", ".pfx", ".ppk", ".keystore", ".jks", ".tfvars", ".tfstate"}
	secretPlaces  = []string{".docker/config.json", ".kube/config", ".config/gh/hosts.yml"}
	// examples are the endings of an .env file that shows its form and holds none of its values.
	examples = []string{".example", ".sample", ".template", ".dist"}
)

var (
	// copies are what a kept copy of a file adds to its name.
	copies = []string{".bak", ".old", ".orig", ".backup", ".save", "~"}
	// public are the files of a .ssh folder that hold no secret.
	public = []string{"known_hosts", "known_hosts.old", "config", "authorized_keys"}
	// environ is the file that says a process's environment.
	environ = regexp.MustCompile(`(?:^|/)proc/[^/]+(?:/task/[^/]+)?/environ$`)
	// oneOf is a pattern's bracket that holds one character, and so says that character.
	oneOf = regexp.MustCompile(`\[([^\]\[!^\\-])\]`)
)

// secretFile says whether the file at p, or a file the pattern p matches, is one that holds secrets.
func secretFile(p string) bool {
	p = oneOf.ReplaceAllString(strings.ToLower(strings.ReplaceAll(p, `\`, "/")), "$1")
	if environ.MatchString(p) {
		return true
	}
	name := path.Base(p)
	for cut := true; cut; {
		cut = false
		for _, end := range copies {
			if rest, ok := strings.CutSuffix(name, end); ok && rest != "" {
				name, cut = rest, true
			}
		}
	}
	glob := strings.IndexAny(name, "*?[")
	folder := "/" + path.Dir(p) + "/"
	switch {
	case strings.Contains(folder, "/.ssh/") && !strings.HasSuffix(name, ".pub") && !slices.Contains(public, name):
		return name != ".ssh"
	case name == ".ssh":
		return true
	case (strings.Contains(folder, "/.aws/") || strings.Contains(folder, "/.kube/")) && glob >= 0:
		return true
	// jq writes a member of each of a list as .items[].key.
	case strings.Contains(name, "[]"):
		return false
	}
	// A pattern names a secret file where what it says before its first sign does, or where it
	// matches one and says enough of its name.
	if glob >= 0 {
		if (glob >= 3 || glob == 2 && name[0] == '.') && slices.ContainsFunc(secretNames, func(secret string) bool {
			matched, err := path.Match(name, secret)
			return err == nil && matched
		}) {
			return true
		}
		if secretName(name[:glob], p) {
			return true
		}
	}
	return secretName(name, p)
}

// secretName says whether name, the last of the path p, is that of a file of secrets.
func secretName(name, p string) bool {
	switch {
	case slices.Contains(secretNames, name):
		return true
	case strings.HasPrefix(name, ".env."), strings.HasSuffix(name, ".env"):
		return !slices.ContainsFunc(examples, func(end string) bool { return strings.HasSuffix(name, end) })
	case strings.HasPrefix(name, "secrets."), strings.HasPrefix(name, "secret."):
		return slices.Contains([]string{".yaml", ".yml", ".json", ".toml", ".env"}, path.Ext(name))
	// .items.key is a member, not a file.
	case path.Ext(name) == ".key" && strings.HasPrefix(name, "."):
		return false
	}
	return slices.Contains(secretEndings, path.Ext(name)) ||
		slices.ContainsFunc(secretPlaces, func(place string) bool { return strings.HasSuffix(p, place) })
}

// ReadsSecrets says whether a call that acts on subject, a path or a command, names a file that holds
// secrets, so that its whole output is withheld.
func ReadsSecrets(subject string) bool {
	words := strings.FieldsFunc(subject, func(r rune) bool {
		return strings.ContainsRune(" \t\r\n\"'`|;&<>()=,{}:", r)
	})
	return slices.ContainsFunc(words, secretFile)
}
