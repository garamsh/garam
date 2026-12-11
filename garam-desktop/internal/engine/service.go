package engine

// Service answers the catalog as this PC has it.
type Service interface {
	// List answers every engine, in the catalog's order, each with
	// whether it is installed.
	List() []Engine
}

type service struct {
	finder Finder
}

// NewService returns the Service that asks finder for each engine's
// command.
func NewService(finder Finder) Service {
	return &service{finder: finder}
}

func (s *service) List() []Engine {
	all := make([]Engine, 0, len(catalog))
	for _, e := range catalog {
		e = clone(e)
		e.Installed = s.finder.Find(e.Command)
		all = append(all, e)
	}
	return all
}
