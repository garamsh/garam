package space

import (
	"cmp"
	"slices"
	"strings"
)

// Node is a page as it stands among the others.
type Node struct {
	ID string `json:"id"`
	Place
}

// Arrange answers every page under the parent it is shown under, each
// parent's in their order. Two devices can each move a page under the
// other's, and can delete a parent for good that got a page meanwhile,
// so the places garam keeps need not make a tree. Every device shows the
// same one: a page whose parent is not there stands at the top, and so
// does the one of the smallest ID in a loop.
func Arrange(nodes []Node) []Node {
	parents := make(map[string]string, len(nodes))
	for _, n := range nodes {
		parents[n.ID] = n.Parent
	}
	for id, parent := range parents {
		if _, ok := parents[parent]; !ok {
			parents[id] = ""
		}
	}
	// Each page is walked up from once: 1 on this walk, 2 on one before.
	seen := make(map[string]int, len(nodes))
	for _, n := range nodes {
		var walk []string
		at := n.ID
		for at != "" && seen[at] == 0 {
			seen[at] = 1
			walk = append(walk, at)
			at = parents[at]
		}
		if at != "" && seen[at] == 1 {
			parents[slices.Min(walk[slices.Index(walk, at):])] = ""
		}
		for _, id := range walk {
			seen[id] = 2
		}
	}
	out := slices.Clone(nodes)
	for i := range out {
		out[i].Parent = parents[out[i].ID]
	}
	slices.SortFunc(out, func(a, b Node) int {
		return cmp.Or(cmp.Compare(a.Parent, b.Parent), cmp.Compare(a.At, b.At), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Under are the pages below id, at any depth, in an order [Arrange]
// answered: what goes with it where it is deleted for good. Each is
// deleted over the version this device has, so that one written
// elsewhere since stays, and stands at the top.
func Under(arranged []Node, id string) []string {
	out := []string{}
	for _, n := range arranged {
		if n.Parent == id {
			out = append(append(out, n.ID), Under(arranged, n.ID)...)
		}
	}
	return out
}

const digits = "0123456789abcdefghijklmnopqrstuvwxyz"

// Between is a position after a and before b, compared by their bytes:
// empty for a is the start, and empty for b the end. a comes before b
// where both are set; two pages that got one position on two devices
// are told apart by their IDs, and the lower one is moved first. It
// never ends in the lowest digit, so that one can always be put before
// it.
func Between(a, b string) string {
	if b != "" {
		n := 0
		for n < len(b) && digit(a, n) == digit(b, n) {
			n++
		}
		if n > 0 {
			return b[:n] + Between(a[min(n, len(a)):], b[n:])
		}
	}
	low, high := digit(a, 0), len(digits)
	if b != "" {
		high = digit(b, 0)
	}
	switch {
	case high-low > 1:
		return string(digits[(low+high+1)/2])
	case len(b) > 1:
		return b[:1]
	}
	return string(digits[low]) + Between(a[min(1, len(a)):], "")
}

// digit is the value of the i-th digit of s, the lowest past its end.
func digit(s string, i int) int {
	if i >= len(s) {
		return 0
	}
	return strings.IndexByte(digits, s[i])
}

// Spread are n positions in order with room between them, for siblings
// that had none.
func Spread(n int) []string {
	width := 1
	for room := len(digits); room <= 2*n; room *= len(digits) {
		width++
	}
	total := 1
	for range width {
		total *= len(digits)
	}
	out := make([]string, n)
	for i := range out {
		at := total * (i + 1) / (n + 1)
		p := make([]byte, width)
		for d := width - 1; d >= 0; d-- {
			p[d] = digits[at%len(digits)]
			at /= len(digits)
		}
		// None ends in the lowest digit, as in Between.
		out[i] = strings.TrimRight(string(p), digits[:1])
	}
	return out
}
