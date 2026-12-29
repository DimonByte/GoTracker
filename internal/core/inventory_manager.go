package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// InventoryItem is one physical/digital copy a user owns (several per entry are allowed).
type InventoryItem struct {
	ID          int64    `json:"id"`
	UserID      int64    `json:"user_id"`
	EntryID     int64    `json:"entry_id"`
	Format      string   `json:"format"`    // Blu-ray, Steam, Hardcover...
	Edition     string   `json:"edition"`   // Collector's edition, Steelbook...
	Location    string   `json:"location"`  // shelf, box, drive...
	Price       *float64 `json:"price"`     // what it cost
	Currency    string   `json:"currency"`  // USD, EUR...
	PurchasedAt string   `json:"purchased"` // YYYY-MM-DD
	Store       string   `json:"store"`
	Condition   string   `json:"condition"`
	Quantity    int      `json:"quantity"`
	Notes       string   `json:"notes"`
	LentTo      string   `json:"lent_to,omitempty"` // who has it ("" = here)
	LentAt      string   `json:"lent_at,omitempty"` // YYYY-MM-DD
	DueAt       string   `json:"due_at,omitempty"`  // YYYY-MM-DD, "" = no date agreed
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	Photos      []Attachment
	// joined for the Owned page
	Title string    `json:"title,omitempty"`
	Type  MediaType `json:"type,omitempty"`
	Cover string    `json:"cover,omitempty"`
	// Bare: not a saved copy, an entry marked owned without one (Owned page)
	Bare bool `json:"-"`
}

// CopyKind sorts a copy by its format: "physical" (discs, books, vinyl…),
// "digital" (stores, e-books, files…) or "other" (unknown, or could be either).
func CopyKind(format string) string {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		return "other"
	}
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(f, w) {
				return true
			}
		}
		return false
	}
	switch {
	case f == "itch":
		return "digital"
	case has("digital", "steam", "gog", "epic", "ebook", "e-book", "kindle", "kobo", "audiobook", "audible", "itunes", "apple tv", "download", "stream", "mp3", "flac", "eshop", "e-shop", "store", "game pass", "humble", "itch.io", "local file", "file", "pdf", "epub", "code", "key", "online", "web", "ubisoft", "ea app", "origin", "battle.net", "amazon video", "prime video", "google play", "bandcamp"):
		return "digital"
	case has("xbox", "playstation", "nintendo", "switch", "ps5", "ps4", "ps3", "wii"):
		return "other" // a console name alone: a disc or a download
	case has("blu-ray", "bluray", "blu ray", "uhd", "dvd", "hd dvd", "hardcover", "hardback", "paperback", "softcover", "tankobon", "volume", "vinyl", "lp", "cd", "cassette", "tape", "vhs", "laserdisc", "cartridge", "disc", "disk", "physical", "box", "collector", "steelbook", "print", "magazine", "comic", "board", "card", "figure", "manga"):
		return "physical"
	}
	return "other"
}

// AutoLocalEdition marks the Digital copies GoTracker adds by itself when an
// entry's local files are the whole thing (Settings → Owned copies).
const AutoLocalEdition = "Local files"

// autoCopySQL matches those copies in a query on inventory i.
const autoCopySQL = "i.format='Digital' AND i.edition='" + AutoLocalEdition + "'"

// Auto reports whether the copy was added automatically from local files.
func (it *InventoryItem) Auto() bool {
	return it.Format == "Digital" && it.Edition == AutoLocalEdition
}

// Attachment is an uploaded image (photo of a copy, custom art...).
type Attachment struct {
	ID          int64
	UserID      int64
	EntryID     int64
	InventoryID int64
	File        string
	Caption     string
	Kind        string // photo, cover, backdrop
	CreatedAt   string
}

const invCols = `i.id,i.user_id,i.entry_id,i.format,i.edition,i.location,i.price,i.currency,i.purchased_at,i.store,i.condition,i.quantity,i.notes,i.created_at,i.updated_at,i.lent_to,i.lent_at,i.due_at`

func scanInv(row interface{ Scan(...any) error }, extra ...any) (*InventoryItem, error) {
	it := &InventoryItem{}
	var price sql.NullFloat64
	dest := []any{&it.ID, &it.UserID, &it.EntryID, &it.Format, &it.Edition, &it.Location, &price, &it.Currency, &it.PurchasedAt, &it.Store, &it.Condition, &it.Quantity, &it.Notes, &it.CreatedAt, &it.UpdatedAt, &it.LentTo, &it.LentAt, &it.DueAt}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, err
	}
	if price.Valid {
		v := price.Float64
		it.Price = &v
	}
	it.Location = decField(it.UserID, it.Location)
	it.Store = decField(it.UserID, it.Store)
	it.Notes = decField(it.UserID, it.Notes)
	it.LentTo = decField(it.UserID, it.LentTo)
	return it, nil
}

// Inventory returns the copies owned for an entry.
func (s *Store) Inventory(userID, entryID int64) []*InventoryItem {
	rows, err := s.DB.Query(`SELECT `+invCols+` FROM inventory i WHERE i.user_id=? AND i.entry_id=? ORDER BY i.id`, userID, entryID)
	if err != nil {
		return nil
	}
	var out []*InventoryItem
	for rows.Next() {
		if it, err := scanInv(rows); err == nil {
			out = append(out, it)
		}
	}
	_ = rows.Close()
	for _, it := range out {
		it.Photos = s.Attachments(userID, entryID, it.ID)
	}
	return out
}

// AllInventory lists every copy a user owns (for the Owned page / totals).
func (s *Store) AllInventory(userID int64) []*InventoryItem {
	rows, err := s.DB.Query(`SELECT `+invCols+`, m.title, m.type, CASE WHEN e.custom_cover<>'' THEN '/img/'||e.custom_cover WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END
		FROM inventory i JOIN entries e ON e.id=i.entry_id JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE i.user_id=? ORDER BY m.title COLLATE NOCASE`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*InventoryItem
	for rows.Next() {
		var title, cover string
		var typ MediaType
		it, err := scanInv(rows, &title, &typ, &cover)
		if err != nil {
			continue
		}
		it.Title, it.Type, it.Cover = title, typ, cover
		out = append(out, it)
	}
	return out
}

// InventoryTotals sums prices per currency.
func InventoryTotals(items []*InventoryItem) map[string]float64 {
	out := map[string]float64{}
	for _, it := range items {
		if it.Price != nil {
			q := it.Quantity
			if q <= 0 {
				q = 1
			}
			out[it.Currency] += *it.Price * float64(q)
		}
	}
	return out
}

// SaveInventory creates/updates a copy (location, store and notes are vault-encrypted when enabled).
func (s *Store) SaveInventory(it *InventoryItem) error {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries WHERE id=? AND user_id=?`, it.EntryID, it.UserID).Scan(&n)
	if n == 0 {
		return ErrNotFound
	}
	if it.Quantity <= 0 {
		it.Quantity = 1
	}
	now := Now()
	var price any
	if it.Price != nil {
		price = *it.Price
	}
	loc, store, notes := encField(it.UserID, it.Location), encField(it.UserID, it.Store), encField(it.UserID, it.Notes)
	if it.LentTo == "" {
		it.LentAt, it.DueAt = "", ""
	}
	lent := encField(it.UserID, it.LentTo)
	if it.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO inventory(user_id,entry_id,format,edition,location,price,currency,purchased_at,store,condition,quantity,notes,created_at,updated_at,lent_to,lent_at,due_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, it.UserID, it.EntryID, it.Format, it.Edition, loc, price, it.Currency, it.PurchasedAt, store, it.Condition, it.Quantity, notes, now, now, lent, it.LentAt, it.DueAt)
		if err != nil {
			return err
		}
		it.ID, _ = res.LastInsertId()
		// owning a copy marks the entry owned
		_, _ = s.DB.Exec(`UPDATE entries SET owned=1, owned_format=CASE WHEN owned_format='' THEN ? ELSE owned_format END WHERE id=?`, it.Format, it.EntryID)
		return nil
	}
	_, err := s.DB.Exec(`UPDATE inventory SET format=?,edition=?,location=?,price=?,currency=?,purchased_at=?,store=?,condition=?,quantity=?,notes=?,updated_at=?,lent_to=?,lent_at=?,due_at=? WHERE id=? AND user_id=?`,
		it.Format, it.Edition, loc, price, it.Currency, it.PurchasedAt, store, it.Condition, it.Quantity, notes, now, lent, it.LentAt, it.DueAt, it.ID, it.UserID)
	return err
}

// DeleteInventory removes a copy (and its photos' rows; files are cleaned by image maintenance).
func (s *Store) DeleteInventory(userID, id int64) {
	_, _ = s.DB.Exec(`DELETE FROM inventory WHERE id=? AND user_id=?`, id, userID)
}

// ---------- attachments ----------

// Attachments lists photos for an entry (inventoryID 0 = entry-level photos, -1 = all).
func (s *Store) Attachments(userID, entryID, inventoryID int64) []Attachment {
	q := `SELECT id,user_id,coalesce(entry_id,0),coalesce(inventory_id,0),file,caption,kind,created_at FROM attachments WHERE user_id=? AND entry_id=?`
	args := []any{userID, entryID}
	switch {
	case inventoryID > 0:
		q += ` AND inventory_id=?`
		args = append(args, inventoryID)
	case inventoryID == 0:
		q += ` AND inventory_id IS NULL`
	}
	rows, err := s.DB.Query(q+` ORDER BY id`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.UserID, &a.EntryID, &a.InventoryID, &a.File, &a.Caption, &a.Kind, &a.CreatedAt); err != nil {
			continue
		}
		out = append(out, a)
	}
	return out
}

// AddAttachment stores a reference to an uploaded file.
func (s *Store) AddAttachment(a *Attachment) error {
	var inv any
	if a.InventoryID > 0 {
		inv = a.InventoryID
	}
	res, err := s.DB.Exec(`INSERT INTO attachments(user_id,entry_id,inventory_id,file,caption,kind,created_at) VALUES(?,?,?,?,?,?,?)`,
		a.UserID, a.EntryID, inv, a.File, a.Caption, a.Kind, Now())
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	return nil
}

// DeleteAttachment removes one of the user's attachments and returns its file name.
func (s *Store) DeleteAttachment(userID, id int64) string {
	var f string
	_ = s.DB.QueryRow(`SELECT file FROM attachments WHERE id=? AND user_id=?`, id, userID).Scan(&f)
	_, _ = s.DB.Exec(`DELETE FROM attachments WHERE id=? AND user_id=?`, id, userID)
	return f
}

// ---------- episode ratings ----------

// EpisodeRating is a user's score for one episode.
type EpisodeRating struct {
	Episode int
	Score   *float64
	Note    string
	RatedAt string
}

// EpisodeRatings returns ratings keyed by episode number.
func (s *Store) EpisodeRatings(userID, entryID int64) map[int]EpisodeRating {
	out := map[int]EpisodeRating{}
	rows, err := s.DB.Query(`SELECT episode,score,note,rated_at FROM episode_ratings WHERE user_id=? AND entry_id=?`, userID, entryID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r EpisodeRating
		var sc sql.NullFloat64
		if err := rows.Scan(&r.Episode, &sc, &r.Note, &r.RatedAt); err != nil {
			continue
		}
		if sc.Valid {
			v := sc.Float64
			r.Score = &v
		}
		out[r.Episode] = r
	}
	return out
}

// SetEpisodeRating stores (or clears, when score is nil and note empty) one episode's rating.
func (s *Store) SetEpisodeRating(userID, entryID int64, ep int, score *float64, note string) error {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries WHERE id=? AND user_id=?`, entryID, userID).Scan(&n)
	if n == 0 || ep <= 0 {
		return ErrNotFound
	}
	if score == nil && strings.TrimSpace(note) == "" {
		_, err := s.DB.Exec(`DELETE FROM episode_ratings WHERE entry_id=? AND episode=? AND user_id=?`, entryID, ep, userID)
		return err
	}
	var sc any
	if score != nil {
		sc = *score
	}
	_, err := s.DB.Exec(`INSERT INTO episode_ratings(user_id,entry_id,episode,score,note,rated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(entry_id,episode) DO UPDATE SET score=excluded.score, note=excluded.note, rated_at=excluded.rated_at`, userID, entryID, ep, sc, note, Now())
	return err
}

// ---------- profiles ----------

// GetProfile loads a user's profile.
func (s *Store) GetProfile(userID int64) Profile {
	var raw string
	_ = s.DB.QueryRow(`SELECT profile FROM users WHERE id=?`, userID).Scan(&raw)
	var p Profile
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

// SaveProfile stores a user's profile.
func (s *Store) SaveProfile(userID int64, p Profile) error {
	b, _ := json.Marshal(p)
	_, err := s.DB.Exec(`UPDATE users SET profile=? WHERE id=?`, string(b), userID)
	return err
}

// ---------- bulk editing ----------

// BulkChange describes an edit applied to many entries at once.
type BulkChange struct {
	Status       Status
	CustomStatus *string
	Priority     *int
	Owned        *bool
	Favorite     *bool
	MoveType     MediaType
	AddTag       string
	RemoveTag    string
	AddToList    int64
	Delete       bool
	Score        *float64
}

// BulkApply applies a change to the given entries (all must belong to the user).
func (s *Store) BulkApply(userID int64, ids []int64, ch BulkChange) (int, error) {
	n := 0
	for _, id := range ids {
		if ch.Delete {
			if s.DeleteEntryBy(userID, id, "bulk") == nil {
				n++
			}
			continue
		}
		e, err := s.GetEntry(userID, id)
		if err != nil {
			continue
		}
		if ch.MoveType.Valid() && ch.MoveType != e.Media.Type {
			if err := s.MoveEntryType(userID, e, ch.MoveType); err != nil {
				return n, err
			}
		}
		if ch.Status != "" {
			e.Status = ch.Status
		}
		if ch.CustomStatus != nil {
			e.CustomStatus = *ch.CustomStatus
		}
		if ch.Priority != nil {
			e.Priority = *ch.Priority
		}
		if ch.Owned != nil {
			e.Owned = *ch.Owned
		}
		if ch.Favorite != nil {
			e.Favorite = *ch.Favorite
		}
		if ch.Score != nil {
			if *ch.Score <= 0 {
				e.Score = nil
			} else {
				v := *ch.Score
				e.Score = &v
			}
		}
		if t := strings.TrimSpace(ch.AddTag); t != "" && !IsEncrypted(e.Notes) {
			have := false
			for _, x := range e.Tags {
				have = have || strings.EqualFold(x, t)
			}
			if !have {
				e.Tags = append(e.Tags, t)
			}
		}
		if t := strings.TrimSpace(ch.RemoveTag); t != "" && !IsEncrypted(e.Notes) {
			e.Tags = slices.DeleteFunc(e.Tags, func(x string) bool { return strings.EqualFold(x, t) })
		}
		e.Source = "bulk"
		if err := s.UpdateEntry(e); err != nil {
			return n, err
		}
		if ch.AddToList > 0 {
			_ = s.SetListMembership(userID, ch.AddToList, e.ID, true)
		}
		n++
	}
	return n, nil
}

// MoveEntryType changes an entry's category (e.g. Game → Visual Novel). When other
// users track the same title, the media is copied so their libraries are unaffected.
func (s *Store) MoveEntryType(userID int64, e *Entry, to MediaType) error {
	if !to.Valid() {
		return errors.New("unknown type")
	}
	var others int
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries WHERE media_id=? AND user_id<>?`, e.MediaID, userID).Scan(&others)
	from := e.Media.Type
	if others == 0 {
		if _, err := s.DB.Exec(`UPDATE media SET type=?, updated_at=? WHERE id=?`, to, Now(), e.MediaID); err != nil {
			return err
		}
		e.Media.Type = to
	} else {
		cp := *e.Media
		cp.ID, cp.Type, cp.IDs = 0, to, nil // external ids stay with the original
		if err := s.SaveMedia(&cp); err != nil {
			return err
		}
		if _, err := s.DB.Exec(`UPDATE entries SET media_id=? WHERE id=? AND user_id=?`, cp.ID, e.ID, userID); err != nil {
			return err
		}
		_, _ = s.DB.Exec(`UPDATE activity SET media_id=? WHERE entry_id=?`, cp.ID, e.ID)
		e.MediaID, e.Media = cp.ID, &cp
	}
	s.LogHistory(HistoryEvent{UserID: userID, Action: "update", Field: "type", EntryID: e.ID, MediaID: e.MediaID, Title: e.Media.Title, MediaType: to,
		Old: string(from), New: string(to), Source: "web"})
	return nil
}

// ---------- metadata issues (Metadata manager) ----------

// Issue is something wrong or missing with an entry's metadata.
type Issue struct {
	Entry *Entry
	Kind  string // missing-cover, missing-backdrop, missing-description, missing-rating, missing-runtime, missing-total, no-source, missing-age, missing-year, missing-genres
	Text  string
}

// IssueLabels are the human labels for issue kinds.
// i18n: text
var IssueLabels = map[string]string{
	"missing-cover": "No cover image", "missing-backdrop": "No background image", "missing-description": "No description",
	"missing-rating": "No average rating", "missing-runtime": "No runtime", "missing-total": "Unknown episode/chapter/page count",
	"no-source": "Not linked to any online source", "missing-age": "No age rating", "missing-year": "No release date", "missing-genres": "No genres",
	"no-main-source": "Missing its usual source",
}

// mainSources is the provider a type is normally linked to.
var mainSources = map[MediaType][]string{
	Anime: {"anilist", "mal"}, Manga: {"anilist", "mal", "mangadex", "mangaupdates"}, TV: {"tvmaze", "tmdb", "imdb", "tvdb"},
	Movie: {"imdb", "tmdb"}, Book: {"openlibrary", "googlebooks", "isbn", "hardcover"}, Game: {"steam", "igdb"}, VN: {"vndb"},
	Music: {"musicbrainz", "itunes"}, Podcast: {"podcast"}, BoardGame: {"bgg"}, Comic: {"comicvine", "openlibrary", "googlebooks"},
}

// FindIssues lists metadata problems in a user's library.
// i18n: text
func (s *Store) FindIssues(userID int64, t MediaType) []Issue {
	entries, _, _ := s.ListEntries(EntryFilter{UserID: userID, Type: t, Sort: "title"})
	var out []Issue
	for _, e := range entries {
		m := e.Media
		s.loadIDs(m)
		for _, f := range m.MissingFields() {
			out = append(out, Issue{Entry: e, Kind: "missing-" + f, Text: IssueLabels["missing-"+f]})
		}
		real := 0
		for _, id := range m.IDs {
			if id.Provider != "link" && id.Provider != "calibre" && id.Provider != "psn" && id.Provider != "xbox" {
				real++
			}
		}
		if real == 0 {
			out = append(out, Issue{Entry: e, Kind: "no-source", Text: IssueLabels["no-source"]})
		} else if want := mainSources[m.Type]; len(want) > 0 {
			ok := false
			for _, w := range want {
				if m.ExtID(w) != "" {
					ok = true
				}
			}
			if !ok {
				out = append(out, Issue{Entry: e, Kind: "no-main-source", Text: fmt.Sprintf("Not linked to %s", strings.Join(want, " / "))})
			}
		}
	}
	return out
}

// InvTemplate is a saved preset for adding an owned copy ("Game · Bedroom").
type InvTemplate struct {
	Name      string `json:"name"`
	Format    string `json:"format,omitempty"`
	Edition   string `json:"edition,omitempty"`
	Location  string `json:"location,omitempty"`
	Store     string `json:"store,omitempty"`
	Condition string `json:"condition,omitempty"`
	Currency  string `json:"currency,omitempty"`
}

// InvDefaults are suggested places, offered alongside the user's own.
// i18n: text
var InvDefaults = map[string][]string{
	"location": {"Living room", "Bedroom", "Storage room", "Office", "Bookshelf", "Media shelf", "Garage", "Attic"},
	"store":    {"Amazon", "eBay", "Steam", "GOG", "Epic Games", "PlayStation Store", "Nintendo eShop", "Local shop", "Gift"},
	"edition":  {"Standard", "Collector's", "Limited", "Steelbook", "Deluxe", "Special", "1st print", "Signed"},
}

// InventorySuggestions returns the values a user has typed before (most used
// first) merged with the defaults, for each field.
func (s *Store) InventorySuggestions(userID int64) map[string][]string {
	items := s.AllInventory(userID)
	count := map[string]map[string]int{"location": {}, "store": {}, "edition": {}, "format": {}}
	for _, it := range items {
		for k, v := range map[string]string{"location": it.Location, "store": it.Store, "edition": it.Edition, "format": it.Format} {
			if v = strings.TrimSpace(v); v != "" && !IsEncrypted(v) {
				count[k][v]++
			}
		}
	}
	out := map[string][]string{}
	for k, m := range count {
		seen := map[string]bool{}
		for _, kv := range topN(m, 30) {
			out[k] = append(out[k], kv.Key)
			seen[strings.ToLower(kv.Key)] = true
		}
		for _, d := range InvDefaults[k] {
			if !seen[strings.ToLower(d)] {
				out[k] = append(out[k], d)
			}
		}
	}
	return out
}

// PhysicalEntries: the user's entries with at least one physical copy.
func (s *Store) PhysicalEntries(userID int64) map[int64]bool {
	out := map[int64]bool{}
	rows, err := s.DB.Query(`SELECT entry_id, format FROM inventory WHERE user_id=?`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var f string
		if rows.Scan(&id, &f) == nil && CopyKind(f) == "physical" {
			out[id] = true
		}
	}
	return out
}
