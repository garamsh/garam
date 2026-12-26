package skill

import "context"

// Repository keeps the skills. skill/sqlite is it.
type Repository interface {
	// List answers every skill, the oldest first.
	List(ctx context.Context) ([]Skill, error)
	// Add keeps a new skill with its target.
	Add(ctx context.Context, s Skill) error
	// Update keeps the words, the source and the hash of the skill s is,
	// and leaves its target. None is ErrUnknown.
	Update(ctx context.Context, s Skill) error
	// SetTarget keeps who the skill id reaches. None is ErrUnknown.
	SetTarget(ctx context.Context, id string, t Target) error
	// SetSwitches keeps what of the skill id is turned off. None is
	// ErrUnknown.
	SetSwitches(ctx context.Context, id string, allOff bool, off []string) error
	// Remove forgets the skill id and its target.
	Remove(ctx context.Context, id string) error
	// RemoveBot forgets bot as a chosen and as a turned-off bot of every
	// skill and reference.
	RemoveBot(ctx context.Context, bot string) error
	// References answers every reference, the oldest first.
	References(ctx context.Context) ([]Reference, error)
	// PutReference keeps r and its target in place of any to the same
	// skill.
	PutReference(ctx context.Context, r Reference) error
	// RemoveReference forgets the reference to the skill id of org.
	RemoveReference(ctx context.Context, account, org, id string) error
	// RemoveOrganization forgets account's references to org.
	RemoveOrganization(ctx context.Context, account, org string) error
}
