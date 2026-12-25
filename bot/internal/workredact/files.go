package workredact

import (
	"path"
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

// secretFile says whether the file at p is one that holds secrets.
func secretFile(p string) bool {
	p = strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	name := path.Base(p)
	switch {
	case slices.Contains(secretNames, name):
		return true
	case strings.HasPrefix(name, ".env."), strings.HasSuffix(name, ".env"):
		return !slices.ContainsFunc(examples, func(end string) bool { return strings.HasSuffix(name, end) })
	case strings.HasPrefix(name, "secrets."), strings.HasPrefix(name, "secret."):
		return slices.Contains([]string{".yaml", ".yml", ".json", ".toml", ".env"}, path.Ext(name))
	}
	return slices.Contains(secretEndings, path.Ext(name)) ||
		slices.ContainsFunc(secretPlaces, func(place string) bool { return strings.HasSuffix(p, place) })
}

// ReadsSecrets says whether a call that acts on subject, a path or a command, names a file that holds
// secrets, so that its whole output is withheld.
func ReadsSecrets(subject string) bool {
	words := strings.FieldsFunc(subject, func(r rune) bool {
		return strings.ContainsRune(" \t\r\n\"'`|;&<>()=,", r)
	})
	return slices.ContainsFunc(words, secretFile)
}
