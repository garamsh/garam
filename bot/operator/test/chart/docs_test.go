//go:build chart

package chart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// samples stand for the placeholders the install documents write, by the text between the angle brackets.
// A placeholder this table lacks fails the test, so a new one is given a value here instead of going
// unchecked.
var samples = map[string]string{
	"version":                "1.0.0",
	"digest":                 strings.Repeat("ab", 32),
	"repository":             "registry.example/garam/image",
	"tag":                    "1.0.0",
	"the range from step 4":  "10.96.0.0/16",
	"the port from step 4":   "443",
	"garam's connection URL": "https://garam.example",
	"garam's base URL":       "https://garam.example",
	"garam's issuer identifier, https://<host>/api": "https://garam.example/api",
	"garam's machine origin":                        "https://machine.garam.example",
	"your Service CIDR":                             "10.96.0.0/12",
	"your egress gateway's LLM listener URL":        "https://egress.example/v1",
	"your Pod CIDR":                                 "10.244.0.0/16",
	"the Kubernetes API's address range":            "10.96.0.0/16",
	"token-file":                                    "token",
	"garam-root.pem":                                "root.pem",
}

var placeholder = regexp.MustCompile(`<[^<>]*(?:<[^<>]*>[^<>]*)*>`)

// fill puts a sample in each placeholder of text, and says each it has none for.
func fill(t *testing.T, text string) string {
	t.Helper()
	return placeholder.ReplaceAllStringFunc(text, func(found string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(found, "<"), ">")
		if sample, ok := samples[inner]; ok {
			return sample
		}
		t.Errorf("the install documents write the placeholder %s, which docs_test.go has no sample for", found)
		return found
	})
}

// fillYAML does fill for the lines of a values file that are not comments.
func fillYAML(t *testing.T, text string) string {
	t.Helper()
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			lines[i] = fill(t, line)
		}
	}
	return strings.Join(lines, "\n")
}

// blocks are the fenced blocks of language in the file's lines from the heading that starts with from up
// to the one that starts with to, which is empty for the file's end.
func blocks(t *testing.T, file, language, from, to string) []string {
	t.Helper()
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	var out []string
	current := make([]string, 0, 1)
	in, open := from == "", false
	for line := range strings.SplitSeq(string(raw), "\n") {
		switch {
		case !open && strings.HasPrefix(line, "#") && from != "" && strings.HasPrefix(strings.TrimLeft(line, "# "), from):
			in = true
		case !open && strings.HasPrefix(line, "#") && to != "" && strings.HasPrefix(strings.TrimLeft(line, "# "), to):
			in = false
		case in && !open && line == "```"+language:
			open, current = true, current[:0]
		case open && line == "```":
			open = false
			out = append(out, strings.Join(current, "\n"))
		case open:
			current = append(current, line)
		}
	}
	return out
}

// namespaceFlag is helm's flag for the release namespace.
const namespaceFlag = "--namespace"

func helmTemplate(t *testing.T, args ...string) {
	t.Helper()
	all := make([]string, 0, 5+len(args))
	all = append(all, "template", releaseName, chartDir, namespaceFlag, releaseNamespace)
	cmd := exec.Command(helm, append(all, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helm template of the documented install: %v\n%s", err, out)
	}
	assert.Contains(t, string(out), "kind: Deployment")
}

// The chart README's install command, as it is written, renders the chart. Its placeholders take the
// samples above, and nothing else is added: a flag it lacks fails here instead of at an administrator's.
func TestInstallDocs_ChartREADMECommandRenders(t *testing.T) {
	shell := blocks(t, filepath.Join(chartDir, "README.md"), "sh", "Installing", "")
	var command string
	for _, b := range shell {
		if strings.Contains(b, "helm install") {
			command = strings.ReplaceAll(b, "\\\n", " ")
		}
	}
	require.NotEmpty(t, command, "the README has no helm install command")
	var args []string
	flag := regexp.MustCompile(`--(set|set-json) (\S+?)=(.+?)(?: --|$)`)
	rest := command
	for {
		m := flag.FindStringSubmatchIndex(rest)
		if m == nil {
			break
		}
		value := strings.Trim(strings.TrimSpace(rest[m[6]:m[7]]), "'")
		args = append(args, "--"+rest[m[2]:m[3]], strings.Trim(rest[m[4]:m[5]], "'")+"="+fill(t, value))
		rest = rest[m[7]:]
		if !strings.HasPrefix(rest, " --") {
			rest = " --" + strings.TrimPrefix(rest, "--")
		}
	}
	require.NotEmpty(t, args, fmt.Sprintf("no --set flag was read from %q", command))
	helmTemplate(t, args...)
}

// The operator README's values.yaml, the blocks of its step 5 as it writes them, render the chart.
func TestInstallDocs_OperatorREADMEValuesRender(t *testing.T) {
	yaml := blocks(t, filepath.Join(chartDir, "..", "..", "..", "README.md"), "yaml", "5. Write your values", "6. Install")
	require.NotEmpty(t, yaml)
	dir := t.TempDir()
	args := make([]string, 0, 2*len(yaml)+2)
	for i, b := range yaml {
		file := filepath.Join(dir, fmt.Sprintf("values-%d.yaml", i))
		require.NoError(t, os.WriteFile(file, []byte(fillYAML(t, b)), 0o600))
		args = append(args, "--values", file)
	}
	args = append(args, "--set-json", `watchNamespaces=["game-team"]`)
	helmTemplate(t, args...)
}
