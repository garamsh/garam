package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/goja"
	documentsqlite "github.com/garamsh/garam/garam-desktop/internal/document/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type botsOff struct{ participant.Bots }

// documentsHub is the hub's documents over a new hub.db, with the owner
// and the bot mira.
func documentsHub(t *testing.T, now func() time.Time) document.Service {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), botsOff{})
	require.NoError(t, participants.EnsureOwner(ctx, "Noor"))
	require.NoError(t, participantsqlite.New(db).Add(ctx, participant.Participant{ID: "mira", Kind: participant.KindBot, Name: "mira"}))
	engine, err := goja.New()
	require.NoError(t, err)
	return document.NewService(documentsqlite.New(db), participants, engine, now)
}

func TestMoveDocuments_FoldersBecomeDrawersAndDocumentsPagesWithTheirHistory(t *testing.T) {
	ctx := t.Context()
	at := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	now := func() time.Time { at = at.Add(time.Minute); return at }
	docs := documentsHub(t, now)
	owner := participant.OwnerID

	plans, err := docs.CreateFolder(ctx, owner, document.NewFolder{Name: "Plans"})
	require.NoError(t, err)
	// Four folders deep: the fourth's documents go in the third drawer.
	deep := plans
	for _, name := range []string{"2026", "Q4", "Week 1"} {
		deep, err = docs.CreateFolder(ctx, owner, document.NewFolder{Name: name, Parent: deep.ID})
		require.NoError(t, err)
	}
	require.NoError(t, docs.SetRule(ctx, owner, document.Rule{Folder: plans.ID, Participant: "mira", Level: document.LevelEdit}))
	roadmap, err := docs.Create(ctx, owner, document.Draft{
		Title: "Road/map", Description: "Where we go", Format: document.FormatMarkdown, Content: "# Road", Folder: plans.ID,
	})
	require.NoError(t, err)
	_, err = docs.Change(ctx, "mira", roadmap.ID, document.Draft{
		Title: "Road/map", Description: "Where we go", Format: document.FormatMarkdown, Content: "# Road\n\nNorth", Version: 1,
	})
	require.NoError(t, err)
	twin, err := docs.Create(ctx, owner, document.Draft{Title: "Road/map", Format: document.FormatText, Content: "again", Folder: plans.ID})
	require.NoError(t, err)
	sketch, err := docs.Create(ctx, owner, document.Draft{
		Title: "Sketch", Format: document.FormatCanvas, Content: document.CanvasSignature + "\n# {\"id\":\"p1\",\"name\":\"Page 1\"}\n", Folder: deep.ID,
	})
	require.NoError(t, err)

	root := filepath.Join(t.TempDir(), "cowork")
	cowork, err := disk.Open(t.Context(), root, &pagetest.Keyring{}, now)
	require.NoError(t, err)
	require.NoError(t, app.MoveDocuments(ctx, docs, cowork))

	page, err := cowork.Node(ctx, roadmap.ID)
	require.NoError(t, err)
	assert.Equal(t, "Plans/Road-map", page.Path, "a title makes a name, in its folder's drawer")
	assert.Equal(t, document.NodePage, page.Type)
	assert.Equal(t, "Where we go\n\n# Road\n\nNorth", page.Body, "the description opens the body")
	assert.Equal(t, owner, page.Author)
	assert.Equal(t, "mira", page.Editor)
	assert.Equal(t, 2, page.Version)
	versions, err := cowork.Versions(ctx, roadmap.ID)
	require.NoError(t, err)
	require.Len(t, versions, 2, "every version is kept")
	assert.Equal(t, document.VersionCreate, versions[0].Kind)
	assert.Equal(t, owner, versions[0].Editor)
	assert.Equal(t, "mira", versions[1].Editor)
	first, err := cowork.Version(ctx, roadmap.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, "Where we go\n\n# Road", first.Body)

	second, err := cowork.Node(ctx, twin.ID)
	require.NoError(t, err)
	assert.Equal(t, "Plans/Road-map (2)", second.Path, "a name the drawer holds takes the lowest free number")

	canvas, err := cowork.Node(ctx, sketch.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodeCanvas, canvas.Type)
	assert.Equal(t, "Plans/2026/Q4/Sketch", canvas.Path, "drawers nest three deep at most")

	drawer, err := cowork.Node(ctx, plans.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodeDrawer, drawer.Type, "a folder keeps its ID as a drawer")

	_, err = os.Stat(filepath.Join(root, app.MovedMark))
	require.NoError(t, err, "the move is marked")
	_, err = docs.Create(ctx, owner, document.Draft{Title: "Later", Format: document.FormatMarkdown, Content: "x"})
	require.NoError(t, err)
	require.NoError(t, app.MoveDocuments(ctx, docs, cowork))
	found, err := cowork.Search(ctx, "", "Later")
	require.NoError(t, err)
	assert.Empty(t, found, "once marked, nothing moves again")
}

func TestMoveDocuments_AMoveCutShortMovesWhatIsLeft(t *testing.T) {
	ctx := t.Context()
	docs := documentsHub(t, time.Now)
	d, err := docs.Create(ctx, participant.OwnerID, document.Draft{Title: strings.Repeat("a", 120), Format: document.FormatMarkdown, Content: "x"})
	require.NoError(t, err)
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	kept, err := cowork.KeepUnder("", document.Node{ID: d.ID, Name: "Kept", Type: document.NodePage, Version: 1}, nil)
	require.NoError(t, err)

	require.NoError(t, app.MoveDocuments(ctx, docs, cowork))

	n, err := cowork.Node(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, kept.Path, n.Path, "what was moved stays as it is")
	tree, err := cowork.Tree(ctx)
	require.NoError(t, err)
	assert.Len(t, tree, 1)
}

func TestNameFrom_MakesANameOfATitle(t *testing.T) {
	assert.Equal(t, "a-b c", document.NameFrom("a/b\n\tc", document.UntitledDocument))
	assert.Equal(t, "hidden", document.NameFrom(" ..hidden", document.UntitledDocument))
	assert.Equal(t, document.UntitledFolder, document.NameFrom("...", document.UntitledFolder))
	assert.Len(t, []rune(document.NameFrom(strings.Repeat("가", 150), document.UntitledDocument)), document.MaxNameRunes)
}
