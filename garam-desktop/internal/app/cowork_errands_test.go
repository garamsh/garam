package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
)

// orgErrands is garam with the person's bots on two PCs, refusing every
// change of an errand with err.
type orgErrands struct {
	app.OrgTasks
	err error
}

func (o orgErrands) ErrandBots(context.Context) ([]document.ErrandBot, error) {
	return []document.ErrandBot{{Name: "scout", PCID: "here"}, {Name: "mira", PCID: "here"}, {Name: "lost", PCID: "here"}, {Name: "scout", PCID: "there"}}, nil
}

func (o orgErrands) OrgAssignErrand(context.Context, string, string, document.TaskErrandDraft) (document.Task, error) {
	return document.Task{}, o.err
}

func (o orgErrands) OrgAnswerErrand(context.Context, string, string, document.ErrandAnswerDraft) (document.Task, error) {
	return document.Task{}, o.err
}

func (o orgErrands) OrgRestartErrand(context.Context, string, int) (document.Task, error) {
	return document.Task{}, o.err
}

// here is this PC's errands.
type here struct{ touched int }

func (h *here) Touch() { h.touched++ }

func (h *here) Unable(_ context.Context, bot string) (errand.Reason, error) {
	return map[string]errand.Reason{"scout": "planNotPersonal"}[bot], map[string]error{"lost": errors.New("no answer")}[bot]
}

func (h *here) Passage(_ context.Context, org, page, bot string) (errand.Passage, bool, error) {
	return errand.Passage{Text: "How to report."}, org == "acme" && page == "p" && bot == "grn:scout", nil
}

func TestCoworkTaskService_ABotOfThisPCSaysWhyItCanDoNoErrand(t *testing.T) {
	s := app.NewCoworkTaskService(ownTasks(t), orgErrands{}, app.WithErrands(&here{}, "here"))
	bots, err := s.ErrandBots(t.Context())
	require.NoError(t, err)
	var said []string
	for _, b := range bots {
		said = append(said, b.Unable)
	}
	assert.Equal(t, []string{"planNotPersonal", "", "", ""}, said, "nothing is said of another PC's bot, nor of one that did not answer")

	p, err := s.ErrandPassage(t.Context(), "acme", "p", "grn:scout")
	require.NoError(t, err)
	assert.Equal(t, &errand.Passage{Text: "How to report."}, p)
	p, err = s.ErrandPassage(t.Context(), "acme", "q", "grn:scout")
	require.NoError(t, err)
	assert.Nil(t, p)
}

func TestCoworkTaskService_WhatThePersonLetsWaitIsTakenAtOnce(t *testing.T) {
	for _, refused := range []error{nil, errors.New("no")} {
		at := &here{}
		s := app.NewCoworkTaskService(ownTasks(t), orgErrands{err: refused}, app.WithErrands(at, "here"))
		_, first := s.AssignErrand(t.Context(), "acme", "p", document.TaskErrandDraft{})
		_, second := s.AnswerErrand(t.Context(), "e1", "q1", document.ErrandAnswerDraft{})
		_, third := s.RestartErrand(t.Context(), "e1", 1)
		for _, err := range []error{first, second, third} {
			assert.Equal(t, refused == nil, err == nil)
		}
		assert.Equal(t, map[bool]int{true: 3, false: 0}[refused == nil], at.touched)
	}
}
