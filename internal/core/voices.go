package core

import (
	"encoding/json"
	"strings"
)

// Voice is one voice actor of a character, in one language. They are kept
// apart from the title (table media_voices) because a popular anime has
// hundreds of them: only the entry page and the people lists read them.
type Voice struct {
	Character string `json:"c"`
	Lang      string `json:"l"` // in English: "Japanese", "English"
	Name      string `json:"n"`
	Native    string `json:"v,omitempty"`
	First     string `json:"f,omitempty"`
	Last      string `json:"s,omitempty"`
	Image     string `json:"i,omitempty"`
	URL       string `json:"u,omitempty"`
}

// SetMediaVoices keeps a title's voice actors. An empty list is kept too: it
// says the site was asked and has none.
func (s *Store) SetMediaVoices(mediaID int64, v []Voice) error {
	if v == nil {
		v = []Voice{}
	}
	_, err := s.DB.Exec(setVoicesSQL, mediaID, js(v))
	return err
}

const setVoicesSQL = `INSERT INTO media_voices(media_id,voices) VALUES(?,?) ON CONFLICT(media_id) DO UPDATE SET voices=excluded.voices`

// MediaVoices is a title's voice actors in every language; asked is false when
// no site has been asked for them yet.
func (s *Store) MediaVoices(mediaID int64) (v []Voice, asked bool) {
	var j string
	if s.DB.QueryRow(`SELECT voices FROM media_voices WHERE media_id=?`, mediaID).Scan(&j) != nil {
		return nil, false
	}
	_ = json.Unmarshal([]byte(j), &v)
	return v, true
}

// UserVoices is the voice actors of every title a user has, by title.
func (s *Store) UserVoices(userID int64) map[int64][]Voice {
	out := map[int64][]Voice{}
	rows, err := s.DB.Query(`SELECT v.media_id, v.voices FROM media_voices v WHERE v.voices<>'[]' AND v.media_id IN (SELECT media_id FROM entries WHERE user_id=?)`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var j string
		if rows.Scan(&id, &j) != nil {
			continue
		}
		var v []Voice
		if json.Unmarshal([]byte(j), &v) == nil {
			out[id] = v
		}
	}
	return out
}

// CharKey compares characters' names between sites: "Luffy (voice)" is Luffy.
func CharKey(name string) string {
	if i := strings.Index(name, " ("); i > 0 {
		name = name[:i]
	}
	return NormTitle(name)
}

// the language titles of a country are made in, and the country whose flag
// stands for a language
var countryLanguage = map[string]string{
	"Japan": "Japanese", "South Korea": "Korean", "China": "Chinese", "Taiwan": "Chinese", "Hong Kong": "Chinese",
	"United States": "English", "United Kingdom": "English", "Canada": "English", "Australia": "English", "New Zealand": "English", "Ireland": "English",
	"France": "French", "Germany": "German", "Austria": "German", "Italy": "Italian", "Spain": "Spanish", "Mexico": "Spanish", "Argentina": "Spanish",
	"Brazil": "Portuguese", "Portugal": "Portuguese", "Poland": "Polish", "Hungary": "Hungarian", "Israel": "Hebrew",
}

var languageCountry = map[string]string{
	"Japanese": "Japan", "Korean": "South Korea", "Chinese": "China", "Mandarin": "China", "Cantonese": "Hong Kong", "English": "United States",
	"French": "France", "German": "Germany", "Italian": "Italy", "Spanish": "Spain", "Portuguese": "Brazil", "Polish": "Poland", "Hungarian": "Hungary",
	"Hebrew": "Israel", "Arabic": "Saudi Arabia", "Russian": "Russia", "Dutch": "Netherlands", "Turkish": "Turkey", "Thai": "Thailand", "Swedish": "Sweden",
	"Danish": "Denmark", "Finnish": "Finland", "Norwegian": "Norway", "Czech": "Czechia", "Indonesian": "Indonesia", "Vietnamese": "Vietnam",
	"Filipino": "Philippines", "Tagalog": "Philippines", "Hindi": "India",
}

// CountryLanguage is the language a title from this country ("JP", "JP, US":
// the first counts) was made in, "" when unknown.
func CountryLanguage(country string) string {
	first, _, _ := strings.Cut(country, ",")
	return countryLanguage[CountryName(first)]
}

// LanguageCountry is the country whose flag stands for a language ("" = none).
func LanguageCountry(lang string) string { return languageCountry[lang] }
