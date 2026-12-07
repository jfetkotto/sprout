package hier

import (
	"cmp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// ItemKind is what sort of thing an Item is.
type ItemKind uint8

// The kinds of item a picker finds.
const (
	ItemInstance ItemKind = iota
	ItemInterface
	ItemBlock
	ItemPort
	ItemNet
	ItemRegister
	ItemPin
)

func (k ItemKind) String() string {
	return [...]string{"instance", "interface", "block", "port", "net", "register", "pin"}[k]
}

// IsNode reports whether items of this kind are nodes of the tree.
func (k ItemKind) IsNode() bool { return k <= ItemBlock }

// Item is a named thing of the design. A design has millions, so an item
// holds its names and no full path.
type Item struct {
	Kind ItemKind
	// Node is the node an instance, interface or block is; for anything else,
	// the node whose schematic shows it.
	Node *Node
	// Name is its own name; Of is an instance's or interface's module, and a
	// pin's instance.
	Name, Of string
}

// Label is how the item is named in a list: a pin with its instance.
func (i Item) Label() string {
	if i.Kind == ItemPin {
		return i.Of + "." + i.Name
	}
	return i.Name
}

// Where is the path of what holds the item, empty for a top.
func (i Item) Where() string {
	switch {
	case !i.Kind.IsNode():
		return i.Node.Path
	case i.Node.Parent != nil:
		return i.Node.Parent.Path
	}
	return ""
}

// Path is the item's full hierarchical name.
func (i Item) Path() string {
	if w := i.Where(); w != "" {
		return w + "." + i.Label()
	}
	return i.Label()
}

// ItemKind is the sort of item the node is: an instance, interface or block.
func (n *Node) ItemKind() ItemKind {
	switch {
	case n.Kind == Block:
		return ItemBlock
	case n.DefKind == "interface":
		return ItemInterface
	}
	return ItemInstance
}

func nodeItem(n *Node) Item {
	return Item{Kind: n.ItemKind(), Node: n, Name: n.Name, Of: n.Module}
}

// signals appends the ports, nets, registers and pins of node n's schematic,
// or of the gates of logic in it. Nets the gates made up, whose names start
// with "·", are left out.
func signals(out []Item, n *Node, s *Schematic, name func(string) string) []Item {
	seen := map[string]bool{}
	add := func(k ItemKind, what, of string) {
		out = append(out, Item{Kind: k, Node: n, Name: name(what), Of: name(of)})
	}
	nets := func(ns ...string) {
		for _, net := range ns {
			if net != "" && !seen[net] && !strings.HasPrefix(net, "·") {
				seen[net] = true
				add(ItemNet, net, "")
			}
		}
	}
	for _, p := range s.Ports {
		add(ItemPort, p.Name, "")
		nets(p.NetName())
	}
	for _, c := range s.Cells {
		if c.Kind == CellFlop {
			add(ItemRegister, c.Name, "")
		}
		for _, pins := range [][]Pin{c.In, c.Out} {
			for _, p := range pins {
				if c.Kind == CellInstance && p.Name != "" {
					add(ItemPin, p.Name, c.Name)
				}
				nets(p.Nets...)
			}
		}
	}
	return out
}

// Items lists what the schematic s of node n shows: its instances, blocks,
// ports, nets, registers and pins. s may be the gates of logic in n.
func Items(n *Node, s *Schematic) []Item {
	var out []Item
	for _, c := range s.Cells {
		if c.Node != nil {
			out = append(out, nodeItem(c.Node))
		}
	}
	return signals(out, n, s, func(s string) string { return s })
}

// Index collects the items of a whole design, a node at a time, so that a
// browser can stay responsive while a large one is read. It is not safe for
// concurrent use, as building schematics is not.
type Index struct {
	tree  *Tree
	next  int
	items []Item
	names map[string]string
}

// NewIndex returns an index of t with nothing read yet.
func NewIndex(t *Tree) *Index {
	return &Index{tree: t, names: map[string]string{}}
}

// Step reads nodes for about as long as budget, and reports whether all have
// been read. Schematics built only to be read are not kept.
func (x *Index) Step(budget time.Duration) bool {
	start := time.Now()
	// One copy of each name, which also lets go of the schematic it came from.
	name := func(s string) string {
		if v, ok := x.names[s]; ok {
			return v
		}
		s = strings.Clone(s)
		x.names[s] = s
		return s
	}
	for x.next < len(x.tree.All) {
		n := x.tree.All[x.next]
		x.next++
		x.items = append(x.items, nodeItem(n))
		if !n.Unresolved {
			s := n.sch
			if s == nil {
				s = buildSchematic(n)
			}
			x.items = signals(x.items, n, s, name)
		}
		if time.Since(start) >= budget {
			break
		}
	}
	return x.next >= len(x.tree.All)
}

// Items are those read so far. Later steps add to the end and leave these as
// they are, so they may be searched while the index goes on.
func (x *Index) Items() []Item { return x.items[:len(x.items):len(x.items)] }

// Progress is how many nodes have been read, and how many there are.
func (x *Index) Progress() (done, total int) { return x.next, len(x.tree.All) }

// patternRunes make a picker's query a pattern rather than fuzzy text. A dot
// does not, as paths are full of them.
const patternRunes = `*+?^$|()[]{}\`

type scored struct {
	score, at int
}

func better(a, b scored) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.at, b.at))
}

// Rank finds a picker's query among items of the kinds it wants: the best of
// them, at most limit, and how many matched in all. Plain text matches fuzzily, its letters in
// order but not necessarily together; a query with a patternRunes character
// matches as TextMatcher does, in the order of items. An empty text matches
// everything.
func Rank(items []Item, q Query, limit int) (best []Item, total int) {
	if q.Text == "" && q.Without == 0 {
		return items[:min(limit, len(items))], len(items)
	}
	var score func(Item) (int, bool)
	switch {
	case q.Text == "":
		score = func(Item) (int, bool) { return 0, true }
	case strings.ContainsAny(q.Text, patternRunes):
		score = patternScore(q.Text)
	default:
		score = fuzzyScore(q.Text)
	}
	// A large design takes long enough to be worth every processor.
	parts := runtime.GOMAXPROCS(0)
	if len(items) < 10000 {
		parts = 1
	}
	found := make([][]scored, parts)
	counts := make([]int, parts)
	var wg sync.WaitGroup
	for p := range parts {
		wg.Go(func() {
			var top []scored
			for i := len(items) * p / parts; i < len(items)*(p+1)/parts; i++ {
				if !q.Wants(items[i].Kind) {
					continue
				}
				s, ok := score(items[i])
				if !ok {
					continue
				}
				counts[p]++
				top = append(top, scored{s, i})
				if len(top) >= 4*limit {
					slices.SortFunc(top, better)
					top = top[:limit]
				}
			}
			found[p] = top
		})
	}
	wg.Wait()
	var all []scored
	for p := range parts {
		all = append(all, found[p]...)
		total += counts[p]
	}
	slices.SortFunc(all, better)
	for _, s := range all[:min(limit, len(all))] {
		best = append(best, items[s.at])
	}
	return best, total
}

func patternScore(query string) func(Item) (int, bool) {
	q := Query{Text: query}
	match, byPath := q.Matcher(), q.IsPath()
	return func(it Item) (int, bool) {
		if byPath {
			return 0, match(it.Path())
		}
		return 0, match(it.Label()) || it.Kind.IsNode() && it.Of != "" && match(it.Of)
	}
}

// fuzzyScore ranks a match in the item's own name above one in its module,
// and that above one that needs the full path.
func fuzzyScore(query string) func(Item) (int, bool) {
	fold := foldsCase(query)
	if fold {
		query = strings.ToLower(query)
	}
	return func(it Item) (int, bool) {
		label := it.Label()
		if s, ok := fuzzy(query, label, fold); ok {
			return s + 2000, true
		}
		if it.Kind.IsNode() && it.Of != "" {
			if s, ok := fuzzy(query, it.Of, fold); ok {
				return s + 1000, true
			}
		}
		// Most items fail here, before their path is put together.
		if !subsequence(query, fold, it.Where(), ".", label) {
			return 0, false
		}
		return fuzzy(query, it.Path(), fold)
	}
}

func lower(c byte, fold bool) byte {
	if fold && 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// subsequence reports whether query's bytes appear in order in the parts.
func subsequence(query string, fold bool, parts ...string) bool {
	i := 0
	for _, p := range parts {
		for k := 0; k < len(p) && i < len(query); k++ {
			if lower(p[k], fold) == query[i] {
				i++
			}
		}
	}
	return i == len(query)
}

// fuzzy scores query as a subsequence of text: letters that run together or
// start a word count for more, and gaps and length for less.
func fuzzy(query, text string, fold bool) (int, bool) {
	// The first place the whole query ends, then back from there to the
	// latest place it can start, which is the tightest match.
	i, end := 0, -1
	for k := 0; k < len(text); k++ {
		if lower(text[k], fold) == query[i] {
			if i++; i == len(query) {
				end = k
				break
			}
		}
	}
	if end < 0 {
		return 0, false
	}
	score, last := 0, -1
	i = len(query) - 1
	for k := end; k >= 0 && i >= 0; k-- {
		if lower(text[k], fold) != query[i] {
			score--
			continue
		}
		score += 16
		if last == k+1 {
			score += 12
		}
		if k == 0 || text[k-1] == '_' || text[k-1] == '.' || text[k-1] == '[' {
			score += 10
		}
		last = k
		i--
	}
	return score - len(text), true // the shorter of two alike comes first
}
