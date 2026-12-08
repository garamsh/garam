// Package api serves cowork's HTTP surface: the page tree generated
// from api/openapi.yaml, and each page's real-time sync over a
// WebSocket.
package api

import (
	"encoding/json"
	"net/http"
	"time"

	apigen "github.com/garamsh/garam/cowork/api"
	"github.com/garamsh/garam/cowork/internal/artifact"
	"github.com/garamsh/garam/cowork/internal/channel"
	"github.com/garamsh/garam/cowork/internal/collab"
	"github.com/garamsh/garam/cowork/internal/mcp"
	"github.com/garamsh/garam/cowork/internal/page"
	"github.com/garamsh/garam/cowork/internal/platform"
	"github.com/garamsh/garam/cowork/internal/task"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Server implements the generated apigen.ServerInterface and the sync
// endpoint beside it.
type Server struct {
	pages     page.Service
	collab    collab.Service
	channels  channel.Service
	tasks     task.Service
	artifacts artifact.Service
	platform  platform.Platform
	tools     *mcp.Tools
	// origins are the host patterns a browser may open a sync
	// WebSocket from, besides cowork's own host.
	origins []string
	// recheck is how often an open WebSocket's caller is asked again.
	recheck time.Duration
}

var _ apigen.ServerInterface = (*Server)(nil)

// NewServer answers the surface over its services.
func NewServer(pages page.Service, collabs collab.Service, channels channel.Service, tasks task.Service, artifacts artifact.Service, p platform.Platform, origins []string, recheck time.Duration) *Server {
	return &Server{
		pages: pages, collab: collabs, channels: channels, tasks: tasks, artifacts: artifacts, platform: p, origins: origins, recheck: recheck,
		tools: mcp.New(pages, collabs, channels, tasks, artifacts, p),
	}
}

// caller identifies the request's caller with the platform.
func (s *Server) caller(r *http.Request) (platform.Caller, error) {
	return s.platform.Identify(r.Context(), credentialOf(r))
}

// bearerCaller identifies the request's caller by its bearer alone,
// and answers unauthenticated for a request that carries none.
func (s *Server) bearerCaller(r *http.Request) (platform.Caller, error) {
	cred := credentialOf(r)
	if cred.Bearer == "" {
		return platform.Caller{}, errorx.New(errorx.KindUnauthenticated, "the tools take a bearer token: run `garam login` and give your client `garam mcp cowork`, or send a session's bearer")
	}
	return s.platform.Identify(r.Context(), cred)
}

func pageToAPI(p page.Page) apigen.Page {
	out := apigen.Page{
		Id:        p.ID,
		Grn:       p.GRN().String(),
		Org:       p.Org,
		Parent:    p.Parent,
		Title:     p.Title,
		Position:  p.Position,
		CreatedBy: p.CreatedBy.String(),
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
		Kind:      apigen.DocumentKind(p.Kind),
		Scope:     apigen.DocumentScope(p.Scope),
		Team:      p.Team,
		Owner:     p.Owner.String(),
		Attendees: grnStrings(p.Attendees),
	}
	// A document that is not a task has none of the task's fields, and
	// they are left out rather than sent empty (ADR-0215 §3).
	if !p.Assignee.IsZero() {
		assignee := p.Assignee.String()
		out.Assignee = &assignee
	}
	if p.Status != "" {
		status := apigen.DocumentStatus(p.Status)
		out.Status = &status
	}
	if p.Due != "" {
		due := p.Due
		out.Due = &due
	}
	return out
}

func decodeJSON(r *http.Request, into any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return errorx.Wrap(err, "request body", errorx.KindInvalidArgument)
	}
	return nil
}

// ListPages implements apigen.ServerInterface.
func (s *Server) ListPages(w http.ResponseWriter, r *http.Request, org apigen.OrgPath) {
	c, err := s.caller(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	pages, err := s.pages.List(r.Context(), c, org)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := apigen.PageList{Pages: make([]apigen.Page, len(pages))}
	for i, p := range pages {
		out.Pages[i] = pageToAPI(p)
	}
	writeJSON(w, http.StatusOK, out)
}

// CreatePage implements apigen.ServerInterface.
func (s *Server) CreatePage(w http.ResponseWriter, r *http.Request, org apigen.OrgPath) {
	c, err := s.caller(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var body apigen.PageCreate
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	in := page.CreateInput{
		Title: body.Title, Parent: deref(body.Parent), Team: deref(body.Team), Due: deref(body.Due),
		Kind: page.Kind(deref(body.Kind)), Scope: page.Scope(deref(body.Scope)), Status: page.Status(deref(body.Status)),
	}
	if in.Owner, err = parseGRNField(deref(body.Owner), "owner"); err != nil {
		writeError(w, r, err)
		return
	}
	if in.Assignee, err = parseGRNField(deref(body.Assignee), "assignee"); err != nil {
		writeError(w, r, err)
		return
	}
	if in.Attendees, err = parseGRNs(deref(body.Attendees)); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := s.pages.Create(r.Context(), c, org, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, pageToAPI(p))
}

// GetPage implements apigen.ServerInterface.
func (s *Server) GetPage(w http.ResponseWriter, r *http.Request, org apigen.OrgPath, id apigen.PagePath) {
	c, err := s.caller(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	p, err := s.pages.Get(r.Context(), c, org, id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pageToAPI(p))
}

// UpdatePage implements apigen.ServerInterface.
func (s *Server) UpdatePage(w http.ResponseWriter, r *http.Request, org apigen.OrgPath, id apigen.PagePath) {
	c, err := s.caller(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var body apigen.PageUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	in := page.UpdateInput{Title: body.Title, Parent: body.Parent, Position: body.Position, Team: body.Team, Due: body.Due}
	if body.Scope != nil {
		scope := page.Scope(*body.Scope)
		in.Scope = &scope
	}
	if body.Status != nil {
		status := page.Status(*body.Status)
		in.Status = &status
	}
	for _, f := range []struct {
		name string
		from *string
		to   **grn.GRN
	}{{"owner", body.Owner, &in.Owner}, {"assignee", body.Assignee, &in.Assignee}} {
		if f.from == nil {
			continue
		}
		g, err := parseGRNField(*f.from, f.name)
		if err != nil {
			writeError(w, r, err)
			return
		}
		*f.to = &g
	}
	if body.Attendees != nil {
		attendees, err := parseGRNs(*body.Attendees)
		if err != nil {
			writeError(w, r, err)
			return
		}
		in.Attendees = &attendees
	}
	p, err := s.pages.Update(r.Context(), c, org, id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pageToAPI(p))
}

// DeletePage implements apigen.ServerInterface.
func (s *Server) DeletePage(w http.ResponseWriter, r *http.Request, org apigen.OrgPath, id apigen.PagePath) {
	c, err := s.caller(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if _, err := s.pages.Delete(r.Context(), c, org, id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
