package daemon

import (
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// activity is a Bot's tasks as its host tells them (ACT-1, TASK-4). It is held in memory alone
// (ACT-6).
type activity struct {
	// currentID is the identifier of the task in hand, empty where there is none.
	currentID string
	current   v1alpha1.CurrentTask
	// currentMessage is the identifier of the message the task in hand handles, as its host reports it
	// (interface 9's TASK-1), empty where it named none.
	currentMessage string
	// finished is newest first (ACT-2).
	finished []v1alpha1.FinishedTask
	// ended holds when each task ended, by its identifier, so its later reports change nothing.
	ended map[string]time.Time
	// items are the items of the Bot's tasks, newest started first (ACT-9), each with the task it is
	// of.
	items []item
}

// item is one item of a task, as its host reports it (interface 9's ITEM-4).
type item struct {
	task string
	v1alpha1.WorkItem
}

// view is the activity as the local API answers it (ACT-2). A nil activity holds nothing.
func (a *activity) view(oldest time.Time) v1alpha1.Activity {
	view := v1alpha1.Activity{Finished: []v1alpha1.FinishedTask{}}
	if a == nil {
		return view
	}
	if a.currentID != "" {
		current := a.current
		view.Current = &current
	}
	// A read may come before the next tick drops what is past its time (ACT-5, ACT-12).
	for _, task := range a.finished {
		if !task.FinishedAt.Before(oldest) {
			view.Finished = append(view.Finished, task)
		}
	}
	for _, it := range a.items {
		if it.EndedAt == nil || !it.EndedAt.Before(oldest) {
			copied := it.WorkItem
			copied.Steps = slices.Clone(it.Steps)
			view.Items = append(view.Items, copied)
		}
	}
	return view
}

func (a *activity) busy() bool { return a != nil && a.currentID != "" }

// message is the identifier of the message the task in hand handles, empty where there is no task in
// hand or its host named none (interface 12's CALL-2).
func (a *activity) message() string {
	if !a.busy() {
		return ""
	}
	return a.currentMessage
}

// finish records a task as ended, keeping the newest v1alpha1.MaxFinished (ACT-5).
func (a *activity) finish(id, summary, outcome string, links []v1alpha1.Link, at time.Time) {
	a.ended[id] = at
	// Prepended, so of two tasks that finished in one second the later recorded stays first.
	a.finished = slices.Insert(a.finished, 0,
		v1alpha1.FinishedTask{Summary: summary, FinishedAt: at, Outcome: outcome, Links: links})
	// A report may name a time before one already recorded.
	slices.SortStableFunc(a.finished, func(x, y v1alpha1.FinishedTask) int { return y.FinishedAt.Compare(x.FinishedAt) })
	a.finished = a.finished[:min(len(a.finished), v1alpha1.MaxFinished)]
	a.endItems(id, at)
	if id == a.currentID {
		a.currentID, a.current, a.currentMessage = "", v1alpha1.CurrentTask{}, ""
	}
}

// endItems records every item of the task id still running as cancelled (ACT-11).
func (a *activity) endItems(id string, at time.Time) {
	for i := range a.items {
		if a.items[i].task == id && a.items[i].EndedAt == nil {
			a.items[i].State, a.items[i].EndedAt = v1alpha1.OutcomeCancelled, &at
		}
	}
}

// takeItem records one report of an item of the task task, and reports whether it changed anything
// (ITEM-4).
func (a *activity) takeItem(task, id string, it hosting.Item, at time.Time) bool {
	i := slices.IndexFunc(a.items, func(held item) bool { return held.ID == id })
	switch {
	case !a.busy() || a.currentID != task:
		return false
	case i >= 0 && a.items[i].EndedAt != nil:
		return false
	case i < 0 && it.Outcome != "":
		// An item whose start was not taken ends at once.
		a.addItem(item{task: task, WorkItem: v1alpha1.WorkItem{ID: id, StartedAt: at}})
		i = 0
	case i < 0:
		a.addItem(item{task: task, WorkItem: v1alpha1.WorkItem{ID: id, State: v1alpha1.ItemRunning, StartedAt: at}})
		i = 0
	}
	held := &a.items[i]
	held.Summary, held.Steps = it.Summary, slices.Clone(it.Steps)
	if it.Outcome != "" {
		held.State, held.EndedAt = it.Outcome, &at
	}
	return true
}

// addItem puts a new item first, and keeps the newest v1alpha1.MaxItems, dropping the oldest ended
// item first (ACT-12).
func (a *activity) addItem(it item) {
	a.items = slices.Insert(a.items, 0, it)
	for len(a.items) > v1alpha1.MaxItems {
		last := len(a.items) - 1
		for i := last; i >= 0; i-- {
			if a.items[i].EndedAt != nil {
				last = i
				break
			}
		}
		a.items = slices.Delete(a.items, last, last+1)
	}
}

// cancel records the task in hand, if there is one, as cancelled, and reports whether there was one
// (ACT-4, TASK-5).
func (a *activity) cancel(at time.Time) bool {
	if !a.busy() {
		return false
	}
	a.finish(a.currentID, a.current.Summary, v1alpha1.OutcomeCancelled, nil, at)
	return true
}

// take records one report of a task, and reports whether it changed anything (TASK-4).
func (a *activity) take(id string, t hosting.Task, at time.Time) bool {
	if _, ended := a.ended[id]; ended {
		return false
	}
	switch {
	case t.Outcome != "":
		a.finish(id, t.Summary, t.Outcome, t.Links, at)
	case a.currentID == id:
		return false
	default:
		a.cancel(at)
		a.currentID, a.current, a.currentMessage = id, v1alpha1.CurrentTask{Summary: t.Summary, StartedAt: at}, t.Message
	}
	return true
}

// age drops what finished before oldest, and reports whether the answered activity changed (ACT-5).
func (a *activity) age(oldest time.Time) bool {
	for id, at := range a.ended {
		if at.Before(oldest) {
			delete(a.ended, id)
		}
	}
	held, items := len(a.finished), len(a.items)
	a.finished = slices.DeleteFunc(a.finished, func(t v1alpha1.FinishedTask) bool { return t.FinishedAt.Before(oldest) })
	a.items = slices.DeleteFunc(a.items, func(it item) bool { return it.EndedAt != nil && it.EndedAt.Before(oldest) })
	return len(a.finished) != held || len(a.items) != items
}
