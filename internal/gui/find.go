package gui

import (
	"time"

	"github.com/jfetkotto/sprout/internal/hier"
)

// foundJSON is what a picker lists: the best of what matched, how many did out
// of how many, and for the whole design, how far it has been read.
type foundJSON struct {
	Items []itemJSON `json:"items"`
	// Note says what the query's filters leave, or what is wrong with one.
	Note  string `json:"note,omitempty"`
	Total int    `json:"total"`
	Of    int    `json:"of"`
	// Indexed is the nodes read of Nodes; they are equal once all are, and
	// for a single schematic.
	Indexed int `json:"indexed"`
	Nodes   int `json:"nodes"`
}

// searchJSON is what / and ? find: nodes of the tree, or places in a drawing,
// and why there are none where that needs saying.
type searchJSON[T any] struct {
	Matches []T    `json:"matches"`
	Problem string `json:"problem,omitempty"`
}

// itemJSON is a hier.Item.
type itemJSON struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Where string `json:"where"`
	Node  int    `json:"node"`
	Name  string `json:"name"`
	Of    string `json:"of,omitempty"`
}

const (
	// pickLimit is the most matches the page is sent.
	pickLimit = 200
	// indexStep is how long one request reads the design for. The page asks
	// again until all of it is read.
	indexStep = 150 * time.Millisecond
)

// find is space s: the query among what the schematic of node n, or the gates
// of one of its clouds, shows; false if there is no such cloud.
func (s *schematics) find(n *hier.Node, cloud int, query string, exclude hier.Kinds) (foundJSON, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var items []hier.Item
	if !n.Unresolved {
		sch := n.Schematic()
		if cloud >= 0 {
			if cloud >= len(sch.Cells) || sch.Cells[cloud].Kind != hier.CellLogic {
				return foundJSON{}, false
			}
			sch = sch.Cells[cloud].Logic()
		}
		items = hier.Items(n, sch)
	}
	return ranked(items, query, exclude, 1, 1), true
}

// findAll is space S: the query across the design, reading some more of it
// first. The lock is held only to read, as building schematics is not safe
// alongside other requests; the items already read can be searched without it.
func (s *schematics) findAll(t *hier.Tree, query string, exclude hier.Kinds) foundJSON {
	s.mu.Lock()
	if s.index == nil {
		s.index = hier.NewIndex(t)
	}
	s.index.Step(indexStep)
	items := s.index.Items()
	done, total := s.index.Progress()
	s.mu.Unlock()
	return ranked(items, query, exclude, done, total)
}

func ranked(items []hier.Item, query string, exclude hier.Kinds, indexed, nodes int) foundJSON {
	q, bad := hier.ParseQuery(query, exclude)
	best, total := hier.Rank(items, q, pickLimit)
	out := foundJSON{Items: []itemJSON{}, Note: q.Showing(), Total: total, Of: len(items), Indexed: indexed, Nodes: nodes}
	if bad != "" {
		out.Note = bad
	}
	for _, it := range best {
		out.Items = append(out.Items, itemJSON{
			Kind: it.Kind.String(), Label: it.Label(), Where: it.Where(),
			Node: it.Node.Index, Name: it.Name, Of: it.Of,
		})
	}
	return out
}
