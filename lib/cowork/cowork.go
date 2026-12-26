// Package cowork holds the rules of a Cowork page that every keeper of
// one shares: the kinds a property takes and the check of a value of
// each, a page's sheet and its views, the filtering, sorting and
// grouping of a page's children, and the roles a share names
// (ADR-0363). garam-server's platform
// and the desktop app's personal store both apply them, so a view
// answers the same wherever a page is kept.
//
// Everything in Cowork is a page. A page's sheet defines the
// properties of its children beside the built-in ones every page has,
// and a child keeps its values by property ID. A view of a page is a
// table, a board or a calendar of its children, filtered and sorted in
// memory by [Query].
package cowork

import (
	"fmt"
	"strconv"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of a page's sheet and its values.
const (
	// MaxTitleRunes is the longest a page's title is.
	MaxTitleRunes = 100
	// MaxProperties is how many properties a sheet defines, beside the
	// built-in ones.
	MaxProperties = 30
	// MaxNameRunes is the longest a property's, an option's or a
	// view's name is.
	MaxNameRunes = 50
	// MaxOptions is how many options a select property has.
	MaxOptions = 50
	// MaxTextRunes is the longest a text value is.
	MaxTextRunes = 1000
	// MaxPersonRunes is the longest a person's identifier is: a GRN
	// in an organization, a participant ID on a PC.
	MaxPersonRunes = 200
	// MaxPeople is how many people a people value names.
	MaxPeople = 50
	// MaxPageIDRunes is the longest a page ID a relation names is.
	MaxPageIDRunes = 100
	// MaxTemplateBytes is the longest the body a new child starts
	// with is.
	MaxTemplateBytes = 128 << 10
	// MaxViews is how many views a sheet keeps.
	MaxViews = 20
	// MaxConditions is how many conditions a filter joins.
	MaxConditions = 20
	// MaxSortKeys is how many properties a sort orders by.
	MaxSortKeys = 5
	// MaxChildren is how many children a page holds, which bounds what
	// one query opens (ADR-0356 decision 5).
	MaxChildren = 5000
	// PageSize is how many rows a query answers at a time.
	PageSize = 200
)

// The refusals of this package, each with the code a client words.
var (
	ErrTitle = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.title",
		fmt.Sprintf("a title is at most %d characters on one line", MaxTitleRunes),
		map[string]string{"max": strconv.Itoa(MaxTitleRunes)})
	ErrPageKind = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.page_kind",
		"a page is a page, canvas, file or chat_room", nil)
	ErrSheet = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.sheet",
		fmt.Sprintf("a sheet defines at most %d properties, each with an ID of its own, "+
			"a name of 1 to %d characters and a kind it may define; a select has 1 to %d options",
			MaxProperties, MaxNameRunes, MaxOptions), nil)
	ErrKindChanged = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.kind_changed",
		"a property keeps the kind it was defined with", nil)
	ErrProperty = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.property",
		"a value names a property the page has and holds what its kind holds", nil)
	ErrView = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.view",
		"a view is a list, table, board or calendar; a board groups by a status or select "+
			"property and a calendar places by a date property", nil)
	ErrFolder = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.folder",
		"a folder is a page, and not under a file, the skills or the bots' memory", nil)
	// ErrTemplate refuses a page under or moved under a template, and a
	// template made of a page that may not be saved as one (ADR-0436).
	ErrTemplate = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.template",
		"a template holds no pages, and a file page or a page garam keeps is not saved as one", nil)
	// Deprecated: ErrDrawer is [ErrFolder] under its code from before
	// ADR-0439: see [UnderOldName].
	ErrDrawer = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.drawer",
		"a folder is a page, and not under a file, the skills or the bots' memory", nil)
	ErrFilter = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.filter",
		fmt.Sprintf("a filter joins at most %d conditions, each on a property of the page "+
			"with an operator its kind allows and a value it holds", MaxConditions), nil)
	ErrSort = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.sort",
		fmt.Sprintf("a sort orders by at most %d properties a kind can order, each once", MaxSortKeys), nil)
	ErrCursor = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.cursor",
		"the cursor is not one this query answered", nil)
	ErrRole = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.role",
		"a role is view, comment, edit or manage", nil)
	ErrDefaultRole = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.default_role",
		"an organization's default role is view, comment or edit", nil)
)
