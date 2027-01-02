package bottool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// The names of the hub's tools.
const (
	SendChat         = hubtool.SendChat
	SendMail         = hubtool.SendMail
	ListInbox        = hubtool.ListInbox
	ReadMail         = hubtool.ReadMail
	ListContacts     = hubtool.ListContacts
	FindContacts     = hubtool.FindContacts
	ListConnectors   = "list_connectors"
	AskForConnector  = "ask_for_connector"
	AskOwner         = "ask_owner"
	ListSecrets      = "list_secrets"
	SendWithSecret   = "send_with_secret"
	ListDocuments    = "list_documents"
	ReadDocument     = "read_document"
	CreateDocument   = "create_document"
	ChangeDocument   = "change_document"
	SuggestChange    = "suggest_change"
	ListSuggestions  = "list_suggestions"
	DecideSuggestion = "decide_suggestion"
	WriteDraft       = "write_draft"
	ReadDraft        = "read_draft"
	DecideDraft      = "decide_draft"
	ListVersions     = "list_versions"
	UndoVersion      = "undo_version"
	ReadCanvas       = "read_canvas"
	ExportCanvasPage = "export_canvas_page"
	ListProducts     = "list_products"
	ReadProduct      = "read_product"
	ListItems        = "list_items"
	ReadItem         = "read_item"
	CreateItem       = "create_item"
	ChangeItem       = "change_item"
	HandOnItem       = "hand_on_item"
	FinishItem       = "finish_item"
	PlaceOrder       = "place_order"
	ListOrders       = "list_orders"
	ReadOrder        = "read_order"
	MakeWait         = "make_wait"
	ListWaits        = "list_waits"
	CancelWait       = "cancel_wait"
)

var tools = slices.Concat(served(hubtool.MessageTools()), served(hubtool.ContactTools()), served(hubtool.SkillTools()), []Tool{
	{
		Name: ListConnectors,
		Description: "List the owner's connectors, the services the hub calls for you, and whether you are given each. " +
			"The tools of a connector you are given are in your list, named its id, " + Separator + " and the tool's name.",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	askTool,
	servedOne(hubtool.FindSkillsTool()),
	applyTool,
}, secretTools[:], documentTools[:], served(hubtool.CoworkTools()), served(hubtool.CommentTools()), served(tasktool.Tools()), waitTools[:], []Tool{workTool})

// workTool is hubtool.NameWork as the hub serves it.
var workTool = Tool{
	Name: hubtool.NameWork, Description: hubtool.WorkTool().Description, Schema: hubtool.WorkTool().Schema,
	Annotations: json.RawMessage(hubtool.WorkAnnotations),
}

func (s *service) Call(ctx context.Context, c Call) Answer {
	if s.inRun != nil {
		named, err := s.inRun(ctx, c.Bot, c.Task)
		if err != nil {
			slog.WarnContext(ctx, "the run of a tool's call was not read", "bot", c.Bot, "task", c.Task, "error", err)
			return failed("The run this task is could not be read, so " + c.Name + " was not called.")
		}
		ctx = named
	}
	// What was read past garam's tools may be anyone's words, so the turn
	// is marked before the call acts (ADR-0506 decision 7).
	if c.GitHubReached {
		if err := s.messages.MarkTurn(ctx, c.Bot, c.Task, message.MarkOutside); err != nil {
			slog.WarnContext(ctx, "a turn that reached GitHub was not marked", "bot", c.Bot, "task", c.Task, "error", err)
			return failed("This turn reached GitHub and could not be marked for it, so " + c.Name + " was not called.")
		}
	}
	if refused, ok := s.unallowed(ctx, c); ok {
		return refused
	}
	c.seen = &seen{anothers: map[string]bool{}}
	answer := s.call(ctx, c)
	// Only a call that was made is a use: a refused or failed one is
	// not shown, and naming the work is no step of it. A use that cannot
	// be kept leaves the answer as it is.
	if c.Task != "" && !answer.Failed && c.Name != hubtool.NameWork {
		if err := s.messages.RecordToolUse(ctx, c.Bot, c.Task, c.Name); err != nil {
			slog.WarnContext(ctx, "the tool use was not kept", "bot", c.Bot, "task", c.Task, "tool", c.Name, "error", err)
		}
	}
	return answer
}

// unallowed answers the refusal of c, and true, where c comes from the
// task of an automation's firing and that automation does not allow
// it. A tool it allows goes on to the checks every call has.
func (s *service) unallowed(ctx context.Context, c Call) (Answer, bool) {
	// Naming the work reaches nothing, so every automation's task may.
	if s.automations == nil || c.Task == "" || c.Name == hubtool.NameWork {
		return Answer{}, false
	}
	allowed, err := s.automations.Permits(ctx, c.Task, c.Name)
	if err != nil {
		slog.WarnContext(ctx, "the automation's allow list was not read", "bot", c.Bot, "task", c.Task, "error", err)
		return failed("This task's automation could not be read, so " + c.Name + " is not allowed."), true
	}
	if !allowed && hubtool.IsAsk(c.Name) {
		allowed = s.allowedToAsk(ctx, c)
	}
	if !allowed && c.Name == hubtool.ListContacts {
		allowed = s.allowedOfBefore(ctx, c)
	}
	if !allowed {
		return failed(hubtool.NotAllowed(c.Name)), true
	}
	return Answer{}, false
}

// listParticipants is what ListContacts was named before ADR-0396, as
// an automation's allow list may still name it.
const listParticipants = "list_participants"

// allowedOfBefore says whether the automation that gave c's task allows
// ListContacts by its old name. A registered bot was never served that
// one, which read nothing of its organization, so its automation does
// not.
func (s *service) allowedOfBefore(ctx context.Context, c Call) bool {
	limited, err := s.isRestricted(ctx, c.Bot)
	if err != nil || limited {
		return false
	}
	allowed, err := s.automations.Permits(ctx, c.Task, listParticipants)
	return err == nil && allowed
}

// boardTools is the tools over the organization's products, the
// Store's orders and its app connections, which only a bot registered
// with an organization is served: it presents a delegated token of its own to
// the platform, which decides what it may (ADR-0275, ADR-0346,
// ADR-0374). A bot of the owner's has none to present.
var boardTools = slices.Concat(productTools[:], orderTools[:], appConnectionTools[:])

// isBoardTool says whether name is one of boardTools.
func isBoardTool(name string) bool {
	return slices.ContainsFunc(boardTools, func(t Tool) bool { return t.Name == name })
}

// restrictedTools answers the tools a restricted bot is served: the
// messaging tools, its organization's contacts and skills, the board's,
// the Cowork's, the task tools, which reach its organization's Cowork,
// and the one that names its work.
func restrictedTools() []Tool {
	list := slices.DeleteFunc(slices.Clone(tools), func(t Tool) bool {
		return !hubtool.Is(t.Name) && !tasktool.Is(t.Name) && t.Name != hubtool.NameWork
	})
	return append(list, append([]Tool{seatAskTool}, boardTools...)...)
}

// isCommentTool says name is a tool for what is said about pages.
func isCommentTool(name string) bool {
	switch name {
	case ListComments, CommentOnPage, ResolveConversation:
		return true
	}
	return false
}

// isRestricted says whether bot is served the messaging tools alone. A
// bot whose standing cannot be read is, and the error says why.
func (s *service) isRestricted(ctx context.Context, bot string) (bool, error) {
	if s.restricted == nil {
		return true, nil
	}
	limited, err := s.restricted(ctx, bot)
	if err != nil {
		return true, fmt.Errorf("tell whether %q is restricted: %w", bot, err)
	}
	return limited, nil
}

// LeftMemoryNote ends what recall answers a bot some of whose earlier
// memory its organization still keeps.
const LeftMemoryNote = "Some of your earlier memory is still kept by your organization and is not listed here: " +
	"you cannot read it. Your owner can."

func (s *service) call(ctx context.Context, c Call) Answer {
	if c.Name == hubtool.NameWork {
		// Either bot may name its work, whatever its standing.
		return s.nameWork(ctx, c)
	}
	if err := s.wokenMay(ctx, c); err != nil {
		return failed(err.Error())
	}
	limited, err := s.isRestricted(ctx, c.Bot)
	if hubtool.IsMessage(c.Name) {
		a := s.callHub(ctx, c, limited, err)
		// list_inbox answers as a cluster's does; a mail is acted on
		// by what read_mail answers of it.
		if limited && c.Name == hubtool.ReadMail {
			return seatNoted(a)
		}
		return a
	}
	if err != nil {
		return failed(fmt.Sprintf("the hub could not tell what %q is served: %v", c.Bot, err))
	}
	_, _, isConnection := connectorTool(c.Name)
	switch {
	case hubtool.IsAsk(c.Name), hubtool.IsFind(c.Name):
		return s.callHub(ctx, c, limited, nil)
	case hubtool.Is(c.Name):
		// Either bot is served the contacts and the Cowork's tools, each
		// its own.
		a := s.callHub(ctx, c, limited, nil)
		if limited && c.Name == hubtool.Recall && !a.Failed && s.leftMemory != nil && s.leftMemory(c.Bot) {
			a.Text += "\n\n" + LeftMemoryNote
		}
		if limited && isCommentTool(c.Name) {
			return seatNoted(a)
		}
		return a
	case tasktool.Is(c.Name):
		a := coworkAnswer(s.callTask(ctx, c, limited))
		if limited {
			return seatNoted(a)
		}
		return a
	case limited && isConnection && s.connections != nil:
		return s.callConnection(ctx, c)
	case limited && c.Name == hubtool.ReadConnectionCall && s.connections != nil:
		return s.readConnectionCall(ctx, c)
	case limited && !isBoardTool(c.Name):
		return failed(fmt.Sprintf("the hub does not serve %q to a bot registered with an organization", c.Name))
	case !limited && isBoardTool(c.Name):
		return failed(fmt.Sprintf("the hub serves %q only to a bot registered with an organization", c.Name))
	}
	// A document is marked before it is written.
	if writesDocument(c.Name) {
		ids, err := documentsOf(c.Arguments, nil)
		if err == nil {
			err = s.left(ctx, c, ids...)
		}
		if err != nil {
			return failed(err.Error())
		}
	}
	var value any
	switch c.Name {
	case ReadPullRequest, ReadIssue, ReadChecks, ReadCIRun, ReadRepository:
		return s.readGitHub(ctx, c)
	case WritePullRequest, WriteIssue, CommentOnGitHub, ReviewPullRequest, ControlCIRun, PushBranch,
		MergePullRequest, ApprovePullRequest, StartWorkflow, PublishRelease:
		return s.writeGitHub(ctx, c)
	case FetchBranches:
		return s.fetchBranches(ctx, c)
	case ListConnectors:
		value, err = s.listConnectors(ctx, c)
	case AskOwner:
		if a, asked := s.askOwnerByCard(ctx, c); asked {
			return a
		}
		return coworkAnswer(s.askOwner(ctx, c))
	case AskForConnector:
		if a, asked := s.askForConnectorByCard(ctx, c); asked {
			return a
		}
		value, err = s.askForConnector(ctx, c)
	case ApplyForSeat:
		value, err = s.applyForSeat(ctx, c)
	case MakeWait:
		value, err = s.makeWait(ctx, c)
	case ListWaits:
		value, err = s.listWaits(ctx, c)
	case CancelWait:
		value, err = s.cancelWait(ctx, c)
	case StartWorker, ListWorkers, ReadWorker, TellWorker, StopWorker, DismissWorker:
		if s.workers == nil {
			return failed(fmt.Sprintf("the hub serves no tool %q", c.Name))
		}
		value, err = s.callWorkers(ctx, c)
	case ListSecrets:
		value, err = s.listSecrets(ctx, c)
	case SendWithSecret:
		value, err = s.sendWithSecret(ctx, c)
	case ListDocuments:
		value, err = s.listDocuments(ctx, c)
	case ReadDocument:
		value, err = s.readDocument(ctx, c)
	case CreateDocument:
		value, err = s.createDocument(ctx, c)
	case ChangeDocument:
		value, err = s.changeDocument(ctx, c)
	case SuggestChange:
		value, err = s.suggestChange(ctx, c)
	case ListSuggestions:
		value, err = s.listSuggestions(ctx, c)
	case DecideSuggestion:
		value, err = s.decideSuggestion(ctx, c)
	case WriteDraft:
		value, err = s.writeDraft(ctx, c)
	case ReadDraft:
		value, err = s.readDraft(ctx, c)
	case DecideDraft:
		value, err = s.decideDraft(ctx, c)
	case ListVersions:
		value, err = s.listVersions(ctx, c)
	case UndoVersion:
		value, err = s.undoVersion(ctx, c)
	case ReadCanvas:
		value, err = s.readCanvas(ctx, c)
	case ExportCanvasPage:
		var a idArguments
		if json.Unmarshal(c.Arguments, &a) == nil {
			if err := s.took(ctx, c, false, a.ID); err != nil {
				return failed(err.Error())
			}
		}
		return s.exportCanvasPage(ctx, c)
	case ListProducts:
		value, err = s.listProducts(ctx, c)
	case ReadProduct:
		value, err = s.readProduct(ctx, c)
	case ListItems:
		value, err = s.listItems(ctx, c)
	case ReadItem:
		value, err = s.readItem(ctx, c)
	case CreateItem:
		value, err = s.createItem(ctx, c)
	case ChangeItem:
		value, err = s.changeItem(ctx, c)
	case HandOnItem:
		value, err = s.handOnItem(ctx, c)
	case FinishItem:
		value, err = s.finishItem(ctx, c)
	case PlaceOrder:
		value, err = s.placeOrder(ctx, c)
	case ListOrders:
		value, err = s.listOrders(ctx, c)
	case ReadOrder:
		value, err = s.readOrder(ctx, c)
	case ListAppConnections:
		value, err = s.listAppConnections(ctx, c)
	default:
		if id, tool, ok := connectorTool(c.Name); ok {
			return s.callConnector(ctx, c, id, tool)
		}
		return failed(fmt.Sprintf("the hub serves no tool %q", c.Name))
	}
	if err != nil {
		return failed(err.Error())
	}
	if err := s.answeredBy(ctx, c, value); err != nil {
		return failed(err.Error())
	}
	if c.Name == ReadDocument || c.Name == ReadDraft || c.Name == ReadItem || c.Name == ReadOrder || c.Name == SendWithSecret {
		// A document's, a copy's or an item's content, and an answer's
		// body, is carried once, so the largest one fits in what the
		// daemon carries (document.MaxContentBytes, secret.MaxBodyBytes).
		return Answer{Text: answered(value).Text}
	}
	return answered(value)
}

// nameWork answers a call of hubtool.NameWork, whose name the hub
// keeps with the work of the task it came from.
func (s *service) nameWork(ctx context.Context, c Call) Answer {
	work, err := hubtool.ReadWork(c.Arguments)
	if err != nil {
		return failed(err.Error())
	}
	if err := s.messages.NameWork(ctx, c.Bot, c.Task, work.Name, work.Done, work.Total); err != nil {
		return failed(err.Error())
	}
	return Answer{Text: "Noted."}
}

// errArguments is a call whose arguments its tool's schema does not
// admit.
var errArguments = tasktool.ErrArguments

// arguments reads c's arguments into into, refusing a member it does
// not name. Absent arguments are none.
func arguments(c Call, into any) error { return tasktool.Decode(c.Arguments, into) }

// answered is value as JSON, with HTML's characters as they are, so a
// document's markup costs no escapes in what the daemon carries.
func answered(value any) Answer {
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return failed("the hub could not write its answer")
	}
	written := bytes.TrimSuffix(data.Bytes(), []byte("\n"))
	return Answer{Text: string(written), Structured: written}
}

// markdown is an answer that is markdown, carried as text alone.
type markdown string

// coworkAnswer is what a Cowork tool's value is answered: markdown as
// text alone, carried once, and anything else as JSON.
func coworkAnswer(value any, err error) Answer {
	if err != nil {
		return failed(err.Error())
	}
	if text, ok := value.(markdown); ok {
		return Answer{Text: string(text)}
	}
	return answered(value)
}

func failed(text string) Answer {
	return Answer{Text: text, Failed: true}
}
