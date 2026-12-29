package web

import (
	"fmt"
	"html/template"
	"math"
	"sort"

	"gotracker/internal/core"
)

// The media distribution chart on the Statistics page: a donut of how many
// entries each library has (or, inside one library, each format).
//
// Colours are categorical and fixed in order; at most seven slices get their
// own colour and the rest are folded into "Other" (grey), so no colour is
// ever generated or repeated. Each slice keeps the colour of its library's
// position, not its rank, so filtering doesn't repaint the others.

var pieColors = []string{"#4e9be6", "#e8a33d", "#3db38a", "#d66ba8", "#9b7be0", "#d9c84a", "#e06b5a"}

const pieOther = "#8a8f99"

type pieIn struct {
	Label, Icon, Href string
	N                 int
	order             int // position used for the colour (library order)
}

type pieSlice struct {
	Label, Icon, Href, Color string
	N                        int
	Pct                      float64
	Path                     template.HTML // the slice's SVG path (numbers only)
}

type pieChart struct {
	Title  string
	Total  int
	Slices []pieSlice
}

// buildPie turns counts into donut slices (largest first).
// i18n: text
func buildPie(title string, in []pieIn) *pieChart {
	total := 0
	var items []pieIn
	for _, it := range in {
		if it.N > 0 {
			items = append(items, it)
			total += it.N
		}
	}
	if len(items) < 2 || total == 0 {
		return nil // one slice says nothing a number wouldn't
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].N > items[j].N })
	var other pieIn
	if len(items) > len(pieColors) {
		for _, it := range items[len(pieColors)-1:] {
			other.N += it.N
		}
		items = items[:len(pieColors)-1]
		other.Label, other.Icon = "Other", "layers"
	}
	// colours by library order, not by size
	byOrder := make([]int, len(items))
	for i := range items {
		byOrder[i] = i
	}
	sort.SliceStable(byOrder, func(a, b int) bool { return items[byOrder[a]].order < items[byOrder[b]].order })
	color := make([]string, len(items))
	for c, i := range byOrder {
		color[i] = pieColors[c]
	}
	if other.N > 0 {
		items = append(items, other)
		color = append(color, pieOther)
	}
	pc := &pieChart{Title: title, Total: total}
	a := -math.Pi / 2 // start at the top
	for i, it := range items {
		frac := float64(it.N) / float64(total)
		a1 := a + frac*2*math.Pi
		pc.Slices = append(pc.Slices, pieSlice{Label: it.Label, Icon: it.Icon, Href: it.Href, Color: color[i], N: it.N,
			Pct: math.Round(frac*1000) / 10, Path: template.HTML(donutPath(a, a1))}) // #nosec G203 -- only numbers formatted by donutPath
		a = a1
	}
	return pc
}

// donutPath draws a ring segment between two angles (radius 80 outside, 52
// inside, centred at 100,100).
func donutPath(a0, a1 float64) string {
	const cx, cy, ro, ri = 100.0, 100.0, 80.0, 52.0
	if a1-a0 >= 2*math.Pi-1e-6 {
		a1 = a0 + 2*math.Pi - 1e-4
	}
	large := 0
	if a1-a0 > math.Pi {
		large = 1
	}
	p := func(r, a float64) (float64, float64) { return cx + r*math.Cos(a), cy + r*math.Sin(a) }
	x0, y0 := p(ro, a0)
	x1, y1 := p(ro, a1)
	x2, y2 := p(ri, a1)
	x3, y3 := p(ri, a0)
	return fmt.Sprintf("M%.2f %.2fA%.0f %.0f 0 %d 1 %.2f %.2fL%.2f %.2fA%.0f %.0f 0 %d 0 %.2f %.2fZ", x0, y0, ro, ro, large, x1, y1, x2, y2, ri, ri, large, x3, y3)
}

// statsPie is the distribution chart for the Statistics page.
// i18n: text
func statsPie(st *core.Stats, t core.MediaType) *pieChart {
	if t == "" {
		order := map[core.MediaType]int{}
		for i, ti := range core.AllTypes() {
			order[ti.Key] = i
		}
		var in []pieIn
		for _, ts := range st.ByType {
			info := ts.Type.Info()
			in = append(in, pieIn{Label: info.Name, Icon: info.Icon, Href: "/stats?type=" + string(ts.Type), N: ts.Count, order: order[ts.Type]})
		}
		return buildPie("Media distribution", in)
	}
	var in []pieIn
	for i, kv := range st.ByFormat {
		in = append(in, pieIn{Label: kv.Key, Icon: t.Info().Icon, N: kv.Value, order: i})
	}
	return buildPie("Formats", in)
}
