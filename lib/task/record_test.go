package task_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/task"
)

func TestCheckTitle_IsOneLineOfAtMostAHundred(t *testing.T) {
	assert.NoError(t, task.CheckTitle(strings.Repeat("가", task.MaxTitleRunes)))
	for _, s := range []string{"", "  ", "a\nb", "a\x00", strings.Repeat("가", task.MaxTitleRunes+1)} {
		assert.ErrorIs(t, task.CheckTitle(s), task.ErrTitle, "%q", s)
	}
}

func TestCheckText_HoldsNoFileAndNoMoreThanItsLimit(t *testing.T) {
	for _, s := range []string{
		"", "a\n\n- b", "![a chart](https://garam.sh/c.png)", "a file: of notes", "[page](node:p1)",
		strings.Repeat("가", task.MaxTextRunes),
	} {
		assert.NoError(t, task.CheckText(s), "%q", s)
	}
	assert.ErrorIs(t, task.CheckText(strings.Repeat("가", task.MaxTextRunes+1)), task.ErrTextLong)
	for _, s := range []string{"[plan.pdf](file:pc:p-1)", "![](file:block-7)", "[x]( <file:a>)", "a\x00"} {
		assert.ErrorIs(t, task.CheckText(s), task.ErrText, "%q", s)
	}
}

func TestCheckDue_IsADayOrATime(t *testing.T) {
	for _, s := range []string{"", "2026-12-28", "2026-12-28T09:00:00+09:00"} {
		assert.NoError(t, task.CheckDue(s), s)
	}
	for _, s := range []string{"tomorrow", "2026-13-01", "2026-12-28 09:00"} {
		assert.ErrorIs(t, task.CheckDue(s), task.ErrDue, s)
	}
}

func TestCheckLinksAndReaders_HoldTwentyEachOnce(t *testing.T) {
	many := func(n int) []string {
		out := []string{}
		for i := range n {
			out = append(out, fmt.Sprintf("grn:acme/iam/document/%d", i))
		}
		return out
	}
	for name, c := range map[string]struct {
		check func([]string) error
		want  error
	}{"links": {task.CheckLinks, task.ErrLinks}, "readers": {task.CheckReaders, task.ErrReaders}} {
		assert.NoError(t, c.check(many(20)), name)
		for _, bad := range [][]string{many(21), {"a", "a"}, {""}, {"a\nb"}, {strings.Repeat("x", 513)}} {
			assert.ErrorIs(t, c.check(bad), c.want, "%s %.20q", name, bad)
		}
	}
}

func TestCheckComment_MentionsOnlySomebodyInTheTask(t *testing.T) {
	in := func(who string) bool { return who == mina }
	assert.NoError(t, task.CheckComment("done, [@Mina](person:"+mina+")", in))
	assert.NoError(t, task.CheckComment(strings.Repeat("x", task.MaxCommentBytes), in))
	assert.ErrorIs(t, task.CheckComment("[@Jin](person:"+jin+")", in), task.ErrMention)
	for _, s := range []string{"", " \n", "a\x00", strings.Repeat("x", task.MaxCommentBytes+1)} {
		assert.ErrorIs(t, task.CheckComment(s, in), task.ErrComment, "%.20q", s)
	}
}

func TestTaskDeletesComment_IsItsWritersOrWhoAsked(t *testing.T) {
	held := task.Task{Assignee: jin, RequestedBy: hana, Accountable: "user/boss"}
	assert.True(t, held.DeletesComment(mina, mina))
	assert.True(t, held.DeletesComment(hana, mina))
	assert.False(t, held.DeletesComment("user/boss", mina))
	assert.False(t, held.DeletesComment(jin, mina))
	assert.False(t, held.DeletesComment("", ""))
}
