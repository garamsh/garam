package task

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of the comments on a task.
const (
	// MaxComments is how many comments a task holds.
	MaxComments = 1000
	// MaxCommentBytes is the longest a comment is.
	MaxCommentBytes = 8 << 10
)

// The refusals of a comment.
var (
	ErrComment = errorx.NewWithCode(errorx.KindInvalidArgument, "task.comment",
		"a comment is 1 byte to 8 KiB of text", nil)
	ErrComments = errorx.NewWithCode(errorx.KindResourceExhausted, "task.comments",
		"the task has as many comments as it holds", map[string]string{"max": strconv.Itoa(MaxComments)})
	ErrMention = errorx.NewWithCode(errorx.KindInvalidArgument, "task.mention",
		"a comment mentions only somebody in the task", nil)
	ErrCommentAuthor = errorx.NewWithCode(errorx.KindPermissionDenied, "task.comment_author",
		"a comment is its writer's to change, and its writer or whoever asked for the task deletes it", nil)
)

// mention is a mention as a body writes it, `[@name](person:<id>)`.
var mention = regexp.MustCompile(`\[[^\]\n]*\]\(person:([^)\s]+)\)`)

// Mentions answers the people and bots s mentions, each once, in the
// order they first stand.
func Mentions(s string) []string {
	out := []string{}
	for _, m := range mention.FindAllStringSubmatch(s, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

// CheckComment refuses what is no comment, and one that mentions
// somebody in says is not in the task.
func CheckComment(s string, in func(string) bool) error {
	if strings.TrimSpace(s) == "" || len(s) > MaxCommentBytes || !text(s) {
		return ErrComment
	}
	if slices.ContainsFunc(Mentions(s), func(who string) bool { return !in(who) }) {
		return ErrMention
	}
	return nil
}

// DeletesComment reports whether who may delete a comment writer wrote:
// its writer, or whoever asked for the task. Changing it is its
// writer's alone.
func (t Task) DeletesComment(who, writer string) bool {
	return who != "" && (who == writer || who == t.RequestedBy)
}
