package hostworkspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestForgetRuns_RemovesTheRunsRecordsAndTreesAndNoOthers(t *testing.T) {
	data, engine := t.TempDir(), t.TempDir()
	gone := []string{
		filepath.Join(engine, "projects/-workspace-tasks-m1/s1.jsonl"),
		filepath.Join(engine, "file-history/s1/a"),
		filepath.Join(engine, "todos/s1-agent-s1.json"),
		filepath.Join(engine, "sessions/2026/12/23/rollout-1.jsonl"),
		filepath.Join(data, "tasks/m1/out.txt"),
		filepath.Join(data, "attachments/m1/in.png"),
		filepath.Join(data, "repo/.git/refs/heads/task/m1"),
		filepath.Join(data, "repo/.git/worktrees/m1/HEAD"),
		filepath.Join(engine, "projects/-workspace-tasks-m1--claude-worktrees-agent-a/s4.jsonl"),
		filepath.Join(engine, "sessions/2026/12/23/rollout-3.jsonl"),
	}
	kept := []string{
		filepath.Join(data, "MEMORY.md"),
		filepath.Join(data, "memory/topic.md"),
		filepath.Join(data, "tasks/m2/out.txt"),
		filepath.Join(engine, "projects/-workspace-tasks-m10/s2.jsonl"),
		filepath.Join(engine, "projects/-home-me-work/s3.jsonl"),
		filepath.Join(engine, "file-history/s2/a"),
		filepath.Join(engine, "sessions/2026/12/23/rollout-2.jsonl"),
		// Another message's identifier begins as the forgotten one does.
		filepath.Join(engine, "projects/-workspace-tasks-m1-x/s5.jsonl"),
	}
	for _, file := range append(append([]string{}, gone...), kept...) {
		write(t, file, "x")
	}
	write(t, gone[3], `{"payload":{"cwd":"/workspace/tasks/m1"}}`+"\n")
	write(t, kept[6], `{"payload":{"cwd":"/workspace/tasks/m2"}}`+"\n")
	write(t, gone[8], `{"type":"summary"}`+"\n"+`{"cwd":"/workspace/tasks/m1/.claude/worktrees/agent-a"}`+"\n")
	write(t, gone[9], `{"payload":{"cwd":"/workspace/tasks/m1/sub"}}`+"\n")
	write(t, kept[7], `{"cwd":"/workspace/tasks/m1-x"}`+"\n")
	packed := filepath.Join(data, "repo/.git/packed-refs")
	write(t, packed, "# pack-refs\naaa refs/heads/task/m1\n^bbb\nccc refs/heads/task/m2\n")

	require.NoError(t, forgetRuns(t.Context(), data, []string{engine, "", engine}, []string{"m1"}, nil))
	require.NoError(t, forgetRuns(t.Context(), data, []string{engine}, []string{"m1"}, nil))

	for _, file := range gone {
		assert.NoFileExists(t, file)
	}
	for _, file := range kept {
		assert.FileExists(t, file)
	}
	left, err := os.ReadFile(packed)
	require.NoError(t, err)
	assert.Equal(t, "# pack-refs\nccc refs/heads/task/m2\n", string(left))
}

func TestForgetRuns_FollowsNoLinkOutOfTheWorkspace(t *testing.T) {
	data, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, "m1/theirs"), "x")
	require.NoError(t, os.Symlink(outside, filepath.Join(data, "tasks")))

	assert.Error(t, forgetRuns(t.Context(), data, nil, []string{"m1"}, nil))
	assert.FileExists(t, filepath.Join(outside, "m1/theirs"))
}

func TestForgetRuns_RefusesAnIdentifierThatIsAPath(t *testing.T) {
	assert.Error(t, forgetRuns(t.Context(), t.TempDir(), nil, []string{"../x"}, nil))
	assert.Error(t, forgetRuns(t.Context(), t.TempDir(), nil, nil, []string{"../x"}))
}

func TestForgetRuns_RemovesAConversationsRecordsAndLeavesItsFolderAndTheOthers(t *testing.T) {
	data, engine := t.TempDir(), t.TempDir()
	gone := []string{
		filepath.Join(engine, "projects/-workspace-conversations-c1/s1.jsonl"),
		filepath.Join(engine, "projects/-workspace-conversations-c1-sub/s3.jsonl"),
		filepath.Join(engine, "todos/s1-agent-s1.json"),
		filepath.Join(engine, "sessions/2026/12/23/rollout-1.jsonl"),
		filepath.Join(data, "conversations/c1.json"),
	}
	kept := []string{
		filepath.Join(data, "conversations/c1/report.md"),
		filepath.Join(data, "repo/.git/refs/heads/conversation/c1"),
		filepath.Join(data, "conversations/c2.json"),
		filepath.Join(engine, "projects/-workspace-conversations-c2/s2.jsonl"),
		filepath.Join(engine, "sessions/2026/12/23/rollout-2.jsonl"),
	}
	for _, file := range append(append([]string{}, gone...), kept...) {
		write(t, file, "x")
	}
	write(t, gone[1], `{"cwd":"/workspace/conversations/c1/sub"}`+"\n")
	write(t, gone[3], `{"payload":{"cwd":"/workspace/conversations/c1"}}`+"\n")
	write(t, kept[4], `{"payload":{"cwd":"/workspace/conversations/c2"}}`+"\n")

	require.NoError(t, forgetRuns(t.Context(), data, []string{engine}, nil, []string{"c1"}))
	require.NoError(t, forgetRuns(t.Context(), data, []string{engine}, nil, []string{"c1"}), "done again")

	for _, file := range gone {
		assert.NoFileExists(t, file)
	}
	for _, file := range kept {
		assert.FileExists(t, file)
	}
}

// git's own lock of the packed refs is the one every writer of them takes, and a workspace that shares the
// repository may hold it meanwhile.
func TestForgetRuns_WaitsForGitsLockOfThePackedRefs(t *testing.T) {
	data := t.TempDir()
	packed := filepath.Join(data, "repo/.git/packed-refs")
	const refs = "aaa refs/heads/task/m1\nccc refs/heads/main\n"
	write(t, packed, refs)
	write(t, packed+".lock", "another's")
	held, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	require.ErrorContains(t, forgetRuns(held, data, nil, []string{"m1"}, nil), "is locked")

	for file, want := range map[string]string{packed: refs, packed + ".lock": "another's"} {
		got, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, want, string(got))
	}
	release := time.AfterFunc(300*time.Millisecond, func() { _ = os.Remove(packed + ".lock") })
	defer release.Stop()
	require.NoError(t, forgetRuns(t.Context(), data, nil, []string{"m1"}, nil))
	got, err := os.ReadFile(packed)
	require.NoError(t, err)
	assert.Equal(t, "ccc refs/heads/main\n", string(got))
	assert.NoFileExists(t, packed+".lock")
}

// A git that was killed leaves its lock, which holds up no removal that has no packed ref to drop.
func TestForgetRuns_LeavesALeftLockWhereNoPackedRefIsDropped(t *testing.T) {
	data := t.TempDir()
	packed := filepath.Join(data, "repo/.git/packed-refs")
	write(t, packed, "ccc refs/heads/main\n")
	write(t, packed+".lock", "a dead git's")
	held, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	require.NoError(t, forgetRuns(held, data, nil, []string{"m1"}, nil))

	assert.FileExists(t, packed+".lock")
}
