package providers_test

import (
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/providers/ao3"
)

// Made-up pages in AO3's layout (no real works are stored in the repository).
const ao3Search = `<ol class="work index group">
<li id="work_111" class="work blurb group work-111 user-1" role="article">
<div class="header module"><h4 class="heading"><a href="/works/111">The Long Road</a> by <a rel="author" href="/users/someone/pseuds/someone">someone</a></h4>
<h5 class="fandoms heading"><span class="landmark">Fandoms:</span><a class="tag" href="/tags/X/works">Sousou no Frieren</a></h5>
<ul class="required-tags"><li><a href="/help/symbols_key"><span class="rating-teen rating" title="Teen And Up Audiences"><span class="text">Teen</span></span></a></li></ul>
<p class="datetime">03 Jan 2024</p></div>
<blockquote class="userstuff summary"><p>A walk &amp; a talk.</p></blockquote>
<dl class="stats"><dd class="words">12,345</dd><dd class="chapters">3/10</dd></dl>
</li>
<li id="work_222" class="work blurb group work-222 user-2" role="article">
<h4 class="heading"><a href="/works/222">Adult One</a></h4><span class="rating-explicit rating" title="Explicit"></span>
<dl class="stats"><dd class="chapters">1/1</dd></dl></li></ol>`

const ao3Work = `<h2 class="title heading">
  The Long Road
</h2>
<h3 class="byline heading"><a rel="author" href="/users/someone/pseuds/someone">someone</a></h3>
<dl class="work meta group">
<dd class="rating tags"><ul class="commas"><li><a class="tag" href="/tags/T/works">Teen And Up Audiences</a></li></ul></dd>
<dd class="fandom tags"><ul class="commas"><li><a class="tag" href="/tags/F/works">Sousou no Frieren</a></li></ul></dd>
<dd class="character tags"><ul class="commas"><li><a class="tag" href="/tags/C/works">Fern</a></li></ul></dd>
<dd class="freeform tags"><ul class="commas"><li><a class="tag" href="/tags/G/works">Road Trip</a></li></ul></dd>
<dd class="stats"><dl class="stats"><dd class="published">2024-01-03</dd><dd class="status">2024-06-01</dd><dd class="words">12,345</dd><dd class="chapters">3/10</dd><dd class="kudos">88</dd></dl></dd>
</dl>
<div class="summary module" role="complementary"><h3 class="heading">Summary:</h3><blockquote class="userstuff"><p>A walk &amp; a talk.</p></blockquote></div>`

func TestAO3Search(t *testing.T) {
	rs := ao3.ParseSearch(ao3Search, false)
	if len(rs) != 1 {
		t.Fatalf("got %d results (the explicit one must be left out without 18+): %+v", len(rs), rs)
	}
	r := rs[0]
	if r.ID != "111" || r.Title != "The Long Road" || r.Creator != "someone" || r.AltTitle != "Sousou no Frieren" || r.Units != 10 || r.Year != 2024 || r.Description != "A walk & a talk." {
		t.Fatalf("%+v", r)
	}
	if len(ao3.ParseSearch(ao3Search, true)) != 2 {
		t.Fatal("with 18+ allowed both works should be listed")
	}
}

func TestAO3Work(t *testing.T) {
	m, err := ao3.ParseWork("111", ao3Work)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != core.Fanfic || m.Title != "The Long Road" || len(m.Creators) != 1 || m.Creators[0].Name != "someone" ||
		m.Description != "A walk & a talk." || m.TotalUnits != 10 || m.AirStatus != "Releasing" || m.Year != 2024 ||
		m.AgeRating != "13+" || len(m.Genres) != 1 || len(m.Tags) != 1 || m.Extra["words"] != "12345" || m.RatingCount != 88 || m.ExtID("ao3") != "111" {
		t.Fatalf("%+v", m)
	}
}
