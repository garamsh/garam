package loginrun

import (
	"regexp"
	"strings"
	"time"
)

const (
	// consoleWidth and consoleHeight size the sign-in's terminal. The harness wraps what it prints at
	// the terminal's width, and a wrapped address is a cut one, so the terminal is wider than anything
	// the harness prints on one line (LOGIN-5).
	consoleWidth  = 1000
	consoleHeight = 50
	// verifyTimeout bounds a verification: the harness retries a provider it cannot reach for as long
	// as it runs, so a verification that outlasts this reached no verdict (LOGIN-2).
	verifyTimeout = 2 * time.Minute
	// runPath is the PATH of a run on the host, after the harness's own folders.
	runPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

var (
	oscSequence = regexp.MustCompile("\x1b\\]([^\x07\x1b]*)(?:\x07|\x1b\\\\)")
	csiSequence = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
	escSequence = regexp.MustCompile("\x1b[ -/]*[0-~]")
	controls    = regexp.MustCompile("[\x00-\x08\x0b-\x1f\x7f]")
)

// terminalText is the hyperlink targets a line of terminal output carries and the text it shows,
// with every escape sequence taken out. A CSI is read as a space: the harness moves the cursor between
// words rather than printing a space.
func terminalText(line string) (links []string, text string) {
	text = oscSequence.ReplaceAllStringFunc(line, func(seq string) string {
		// A hyperlink is `8;<params>;<target>`, and one with no target ends a link.
		if hyperlink, ok := strings.CutPrefix(oscSequence.FindStringSubmatch(seq)[1], "8;"); ok {
			if _, target, ok := strings.Cut(hyperlink, ";"); ok && target != "" {
				links = append(links, target)
			}
		}
		return ""
	})
	text = csiSequence.ReplaceAllString(text, " ")
	text = escSequence.ReplaceAllString(text, "")
	text = controls.ReplaceAllString(text, " ")
	return links, text
}

// httpsAddress is the address a line shows, and whether it shows one (LOGIN-5). A hyperlink's target
// is taken first: it is the whole address where the text the line shows is cut by the terminal.
func httpsAddress(links []string, text string) (string, bool) {
	for _, link := range links {
		if strings.HasPrefix(link, "https://") {
			return link, true
		}
	}
	for _, field := range strings.Fields(text) {
		field = strings.Trim(field, `"'()[]<>,`)
		if strings.HasPrefix(field, "https://") {
			return field, true
		}
	}
	return "", false
}
