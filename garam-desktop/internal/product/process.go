package product

import (
	"context"
	"crypto/rand"
	"slices"
)

func (s *service) AddProcess(ctx context.Context, actor, product string, d ProcessDraft) (Process, error) {
	if err := s.manages(ctx, actor, product); err != nil {
		return Process{}, err
	}
	p, err := s.processDraft(ctx, d)
	if err != nil {
		return Process{}, err
	}
	p.ID, p.Product = rand.Text(), product
	if err := s.repository.AddProcess(ctx, p); err != nil {
		return Process{}, err
	}
	return p, nil
}

func (s *service) ChangeProcess(ctx context.Context, actor, id string, d ProcessDraft) (Process, error) {
	kept, err := s.repository.Process(ctx, id)
	if err != nil {
		return Process{}, err
	}
	if err := s.manages(ctx, actor, kept.Product); err != nil {
		return Process{}, err
	}
	p, err := s.processDraft(ctx, d)
	if err != nil {
		return Process{}, err
	}
	p.ID, p.Product = id, kept.Product
	if err := s.repository.ChangeProcess(ctx, p); err != nil {
		return Process{}, err
	}
	return p, nil
}

func (s *service) RemoveProcess(ctx context.Context, actor, id string) error {
	kept, err := s.repository.Process(ctx, id)
	if err != nil {
		return err
	}
	p, processes, err := s.within(ctx, kept.Product)
	if err != nil {
		return err
	}
	if err := s.allow(ctx, actor, p.Manager); err != nil {
		return err
	}
	if p.Published && len(processes) == 1 {
		return ErrPublished
	}
	return s.repository.RemoveProcess(ctx, id)
}

// manages answers nil where actor may change the product's processes.
func (s *service) manages(ctx context.Context, actor, product string) error {
	p, _, err := s.within(ctx, product)
	if err != nil {
		return err
	}
	return s.allow(ctx, actor, p.Manager)
}

// processDraft answers d as a process is kept, its next processes each
// named once, or why it cannot be. The repository checks that they are
// other processes of its product.
func (s *service) processDraft(ctx context.Context, d ProcessDraft) (Process, error) {
	n, err := name(d.Name)
	if err != nil {
		return Process{}, err
	}
	if err := s.resolves(ctx, d.Owner, ErrOwner); err != nil {
		return Process{}, err
	}
	return Process{Name: n, Owner: d.Owner, Next: once(d.Next)}, nil
}

// once answers ids without repeats, in their order, and non-nil.
func once(ids []string) []string {
	kept := []string{}
	for _, id := range ids {
		if !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	return kept
}
