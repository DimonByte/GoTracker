package web

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// "Find similar": titles in your libraries that share genres, tags and
// studios with one entry, best match first. Only your own library is
// searched (nothing is looked up online).
//
// How a title is scored against the one you started from:
//
//   - every genre it shares counts 2 points, every tag (the site's or your
//     own) 1 point, every studio 1.5 points;
//   - those points are multiplied by the feature's place in your priority
//     list: the top one counts double, the last one as normal, and the ones
//     in between in steps; features you switch off count nothing;
//   - +1 for the same library, +0.5 for the same format, +0.5 when released
//     within 3 years of each other (only when something is shared);
//   - a title needs at least the minimum score (2 by default, about one
//     shared genre) to be listed, and titles with an excluded tag, genre or
//     studio, or that you excluded, are left out.

// simFeature is one genre, tag or studio of the entry you started from.
type simFeature struct {
	Kind  string // genre, tag, studio
	Name  string
	On    bool
	Value string // "genre:Drama", as sent back in the form
}

// simOptions narrows "Find similar" (all from the page's form).
type simOptions struct {
	Order       []string        // feature values in priority order (empty = default order)
	Off         map[string]bool // features switched off
	ExcludeTags map[string]bool // lower-case tags / genres / studios that drop a title
	ExcludeIDs  map[int64]bool  // entries left out
	MinScore    float64
	SameType    bool // only the same library
}

// simResult is one match, with what it has in common.
type simResult struct {
	E      *core.Entry
	Score  float64
	Shared []string
}

func parseSimOptions(q url.Values) simOptions {
	o := simOptions{Off: map[string]bool{}, ExcludeTags: map[string]bool{}, ExcludeIDs: map[int64]bool{}, MinScore: 2}
	if v := strings.TrimSpace(q.Get("sp")); v != "" {
		o.Order = strings.Split(v, "\x1f")
	}
	for _, v := range strings.Split(q.Get("soff"), "\x1f") {
		if v != "" {
			o.Off[v] = true
		}
	}
	for _, raw := range q["sx_tag"] {
		for _, v := range strings.Split(raw, ",") {
			if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
				o.ExcludeTags[v] = true
			}
		}
	}
	for _, v := range q["sx_entry"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			o.ExcludeIDs[id] = true
		}
	}
	if v, err := strconv.ParseFloat(q.Get("smin"), 64); err == nil && v >= 0 && v <= 100 {
		o.MinScore = v
	}
	o.SameType = q.Get("stype") == "1"
	return o
}

func lowerSet(xs ...[]string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		for _, v := range x {
			if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
				m[v] = true
			}
		}
	}
	return m
}

// simFeatures lists the source's genres, tags and studios in priority order.
func simFeatures(src *core.Entry, o simOptions) []simFeature {
	var all []simFeature
	seen := map[string]bool{}
	add := func(kind string, xs []string) {
		for _, x := range xs {
			x = strings.TrimSpace(x)
			v := kind + ":" + strings.ToLower(x)
			if x == "" || seen[v] {
				continue
			}
			seen[v] = true
			all = append(all, simFeature{Kind: kind, Name: x, Value: v, On: !o.Off[v]})
		}
	}
	add("genre", src.Media.Genres)
	add("tag", append(append([]string{}, src.Media.Tags...), src.Tags...))
	add("studio", src.Media.Studios)
	if len(o.Order) == 0 {
		return all
	}
	rank := map[string]int{}
	for i, v := range o.Order {
		rank[v] = i + 1
	}
	sort.SliceStable(all, func(i, j int) bool {
		ri, rj := rank[all[i].Value], rank[all[j].Value]
		if ri == 0 {
			ri = 1 << 20
		}
		if rj == 0 {
			rj = 1 << 20
		}
		return ri < rj
	})
	return all
}

// similarScore scores b against the source's features (see the top of the file).
func similarScore(a, b *core.Entry, feats []simFeature) (float64, []string) {
	mb := b.Media
	has := map[string]map[string]bool{"genre": lowerSet(mb.Genres), "tag": lowerSet(mb.Tags, b.Tags), "studio": lowerSet(mb.Studios)}
	base := map[string]float64{"genre": 2, "tag": 1, "studio": 1.5}
	var on []simFeature
	for _, f := range feats {
		if f.On {
			on = append(on, f)
		}
	}
	n := len(on)
	score := 0.0
	var shared []string
	for i, f := range on {
		if !has[f.Kind][strings.ToLower(f.Name)] {
			continue
		}
		mult := 1.0
		if n > 1 {
			mult = 1 + float64(n-1-i)/float64(n-1) // top: ×2 … last: ×1
		}
		score += base[f.Kind] * mult
		shared = append(shared, f.Name)
	}
	if score == 0 {
		return 0, nil
	}
	ma := a.Media
	if ma.Type == mb.Type {
		score++
	}
	if ma.Format != "" && strings.EqualFold(ma.Format, mb.Format) {
		score += 0.5
	}
	if ma.Year > 0 && mb.Year > 0 && abs(ma.Year-mb.Year) <= 3 {
		score += 0.5
	}
	return score, shared
}

// similarEntries ranks all by how alike they are to src (at most limit).
func similarEntries(src *core.Entry, all []*core.Entry, limit int, o simOptions) []simResult {
	feats := simFeatures(src, o)
	var xs []simResult
	for _, e := range all {
		if e.ID == src.ID || e.MediaID == src.MediaID || o.ExcludeIDs[e.ID] || e.Media == nil {
			continue
		}
		if o.SameType && e.Media.Type != src.Media.Type {
			continue
		}
		if len(o.ExcludeTags) > 0 {
			drop := false
			for k := range lowerSet(e.Media.Genres, e.Media.Tags, e.Tags, e.Media.Studios) {
				if o.ExcludeTags[k] {
					drop = true
					break
				}
			}
			if drop {
				continue
			}
		}
		if sc, shared := similarScore(src, e, feats); sc > 0 && sc >= o.MinScore {
			xs = append(xs, simResult{e, sc, shared})
		}
	}
	sort.SliceStable(xs, func(i, j int) bool {
		if xs[i].Score != xs[j].Score {
			return xs[i].Score > xs[j].Score
		}
		return strings.ToLower(xs[i].E.Media.Title) < strings.ToLower(xs[j].E.Media.Title)
	})
	if limit > 0 && len(xs) > limit {
		xs = xs[:limit]
	}
	return xs
}

// simPage is what the "Similar to" panel shows.
type simPage struct {
	Src      *core.Entry
	Features []simFeature
	Opts     simOptions
	Results  []simResult
	ExTags   string    // excluded tags, for the input
	ExList   []simItem // excluded entries, to bring back
	Base     string    // the page's address without the similar options
}

type simItem struct {
	ID    int64
	Title string
}
