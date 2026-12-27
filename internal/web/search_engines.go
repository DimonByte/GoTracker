package web

import (
	"net/url"

	"gotracker/internal/core"
)

// The search engine for web searches (Settings → General → Language & region):
// the title menu's search icons, the searches on entries and people, and "The
// web" in the search box. GoTracker only makes the link; the browser opens it.

type searchEngine struct{ Key, Name, URL string }

var searchEngines = []searchEngine{
	{"google", "Google", "https://www.google.com/search?q="},
	{"ddg", "DuckDuckGo", "https://duckduckgo.com/?q="},
	{"bing", "Bing", "https://www.bing.com/search?q="},
	{"brave", "Brave Search", "https://search.brave.com/search?q="},
	{"startpage", "Startpage", "https://www.startpage.com/sp/search?query="},
	{"ecosia", "Ecosia", "https://www.ecosia.org/search?q="},
	{"qwant", "Qwant", "https://www.qwant.com/?q="},
	{"kagi", "Kagi", "https://kagi.com/search?q="},
	{"yahoo", "Yahoo", "https://search.yahoo.com/search?p="},
	{"yandex", "Yandex", "https://yandex.com/search/?text="},
}

// engineOf is the user's engine (Google until they choose).
func engineOf(st core.UserSettings) searchEngine {
	for _, e := range searchEngines {
		if e.Key == st.SearchEngine {
			return e
		}
	}
	return searchEngines[0]
}

// webEngines are the engines offered beside each other: the user's first, then
// Google and DuckDuckGo.
func webEngines(st core.UserSettings) []searchEngine {
	mine := engineOf(st)
	out := []searchEngine{mine}
	for _, e := range searchEngines[:2] {
		if e.Key != mine.Key {
			out = append(out, e)
		}
	}
	return out
}

func webSearchURL(st core.UserSettings, q string) string {
	return engineOf(st).URL + url.QueryEscape(q)
}
