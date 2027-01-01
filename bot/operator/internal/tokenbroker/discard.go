package tokenbroker

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// gatewayKeeps is how long a gateway may use what it holds after it last heard from the broker: it pings
	// after 30 seconds of silence, and drops every token where 10 more bring no answer (sluice's token.proto).
	gatewayKeeps = 40 * time.Second
	// reviewEvery is how often a stream's caller is reviewed again. A stream whose token no longer
	// authenticates ends, and the gateway opens one with the token it holds then.
	reviewEvery = 10 * time.Minute
)

// place is where a token is held: a gateway, by its Pod's uid, and the workspace as the gateway names it.
type place struct {
	gateway, workspace string
}

// holding is what a gateway may hold for a workspace: tokens until expires, and asking that many more.
type holding struct {
	asking  int
	expires time.Time
}

// leaving is a word a gateway has not answered, and when nothing it says is held any more all the same.
type leaving struct {
	number uint64
	until  time.Time
}

// gateway is one that opened a stream: the stream while it is open, and when the last one ended.
type gateway struct {
	open  *discardStream
	ended time.Time
}

// discardStream is one gateway's DiscardTokens stream: the words not yet sent on it.
type discardStream struct {
	words []*tokenv1.DiscardTokensResponse
	// told holds an element while there are words to send.
	told chan struct{}
	// replaced is closed once the gateway opened another.
	replaced chan struct{}
}

func (s *discardStream) tell(number uint64, workspace string) {
	s.words = append(s.words, &tokenv1.DiscardTokensResponse{
		Number: number, Workspace: &tokenv1.Workspace{Id: workspace},
	})
	select {
	case s.told <- struct{}{}:
	default:
	}
}

// discards has the gateways drop the tokens of a run that ended. It is the connector's memory alone: a start
// ends every stream, on which the gateways drop what they hold.
type discards struct {
	now func() time.Time

	mu       sync.Mutex
	last     uint64
	gateways map[string]*gateway
	// held and left are by a bot's uid.
	held map[string]map[place]*holding
	left map[string]map[place]leaving
	// changed is closed, and made anew, as an entry of left goes.
	changed chan struct{}
}

func newDiscards(now func() time.Time) *discards {
	return &discards{now: now, gateways: map[string]*gateway{}, held: map[string]map[place]*holding{},
		left: map[string]map[place]leaving{}, changed: make(chan struct{})}
}

// asking notes that a token of bot's run is asked for at, before the run is read, so a run that ends meanwhile
// has the gateway drop the answer. answered is told when the token given expires, or no time where none was.
func (d *discards) asking(bot string, at place) (answered func(expires time.Time)) {
	if at.gateway == "" || at.workspace == "" {
		return func(time.Time) {}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prune()
	if d.held[bot] == nil {
		d.held[bot] = map[place]*holding{}
	}
	h := d.held[bot][at]
	if h == nil {
		h = &holding{}
		d.held[bot][at] = h
	}
	h.asking++

	return func(expires time.Time) {
		d.mu.Lock()
		defer d.mu.Unlock()
		h.asking--
		if expires.After(h.expires) {
			h.expires = expires
		}
	}
}

// prune drops the holdings that hold nothing now, and the words of what nothing holds any more: a bot that is
// deleted has no next run to wait for them. Its caller holds mu.
func (d *discards) prune() {
	now := d.now()
	for bot, held := range d.held {
		for at, h := range held {
			if h.asking == 0 && !now.Before(h.expires) {
				delete(held, at)
			}
		}
		if len(held) == 0 {
			delete(d.held, bot)
		}
	}
	for bot, left := range d.left {
		for at, l := range left {
			if !now.Before(l.until) {
				d.gone(bot, at)
			}
		}
	}
}

// reaches is whether the gateway of at can be told now to drop what it holds there.
func (d *discards) reaches(at place) bool {
	if at.workspace == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	g := d.gateways[at.gateway]
	return g != nil && g.open != nil
}

// discard tells each gateway that may hold a token of bot to drop it.
func (d *discards) discard(bot string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prune()
	now := d.now()
	for at, h := range d.held[bot] {
		if g := d.gateways[at.gateway]; g != nil {
			d.leave(bot, at, g, h, now)
		}
		// What is being asked for is held once it is answered, and is told of again at the next end.
		h.expires = time.Time{}
	}
	d.prune()
}

// leave has the gateway g drop what h is, and holds bot's next run until it did. Its caller holds mu.
func (d *discards) leave(bot string, at place, g *gateway, h *holding, now time.Time) {
	heard := now
	if g.open == nil {
		heard = g.ended
	}
	until := heard.Add(gatewayKeeps)
	if h.asking == 0 && h.expires.Before(until) {
		until = h.expires
	}
	if !now.Before(until) {
		return
	}
	d.last++
	if d.left[bot] == nil {
		d.left[bot] = map[place]leaving{}
	}
	d.left[bot][at] = leaving{number: d.last, until: until}
	if g.open != nil {
		g.open.tell(d.last, at.workspace)
	}
}

// opened answers the stream a gateway opened, in place of one it had before. What the one before did not
// have answered is asked again. A gateway that no Pod names is told nothing, as reaches answers of it.
func (d *discards) opened(of string) *discardStream {
	s := &discardStream{told: make(chan struct{}, 1), replaced: make(chan struct{})}
	if of == "" {
		return s
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	for name, g := range d.gateways {
		// One gone for so long holds nothing it was given while it had a stream.
		if g.open == nil && now.Sub(g.ended) > gatewayKeeps {
			delete(d.gateways, name)
		}
	}
	if g := d.gateways[of]; g != nil && g.open != nil {
		close(g.open.replaced)
	}
	d.gateways[of] = &gateway{open: s}
	for _, left := range d.left {
		for at, l := range left {
			if at.gateway == of {
				s.tell(l.number, at.workspace)
			}
		}
	}
	return s
}

// closed is the end of a stream opened answered.
func (d *discards) closed(of string, s *discardStream) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if g := d.gateways[of]; g != nil && g.open == s {
		g.open, g.ended = nil, d.now()
	}
}

// take takes the words s has to send.
func (d *discards) take(s *discardStream) []*tokenv1.DiscardTokensResponse {
	d.mu.Lock()
	defer d.mu.Unlock()
	words := s.words
	s.words = nil
	return words
}

// answered is the gateway's answer to the word of number: what it named is dropped.
func (d *discards) answered(of string, number uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for bot, left := range d.left {
		for at, l := range left {
			if at.gateway == of && l.number == number {
				d.gone(bot, at)
				return
			}
		}
	}
}

// gone drops an entry of left, and wakes who waits for it. Its caller holds mu.
func (d *discards) gone(bot string, at place) {
	delete(d.left[bot], at)
	if len(d.left[bot]) == 0 {
		delete(d.left, bot)
	}
	close(d.changed)
	d.changed = make(chan struct{})
}

// wait waits until no gateway holds a token of a run of bot that ended, or until ctx ends, and answers how
// much longer one may.
func (d *discards) wait(ctx context.Context, bot string) time.Duration {
	for {
		still, changed := d.still(bot)
		if still <= 0 {
			return 0
		}
		timer := time.NewTimer(still)
		select {
		case <-changed:
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return still
		}
		timer.Stop()
	}
}

// still is how long a gateway may yet hold a token of an ended run of bot, and what is closed as that changes.
func (d *discards) still(bot string) (time.Duration, <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	var longest time.Duration
	for at, l := range d.left[bot] {
		if !now.Before(l.until) {
			d.gone(bot, at)
			continue
		}
		longest = max(longest, l.until.Sub(now))
	}
	return longest, d.changed
}

// Discard has every gateway that may hold a token of a run of the Bot of uid drop it. It is called once the
// run is no longer what Config.Run answers, so a token asked for after it is not of that run.
func (b *Broker) Discard(uid string) { b.discards.discard(uid) }

// Wait waits until no gateway may send a token of a run of the Bot of uid that ended, or until ctx ends, and
// answers how much longer one may, which is nothing once none does. A gateway that opened no stream is not
// waited for: it was given a run's tokens for runTokenReuseUntold.
func (b *Broker) Wait(ctx context.Context, uid string) time.Duration {
	return b.discards.wait(ctx, uid)
}

// Close ends the streams, whose gateways drop what they hold. It ends no call for a token.
func (b *Broker) Close() { b.closing.Do(func() { close(b.done) }) }

// DiscardTokens holds a gateway's stream, tells it of the workspaces whose run ended, and takes its answers.
// The pings the gateway sends on it are answered by net/http's server, which bounds no client's pings as
// grpc-go's own does.
func (b *Broker) DiscardTokens(stream grpc.BidiStreamingServer[tokenv1.DiscardTokensRequest, tokenv1.DiscardTokensResponse]) error {
	ctx := stream.Context()
	caller, err := b.admit(ctx)
	if err != nil {
		b.cfg.Log.Warn("a gateway's stream is refused: the caller is not admitted", "error", err)
		return errNotAdmitted
	}
	log := b.cfg.Log.With("gateway", caller.Pod)
	if caller.Pod == "" {
		log.Warn("a gateway's token names no Pod, so it is told of no run's end")
	}
	open := b.discards.opened(caller.Pod)
	defer b.discards.closed(caller.Pod, open)
	// The gateway drops what it holds on them, so they do not wait for a first word.
	if err := stream.SendHeader(metadata.MD{}); err != nil {
		return err
	}
	log.Info("a gateway follows the runs' ends")
	ended := make(chan error, 1)
	go func() { ended <- b.takeAnswers(stream, caller.Pod) }()
	again := time.NewTicker(b.cfg.ReviewEvery)
	defer again.Stop()
	for {
		for _, word := range b.discards.take(open) {
			if err := stream.Send(word); err != nil {
				return err
			}
		}
		select {
		case <-open.told:
		case err := <-ended:
			log.Info("a gateway's stream ended", "error", err)
			return err
		case <-open.replaced:
			return status.Error(codes.Aborted, "the gateway opened another stream")
		case <-b.done:
			return status.Error(codes.Unavailable, "the connector is ending")
		case <-again.C:
			if _, err := b.admit(ctx); errors.Is(err, errUnauthenticated) {
				log.Info("a gateway's stream is ended: its token no longer authenticates")
				return errNotAdmitted
			}
		}
	}
}

// takeAnswers takes the answers on stream until it ends.
func (b *Broker) takeAnswers(stream grpc.BidiStreamingServer[tokenv1.DiscardTokensRequest, tokenv1.DiscardTokensResponse], of string) error {
	for {
		answer, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		b.discards.answered(of, answer.GetNumber())
	}
}
