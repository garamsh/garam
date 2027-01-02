package daemon

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// admitWorksForLocked refuses a Bot that works for another where it may not (interface 12's OBJ-13), and answers
// the identity of the Bot it works for, empty where it works for none. That Bot is given one where it has none
// yet. s.mu is held.
func (s *service) admitWorksForLocked(o *object) (string, error) {
	bot, ok := o.value.(*declaration.Bot)
	if !ok || bot.Spec.WorksFor == nil {
		return "", nil
	}
	refuse := func(why string) (string, error) {
		return "", fmt.Errorf("%w: spec.worksFor: %s", ErrInvalidObject, why)
	}
	named := bot.Spec.WorksFor.Bot
	lead, held := s.objects[v1alpha1.KindBot+"/"+named]
	switch {
	case !held:
		return refuse("the place has no bot " + named)
	case lead.owner != o.owner:
		return refuse(named + " is another owner's")
	case bot.Spec.WorksFor.As == declaration.WorksAsWorker && !sandboxRequired(bot):
		return refuse("a worker requires a sandbox: annotate it " + v1alpha1.SandboxAnnotation)
	}
	of, ok := lead.value.(*declaration.Bot)
	if !ok || of.Spec.WorksFor != nil {
		return refuse(named + " works for another bot itself")
	}
	if isChat(bot) && (s.opts.SharingProvider == "" || s.elsewhereLocked(o) || s.elsewhereLocked(lead)) {
		return refuse("no workspace of this place shares another bot's home")
	}

	uid, err := s.identifyLocked(named, of)
	if was := s.worksFor[o.name]; err == nil && was != "" && was != uid {
		return refuse("its workspaces were made for it to work for another bot")
	}

	return uid, err
}

// elsewhereLocked reports whether the class of the Bot o names a provider that shares no data volume. One whose
// class the place does not declare is judged when its workspace is made. s.mu is held.
func (s *service) elsewhereLocked(o *object) bool {
	bot, ok := o.value.(*declaration.Bot)
	if !ok || len(bot.Spec.Workspaces) == 0 {
		return false
	}
	class, declared := s.classLocked(o.classes[bot.Spec.Workspaces[0].Name])

	return declared && class.Spec.Provider != s.opts.SharingProvider
}

// isChat reports whether the Bot works for another as a chat, which shares that one's home.
func isChat(bot *declaration.Bot) bool {
	return bot.Spec.WorksFor != nil && bot.Spec.WorksFor.As == declaration.WorksAsChat
}

// sharedLocked is the Bot whose home the Bot shares as a chat, and whose isolation and login it goes by. s.mu
// is held.
func (s *service) sharedLocked(bot *declaration.Bot) (*declaration.Bot, bool) {
	if !isChat(bot) {
		return nil, false
	}
	lead, held := s.leadLocked(bot.Name)
	if !held {
		return nil, false
	}

	return s.botLocked(lead)
}

// errWorksForOtherwise is a Bot that works for another under the name, and with the workspaces, of one that did
// not, or the other way round.
var errWorksForOtherwise = errors.New("whether a bot works for another does not change, and the workspaces of this one were made for the other: make another bot")

// errWorksForInFile is a Bot of a declaration file that works for another: it lives by what its maker does
// through the API.
var errWorksForInFile = errors.New("a bot that works for another is made through the API alone")

// worksForAnother reports whether the object is a Bot that works for another.
func worksForAnother(o *object) bool {
	bot, ok := o.value.(*declaration.Bot)

	return ok && bot.Spec.WorksFor != nil
}

// leadLocked is the Bot that the Bot name works for, empty where it works for none, and whether the place still
// holds that one: a Bot made again under its name is another. s.mu is held.
func (s *service) leadLocked(name string) (lead string, held bool) {
	bot, ok := s.botLocked(name)
	if !ok || bot.Spec.WorksFor == nil {
		return "", false
	}
	lead = bot.Spec.WorksFor.Bot
	o, there := s.objects[v1alpha1.KindBot+"/"+lead]
	uid := s.worksFor[name]

	return lead, there && uid != "" && s.botUIDs[lead] == uid && o.owner == s.objects[v1alpha1.KindBot+"/"+name].owner
}

// LeadOf implements Service.
func (s *service) LeadOf(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok || bot.Spec.WorksFor == nil || bot.Spec.WorksFor.As != declaration.WorksAsWorker {
		return "", false
	}
	lead, held := s.leadLocked(name)

	return lead, held
}

// workingForLocked are the Bots that work for the Bot name, in name order. s.mu is held.
func (s *service) workingForLocked(name string) []*object {
	var sides []*object
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		if bot, ok := s.objects[key].value.(*declaration.Bot); ok && bot.Spec.WorksFor != nil && bot.Spec.WorksFor.Bot == name {
			sides = append(sides, s.objects[key])
		}
	}

	return sides
}

// WorkingFor are the Bots that work for the Bot name: the identity each holds, empty for none, by its name.
func (s *service) WorkingFor(name string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sides := map[string]string{}
	for _, o := range s.workingForLocked(name) {
		sides[o.name] = s.botUIDs[o.name]
	}

	return sides
}

// leadOffLocked says why the Bot name does not run for the sake of the Bot it works for, in an Available
// condition's reason and message, both empty where it does. s.mu is held.
func (s *service) leadOffLocked(name string) (reason, message string) {
	lead, held := s.leadLocked(name)
	switch {
	case lead == "":
	case !held:
		return v1alpha1.ReasonStopped, "the place does not hold the bot it works for, " + lead
	case s.pausedLocked(lead):
		return declaration.ReasonPaused, "Someone stopped the bot it works for, " + lead + "."
	case s.stops[lead] == stopDone:
		return v1alpha1.ReasonStopped, "the bot it works for, " + lead + ", is stopped"
	}

	return "", ""
}

// followLocked has the Bots that work for the Bot name go as it goes, once it stopped or runs again: those that
// nothing is to run now have their task in hand cancelled. s.mu is held.
func (s *service) followLocked(name string) {
	for _, o := range s.workingForLocked(name) {
		if s.offLocked(o.name) {
			s.endWorkLocked(o.name)
		}
		s.writeStatus(o)
	}
}

// endWorkLocked has the task in hand of the Bot name, which nothing is to run now, cancelled. s.mu is held.
func (s *service) endWorkLocked(name string) {
	delete(s.reports, name)
	if a := s.activity[name]; a != nil {
		a.cancel(s.clock())
	}
	s.endBegunStepsLocked(name)
}

// followPauseLocked has the Bots that work for the Bot o go as it goes where o pauses it or runs it again. s.mu is
// held.
func (s *service) followPauseLocked(old, o *object) {
	if old == nil {
		return
	}
	was, wasBot := old.value.(*declaration.Bot)
	is, isBot := o.value.(*declaration.Bot)
	if wasBot && isBot && was.Spec.Paused() != is.Spec.Paused() {
		s.followLocked(o.name)
	}
}

// settleSidesLocked removes the Bots that work for one the place no longer holds, and has the others say how
// theirs stands. It reports whether it removed one. s.mu is held.
func (s *service) settleSidesLocked() bool {
	dropped := false
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		o := s.objects[key]
		if !worksForAnother(o) {
			continue
		}
		if !s.orphanedLocked(o.name) {
			if s.offLocked(o.name) && s.activity[o.name].busy() {
				s.endWorkLocked(o.name)
			}
			s.refreshLocked(o)
			continue
		}
		s.log.Info("a bot is deleted with the one it worked for", "bot", o.name)
		delete(s.objects, key)
		s.forgetLocked(o.name)
		s.changed(v1alpha1.ChangeObject, key)
		dropped = true
	}

	return dropped
}

// orphanedLocked reports whether the Bot that the Bot name works for was deleted: no object is of it, or one of
// another identity is. One whose declaration cannot be read now, or is withheld, is not known to be. s.mu is held.
func (s *service) orphanedLocked(name string) bool {
	lead, _ := s.leadLocked(name)
	if _, held := s.objects[v1alpha1.KindBot+"/"+lead]; !held {
		return !s.unread && !s.withheld[lead]
	}
	uid, now := s.worksFor[name], s.botUIDs[lead]

	return uid != "" && now != "" && uid != now
}

// forbiddenLocked names the connectors whose tool calls are forbidden the Bot: those its own declaration lists,
// and those of the Bot it works for. s.mu is held.
func (s *service) forbiddenLocked(bot *declaration.Bot) []string {
	lists := forbiddenIn(bot)
	if lead, held := s.leadLocked(bot.Name); held {
		if of, ok := s.botLocked(lead); ok {
			lists = append(lists, forbiddenIn(of)...)
		}
	}
	slices.Sort(lists)

	return slices.Compact(lists)
}

// forbiddenIn are the connectors that the Bot's own declaration lists as forbidden.
func forbiddenIn(bot *declaration.Bot) []string {
	var forbidden []string
	for _, c := range strings.Split(bot.Annotations[ForbidAnnotation], ",") {
		if c = strings.TrimSpace(c); c != "" {
			forbidden = append(forbidden, c)
		}
	}

	return forbidden
}
