package remote

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

const (
	// mostWorks is how many works a view gives (Section 10.4).
	mostWorks = 50
	// stopFor is the longest a work.stop may be taken.
	stopFor = time.Minute
	// lineBytes is how much of a step's title and command a device is
	// given.
	lineBytes = 4096
)

// givenSteps are the steps of a work as a device was given them, under
// the number of the last answer.
type givenSteps struct {
	number int64
	sums   map[string][sha256.Size]byte
}

func milliseconds(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.UnixMilli()
}

func whole(n *int) *int64 {
	if n == nil {
		return nil
	}
	all := int64(*n)
	return &all
}

// work is a work as a device is given it. chat is empty for one that the
// device has no list of.
func (v served) work(of Work, chat string) format.Work {
	return format.Work{
		ID: of.Message, Bot: v.names.Bot[of.Bot], Chat: chat, Name: conceal(of.Name),
		Done: whole(of.Done), Total: whole(of.Total), State: of.State,
		StartedAt: milliseconds(of.StartedAt), EndedAt: milliseconds(of.EndedAt), Steps: int64(of.Steps),
	}
}

// inHand are the works that have not ended and whose message the device
// was told of, the latest first. A work of what stays on this PC is none
// to the device.
func (s *service) inHand(ctx context.Context, h *heard, v served, chats []Conversation) ([]format.Work, error) {
	all, err := v.works(ctx)
	if err != nil {
		return nil, err
	}
	byChat := map[string][]string{}
	for _, one := range all {
		if one.InHand() {
			byChat[one.Chat] = append(byChat[one.Chat], one.Message)
		}
	}
	knows := map[string]bool{}
	for chat, messages := range byChat {
		told, err := s.repository.ToldOf(ctx, h.d.Folder, h.from.ID(), chat, messages)
		if err != nil {
			return nil, err
		}
		for message := range told {
			knows[message] = told[message]
		}
	}
	var works []Work
	for _, one := range all {
		if one.InHand() && knows[one.Message] {
			works = append(works, one)
		}
	}
	slices.SortStableFunc(works, func(a, b Work) int { return cmp.Compare(milliseconds(b.StartedAt), milliseconds(a.StartedAt)) })
	given := make([]format.Work, len(works))
	for i, one := range works {
		chat := ""
		if slices.ContainsFunc(chats, func(c Conversation) bool { return c.Chat == one.Chat }) {
			chat = v.names.Chat[one.Chat]
		}
		given[i] = v.work(one, chat)
	}
	return given, nil
}

// worksOfChat are the works done for messages, by those, and the latest of
// the chat that are in hand and whose message the device was told of.
func (s *service) worksOfChat(ctx context.Context, h *heard, v served, of ChatRef, chat string, messages []string) (map[string]format.Work, []format.Work, error) {
	done, err := v.worksOf(ctx, messages)
	if err != nil {
		return nil, nil, err
	}
	works := make(map[string]format.Work, len(done))
	for _, one := range done {
		if one.Chat == of.ID {
			works[one.Message] = v.work(one, chat)
		}
	}
	all, err := v.works(ctx)
	if err != nil {
		return nil, nil, err
	}
	all = slices.DeleteFunc(all, func(w Work) bool { return w.Chat != of.ID || !w.InHand() })
	ids := make([]string, len(all))
	for i, one := range all {
		ids[i] = one.Message
	}
	knows, err := s.repository.ToldOf(ctx, h.d.Folder, h.from.ID(), of.ID, ids)
	if err != nil {
		return nil, nil, err
	}
	all = slices.DeleteFunc(all, func(w Work) bool { return !knows[w.Message] })
	slices.SortStableFunc(all, func(a, b Work) int { return cmp.Compare(milliseconds(b.StartedAt), milliseconds(a.StartedAt)) })
	var inHand []format.Work
	for _, one := range all[:min(len(all), mostWorks)] {
		inHand = append(inHand, v.work(one, chat))
	}
	return works, inHand, nil
}

// workOf is the chat of a work that the device was told of.
func (s *service) workOf(ctx context.Context, h *heard, message string) (served, ChatRef, error) {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return served{}, ChatRef{}, err
	}
	all, err := v.worksOf(ctx, []string{message})
	if err != nil {
		return served{}, ChatRef{}, err
	}
	if len(all) == 0 {
		return served{}, ChatRef{}, ErrNoBot
	}
	of := ChatRef{ID: all[0].Chat, Bot: all[0].Bot}
	if _, err := s.told(ctx, h, v, of, message); err != nil {
		return served{}, ChatRef{}, err
	}
	return v, of, nil
}

// steps answers the steps of a work of an open chat that changed since
// the answer the device names, or all of them.
func (s *service) steps(ctx context.Context, h *heard, id format.RandomID) error {
	var data format.StepsGetData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	v, of, err := s.workOf(ctx, h, data.Work)
	if err != nil {
		return err
	}
	w := s.watches[watched{folder: h.d.Folder, device: h.from.ID(), chat: of.ID}]
	if w == nil || !s.now().Before(w.until) {
		// A step is given for a chat that is open and at no other time.
		return refusal{format.ReasonUnavailable}
	}
	all, err := v.stepsOf(ctx, of.Bot, data.Work)
	if err != nil {
		return err
	}
	given := w.steps[data.Work]
	if data.After == nil || *data.After != given.number || given.sums == nil {
		given.sums = map[string][sha256.Size]byte{}
	}
	answer := format.StepsData{Work: data.Work, Number: s.rising(), Steps: []format.Step{}}
	sums := map[string][sha256.Size]byte{}
	for _, one := range all {
		var step format.Step
		var sum [sha256.Size]byte
		grown := answer
		for size := textBytes; ; size /= 2 {
			step = stepOf(one, size)
			raw, err := json.Marshal(step)
			if err != nil {
				return err
			}
			if size == textBytes {
				sum = sha256.Sum256(raw)
			}
			grown.Steps = append(slices.Clone(answer.Steps), step)
			if len(answer.Steps) > 0 || size < 64 || fits(grown) {
				break
			}
		}
		if given.sums[one.ID] == sum {
			continue
		}
		if !fits(grown) {
			answer.More = true
			break
		}
		answer = grown
		sums[one.ID] = sum
	}
	for step, sum := range sums {
		given.sums[step] = sum
	}
	given.number = answer.Number
	w.steps[data.Work] = given
	return s.say(ctx, h.d, h.from.ID(), format.SaySteps, &id, answer)
}

// stepOf is a step as a device is given it, with its output cut to size.
func stepOf(of WorkStep, size int) format.Step {
	title, _ := cut(conceal(of.Title), min(size, lineBytes))
	command, _ := cut(conceal(of.Command), min(size, lineBytes))
	text := conceal(of.Output)
	output, all := cut(text, size)
	bytes := int64(of.OutputBytes)
	if !all && bytes == 0 {
		bytes = int64(len(text))
	}
	return format.Step{
		ID: of.ID, Parent: of.Parent, Name: conceal(of.Name), Tool: of.Tool, Kind: of.Kind,
		Title: title, Command: command, State: of.State, Output: output, OutputBytes: bytes,
		ExitCode: whole(of.ExitCode), StartedAt: milliseconds(of.StartedAt), EndedAt: milliseconds(of.EndedAt),
	}
}

// stop asks a bot to stop a work.
func (s *service) stop(ctx context.Context, h *heard, id format.RandomID) error {
	// A stop ends after a minute (Section 10.5).
	if h.head.Until-h.head.At > stopFor.Milliseconds() {
		return refusal{format.ReasonWord}
	}
	var data format.WorkStopData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	v, of, err := s.workOf(ctx, h, data.Work)
	if err != nil {
		return err
	}
	if err := v.stopWork(ctx, of.Bot, data.Work); err != nil {
		return err
	}
	return s.say(ctx, h.d, h.from.ID(), format.SayWorkStopped, &id, format.WorkStopData{Work: data.Work})
}
