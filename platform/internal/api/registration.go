package api

import (
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	apigen "github.com/garamsh/garam/platform/api"
	"github.com/garamsh/garam/platform/internal/org"
	"github.com/garamsh/garam/platform/internal/registration"
)

// WithRegistrations gives the server the store of the personal bots
// desktops register with organizations, and their mail (ADR-0251). A
// server without it answers those routes unavailable.
func (s *Server) WithRegistrations(store registration.Store) *Server {
	s.registrations = store
	return s
}

// registrationCall is what a route of a desktop's own registration
// reads before it acts: the signed-in person, who must be a member of
// the organization when one is named, and the store. The organization
// decides nothing about a bot its member registers (ADR-0249), so
// membership is all that is asked.
func (s *Server) registrationCall(r *http.Request, orgSlug *apigen.Org) (*caller, error) {
	if s.registrations == nil {
		return nil, errorx.New(errorx.KindUnavailable, "registered bots are not configured")
	}
	u, err := s.currentUser(r)
	if err != nil {
		return nil, err
	}
	if orgSlug == nil {
		return &caller{user: u}, nil
	}
	return s.callerIn(r, orgGRN(*orgSlug), u)
}

// RegisterDesktopBots replaces what the member's desktop has registered
// in the organization.
func (s *Server) RegisterDesktopBots(w http.ResponseWriter, r *http.Request, desktop apigen.Desktop, orgSlug apigen.Org) {
	c, err := s.registrationCall(r, &orgSlug)
	if err != nil {
		writeError(w, err)
		return
	}
	var req apigen.RegisterDesktopBots
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	entries := make([]registration.Entry, 0, len(req.Bots))
	for _, b := range req.Bots {
		kind := registration.KindRegistered
		if b.Representative {
			kind = registration.KindRepresentative
		}
		entries = append(entries, registration.Entry{LocalID: b.Id, Name: b.Name, Kind: kind})
	}
	if err := firstError(registration.ValidateDesktop(desktop), registration.ValidateEntries(entries)); err != nil {
		writeError(w, err)
		return
	}
	bots, err := s.registrations.Replace(r.Context(), c.org, c.user.GRN, desktop, entries)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, registeredBotsToAPI(bots))
}

// EndDesktopRegistration removes every bot the member's desktop
// registered in the organization.
func (s *Server) EndDesktopRegistration(w http.ResponseWriter, r *http.Request, desktop apigen.Desktop, orgSlug apigen.Org) {
	c, err := s.registrationCall(r, &orgSlug)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := registration.ValidateDesktop(desktop); err != nil {
		writeError(w, err)
		return
	}
	if err := s.registrations.End(r.Context(), c.org, c.user.GRN, desktop); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// ListRegisteredBots answers the organization's registered bots with
// their owners.
func (s *Server) ListRegisteredBots(w http.ResponseWriter, r *http.Request, orgSlug apigen.Org) {
	if s.registrations == nil {
		writeError(w, errorx.New(errorx.KindUnavailable, "registered bots are not configured"))
		return
	}
	u, err := s.currentUser(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.authorize(r, orgGRN(orgSlug), u, org.ActionBotRead); err != nil {
		writeError(w, err)
		return
	}
	bots, err := s.registrations.ListByOrg(r.Context(), orgGRN(orgSlug))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, registeredBotsToAPI(bots))
}

// SendRegisteredBotMail stores mail from a member for a registered bot
// of the organization. It wakes nothing: the owner's desktop takes it.
func (s *Server) SendRegisteredBotMail(w http.ResponseWriter, r *http.Request, orgSlug apigen.Org, bot apigen.RegisteredBotSlug) {
	if s.registrations == nil {
		writeError(w, errorx.New(errorx.KindUnavailable, "registered bots are not configured"))
		return
	}
	u, err := s.currentUser(r)
	if err != nil {
		writeError(w, err)
		return
	}
	target := registration.NewBotGRN(orgGRN(orgSlug), bot)
	if err := s.authorizeOn(r, orgGRN(orgSlug), target, u, org.ActionBotRead); err != nil {
		writeError(w, err)
		return
	}
	var req apigen.BotMailBody
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := registration.ValidateBody(req.Body); err != nil {
		writeError(w, err)
		return
	}
	// A bot another organization registered is not found here, though
	// the GRN names this one: the store reads the row, not the name.
	held, err := s.registrations.Get(r.Context(), target)
	if err != nil {
		writeError(w, err)
		return
	}
	if held.Organization != orgGRN(orgSlug) {
		writeError(w, registration.ErrBotNotFound)
		return
	}
	m, err := s.registrations.Send(r.Context(), target, u.GRN, req.Body)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mailToAPI(m))
}

// ListDesktopMail answers the mail waiting for the person's desktop.
func (s *Server) ListDesktopMail(w http.ResponseWriter, r *http.Request, desktop apigen.Desktop) {
	c, err := s.registrationCall(r, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := registration.ValidateDesktop(desktop); err != nil {
		writeError(w, err)
		return
	}
	mail, err := s.registrations.Waiting(r.Context(), c.user.GRN, desktop, registration.MaxMail)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mailListToAPI(mail))
}

// TakeDesktopMail marks mail taken by the person's desktop.
func (s *Server) TakeDesktopMail(w http.ResponseWriter, r *http.Request, desktop apigen.Desktop, id apigen.Mail) {
	c, err := s.registrationCall(r, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := registration.ValidateDesktop(desktop); err != nil {
		writeError(w, err)
		return
	}
	if err := s.registrations.Take(r.Context(), c.user.GRN, desktop, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// ReplyToDesktopMail stores the desktop's answer for the member who
// wrote the mail.
func (s *Server) ReplyToDesktopMail(w http.ResponseWriter, r *http.Request, desktop apigen.Desktop, id apigen.Mail) {
	c, err := s.registrationCall(r, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	var req apigen.BotMailBody
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := firstError(registration.ValidateDesktop(desktop), registration.ValidateBody(req.Body)); err != nil {
		writeError(w, err)
		return
	}
	m, err := s.registrations.Reply(r.Context(), c.user.GRN, desktop, id, req.Body)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mailToAPI(m))
}

// ListMyBotReplies answers the replies registered bots sent the person.
func (s *Server) ListMyBotReplies(w http.ResponseWriter, r *http.Request, params apigen.ListMyBotRepliesParams) {
	c, err := s.registrationCall(r, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	before := time.Now().UTC().Add(time.Minute)
	if params.Before != nil {
		before = *params.Before
	}
	mail, err := s.registrations.Replies(r.Context(), c.user.GRN, before, registration.MaxMail)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mailListToAPI(mail))
}

func registeredBotsToAPI(bots []registration.Bot) apigen.RegisteredBotList {
	out := apigen.RegisteredBotList{Bots: make([]apigen.RegisteredBot, 0, len(bots))}
	for _, b := range bots {
		item := apigen.RegisteredBot{
			Grn: b.GRN.String(), Name: b.Name, Representative: b.Kind == registration.KindRepresentative,
			RegisteredAt: b.RegisteredAt,
		}
		item.Owner.Grn, item.Owner.Name = b.Owner.String(), b.OwnerName
		out.Bots = append(out.Bots, item)
	}
	return out
}

func mailToAPI(m registration.Mail) apigen.BotMail {
	out := apigen.BotMail{
		Id: m.ID, Bot: m.Bot.String(), Person: m.Person.String(), Direction: apigen.BotMailDirection(m.Direction),
		Body: m.Body, CreatedAt: m.CreatedAt,
	}
	if m.InReplyTo != "" {
		out.InReplyTo = &m.InReplyTo
	}
	return out
}

func mailListToAPI(mail []registration.Mail) apigen.BotMailList {
	out := apigen.BotMailList{Mail: make([]apigen.BotMail, 0, len(mail))}
	for _, m := range mail {
		out.Mail = append(out.Mail, mailToAPI(m))
	}
	return out
}

// firstError is the first of errs that is not nil.
func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
