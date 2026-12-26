package document

// CoworkMenu is how one person's Cowork menu of a space stands
// (ADR-0439 decision 10): page IDs and no name. Favorites is absent
// while they have none of their own.
type CoworkMenu struct {
	Order     []string  `json:"order"`
	Collapsed []string  `json:"collapsed"`
	Hidden    []string  `json:"hidden"`
	Favorites *[]string `json:"favorites,omitempty"`
}

// CoworkMenuPatch is a change of a menu: each list it names replaces
// that list whole, and a list it leaves out stays.
type CoworkMenuPatch struct {
	Order     *[]string `json:"order,omitempty"`
	Collapsed *[]string `json:"collapsed,omitempty"`
	Hidden    *[]string `json:"hidden,omitempty"`
	Favorites *[]string `json:"favorites,omitempty"`
}

// Apply is m as p changes it.
func (m CoworkMenu) Apply(p CoworkMenuPatch) CoworkMenu {
	if p.Order != nil {
		m.Order = *p.Order
	}
	if p.Collapsed != nil {
		m.Collapsed = *p.Collapsed
	}
	if p.Hidden != nil {
		m.Hidden = *p.Hidden
	}
	if p.Favorites != nil {
		m.Favorites = p.Favorites
	}
	return m
}

// CoworkMoveEffect is what a move of a page would change, asked before
// it is made (ADR-0439 decision 12). Stamp confirms that change in the
// move. Unknown says the space's server cannot answer.
type CoworkMoveEffect struct {
	ChangesAccess bool   `json:"changesAccess"`
	Stamp         string `json:"stamp,omitempty"`
	Unknown       bool   `json:"unknown,omitempty"`
}
