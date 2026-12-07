package hier

import (
	"fmt"
	"strings"
)

// Kinds is a set of item kinds.
type Kinds uint8

const (
	allKinds  = Kinds(1<<(ItemPin+1) - 1)
	nodeKinds = Kinds(1<<(ItemBlock+1) - 1)
)

// allName is the filter word for every kind.
const allName = "all"

func kindSet(k ItemKind) Kinds { return 1 << k }

func (s Kinds) names() string {
	var out []string
	for k := ItemInstance; k <= ItemPin; k++ {
		if s&kindSet(k) != 0 {
			out = append(out, k.String())
		}
	}
	return strings.Join(out, ", ")
}

// KindsNamed is the set of the kinds named in full, as the settings list them.
func KindsNamed(names []string) (Kinds, error) {
	var out Kinds
next:
	for _, name := range names {
		for k := ItemInstance; k <= ItemPin; k++ {
			if name == k.String() {
				out |= kindSet(k)
				continue next
			}
		}
		return 0, fmt.Errorf("%q is not a kind (want %s)", name, allKinds.names())
	}
	return out, nil
}

// filterWord is the kinds a filter's name may mean: those it starts the name
// of, with allName as one more.
func filterWord(name string) (sets []Kinds, names []string) {
	for k := ItemInstance; k <= ItemPin; k++ {
		if strings.HasPrefix(k.String(), name) {
			sets, names = append(sets, kindSet(k)), append(names, k.String())
		}
	}
	if strings.HasPrefix(allName, name) {
		sets, names = append(sets, allKinds), append(names, allName)
	}
	return sets, names
}

// ParseQuery reads a query as typed: filters, then what to search for. A
// filter is a word at the front, + or - followed by a kind, "all", or the
// start of one: with any + only those kinds are searched, and otherwise all
// but exclude, which is what the settings leave out; each - then takes its
// kind away. The first word that is no filter, and all after it, is searched
// for as written, so patterns keep their + and -.
//
// A filter that could mean more than one kind, or is only its sign so far,
// filters nothing, and bad says so.
func ParseQuery(typed string, exclude Kinds) (q Query, bad string) {
	var plus, minus Kinds
	rest := typed
	for rest != "" && (rest[0] == '+' || rest[0] == '-') {
		word, after, _ := strings.Cut(rest, " ")
		sign, name := word[0], word[1:]
		if name == "" {
			if after != "" {
				break // a lone sign before more text is part of it
			}
			bad = word + ": which kind?"
			rest = ""
			break
		}
		sets, names := filterWord(name)
		if len(sets) == 0 {
			break
		}
		rest = strings.TrimLeft(after, " ")
		switch {
		case len(sets) > 1:
			bad = word + ": " + strings.Join(names, " or ") + "?"
			continue
		case sign == '-':
			minus |= sets[0]
		default:
			plus |= sets[0]
			q.Only = q.Only || sets[0] != allKinds
		}
		q.Filtered = true
	}
	q.Text = rest
	want := allKinds &^ exclude
	if plus != 0 {
		want = plus
	}
	q.Without = allKinds &^ (want &^ minus)
	return q, bad
}

// Wants reports whether the query searches things of kind k.
func (q Query) Wants(k ItemKind) bool { return q.Without&kindSet(k) == 0 }

// WantsNodes reports whether it searches anything the hierarchy shows.
func (q Query) WantsNodes() bool { return q.Without&nodeKinds != nodeKinds }

// Showing says in a few words what the filters leave to be searched, empty
// when that is everything.
func (q Query) Showing() string {
	left := allKinds &^ q.Without
	switch {
	case q.Without == 0:
		return ""
	case left == 0:
		return "no kinds"
	case q.Only:
		return "only " + left.names()
	}
	return "without " + q.Without.names()
}

// NoNodes is why a search of the hierarchy that WantsNodes denies finds
// nothing.
const NoNodes = "the hierarchy holds only instances, interfaces and blocks (space S finds the rest)"
