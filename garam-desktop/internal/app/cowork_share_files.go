package app

import (
	"context"
	"errors"
	"regexp"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// A shared page's copy gets no file (ADR-0387): a line naming a page
// with a file names it in the copy as a file on the owner's PC.

var (
	// A line that is one link to a page, and one to a file on the
	// owner's PC.
	pageLine = regexp.MustCompile(`(?m)^(\[[^\[\]\n]*\]\()node:([^()\s]+)(\)\r?)$`)
	pcLine   = regexp.MustCompile(`(?m)^(\[[^\[\]\n]*\]\()file:pc:([^()\s]+)(\)\r?)$`)
)

// outward is body as its copy holds it.
func (s *CoworkShareService) outward(ctx context.Context, body string) (string, error) {
	var failed error
	out := pageLine.ReplaceAllStringFunc(body, func(line string) string {
		m := pageLine.FindStringSubmatch(line)
		n, err := s.pages.PageNode(ctx, m[2])
		if err != nil {
			// A link to no page is left as it is written.
			if !errors.Is(err, document.ErrUnknownNode) {
				failed = errors.Join(failed, err)
			}
			return line
		}
		if n.Type != document.NodeFile {
			return line
		}
		return m[1] + "file:pc:" + m[2] + m[3]
	})
	return out, failed
}

// inward is a copy's body as the owner's page holds it.
func inward(body string) string {
	return pcLine.ReplaceAllString(body, "${1}node:${2}${3}")
}
