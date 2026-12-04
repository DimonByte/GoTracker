package web

import (
	"sort"
	"strings"

	"gotracker/internal/core"
)

// "Find similar": titles in your libraries that share genres, tags, studios
// or people with one entry, best match first. It's loose on purpose: a title
// only needs a genre or a couple of tags in common to be listed.

// similarScore says how alike b is to a (0 = nothing in common).
func similarScore(a, b *core.Entry) float64 {
	set := func(xs ...[]string) map[string]bool {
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
	shared := func(x, y map[string]bool) int {
		n := 0
		for k := range x {
			if y[k] {
				n++
			}
		}
		return n
	}
	ma, mb := a.Media, b.Media
	score := 2*float64(shared(set(ma.Genres), set(mb.Genres))) +
		float64(shared(set(ma.Tags, a.Tags), set(mb.Tags, b.Tags))) +
		1.5*float64(shared(set(ma.Studios), set(mb.Studios)))
	if score == 0 {
		return 0
	}
	if ma.Type == mb.Type {
		score++
	}
	if ma.Format != "" && strings.EqualFold(ma.Format, mb.Format) {
		score += 0.5
	}
	if ma.Year > 0 && mb.Year > 0 && abs(ma.Year-mb.Year) <= 3 {
		score += 0.5
	}
	return score
}

// similarEntries ranks all by how alike they are to src (at most limit, each
// sharing at least a genre or two tags).
func similarEntries(src *core.Entry, all []*core.Entry, limit int) []*core.Entry {
	type scored struct {
		e *core.Entry
		s float64
	}
	var xs []scored
	for _, e := range all {
		if e.ID == src.ID || e.MediaID == src.MediaID {
			continue
		}
		if sc := similarScore(src, e); sc >= 2 {
			xs = append(xs, scored{e, sc})
		}
	}
	sort.SliceStable(xs, func(i, j int) bool {
		if xs[i].s != xs[j].s {
			return xs[i].s > xs[j].s
		}
		return strings.ToLower(xs[i].e.Media.Title) < strings.ToLower(xs[j].e.Media.Title)
	})
	if limit > 0 && len(xs) > limit {
		xs = xs[:limit]
	}
	out := make([]*core.Entry, len(xs))
	for i, x := range xs {
		out[i] = x.e
	}
	return out
}
