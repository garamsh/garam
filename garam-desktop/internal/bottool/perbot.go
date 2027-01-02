package bottool

import "sync"

// perBot is what garam said of each bot when last asked.
type perBot[T any] struct {
	mu   sync.Mutex
	kept map[string]T
}

func (p *perBot[T]) keep(bot string, had T) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.kept == nil {
		p.kept = map[string]T{}
	}
	p.kept[bot] = had
}

// keepFirst keeps had of a bot that was not asked about meanwhile.
func (p *perBot[T]) keepFirst(bot string, had T) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.kept[bot]; ok {
		return
	}
	if p.kept == nil {
		p.kept = map[string]T{}
	}
	p.kept[bot] = had
}

func (p *perBot[T]) of(bot string) T {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.kept[bot]
}

func (p *perBot[T]) asked(bot string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.kept[bot]
	return ok
}
