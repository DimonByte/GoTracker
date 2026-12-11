package imports

import (
	"database/sql"
	"encoding/csv"
	"io"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// The rest of a GoTracker export: plays, times through (rewatches), season
// scores and your comments, each row keyed like activity.csv (type, ids,
// title) so a re-import finds the right title again.

// Extras are the per-title records restored with an entry.
type Extras struct {
	Plays     []ExtraPlay
	Rewatches []core.Rewatch
	Seasons   map[int]float64
	Comments  []core.Comment
}

// ExtraPlay is one play from plays.csv.
type ExtraPlay struct {
	PlayedAt, Source string
	Unit, Cycle      int
}

type extraFile struct {
	name   string
	header []string
	query  string
	row    func(scan func(...any) error) []string
}

// ExportExtrasCSV writes plays.csv, rewatches.csv, season_scores.csv and
// comments.csv into the export zip.
func ExportExtrasCSV(st *core.Store, userID int64, create func(name string) (io.Writer, error)) error {
	files := []extraFile{
		{"plays.csv", []string{"played_at", "unit", "cycle", "source"},
			`SELECT e.media_id, p.played_at, p.unit, p.cycle, p.source FROM plays p JOIN entries e ON e.id=p.entry_id WHERE p.user_id=? ORDER BY p.played_at`,
			func(scan func(...any) error) []string {
				var mid int64
				var at, src string
				var unit, cycle int
				if scan(&mid, &at, &unit, &cycle, &src) != nil {
					return nil
				}
				return []string{strconv.FormatInt(mid, 10), at, strconv.Itoa(unit), strconv.Itoa(cycle), src}
			}},
		{"rewatches.csv", []string{"cycle", "started", "finished", "score", "note"},
			`SELECT e.media_id, r.cycle, r.started, r.finished, r.score, r.note FROM rewatches r JOIN entries e ON e.id=r.entry_id WHERE r.user_id=? ORDER BY r.entry_id, r.cycle`,
			func(scan func(...any) error) []string {
				var mid int64
				var cycle int
				var started, finished, note string
				var sc sql.NullFloat64
				if scan(&mid, &cycle, &started, &finished, &sc, &note) != nil {
					return nil
				}
				score := ""
				if sc.Valid {
					score = strconv.FormatFloat(sc.Float64, 'f', -1, 64)
				}
				return []string{strconv.FormatInt(mid, 10), strconv.Itoa(cycle), started, finished, score, note}
			}},
		{"season_scores.csv", []string{"season", "score", "note", "rated_at"},
			`SELECT e.media_id, s.season, s.score, s.note, s.rated_at FROM season_ratings s JOIN entries e ON e.id=s.entry_id WHERE s.user_id=? ORDER BY s.entry_id, s.season`,
			func(scan func(...any) error) []string {
				var mid int64
				var season int
				var score float64
				var note, at string
				if scan(&mid, &season, &score, &note, &at) != nil {
					return nil
				}
				return []string{strconv.FormatInt(mid, 10), strconv.Itoa(season), strconv.FormatFloat(score, 'f', -1, 64), note, at}
			}},
		{"comments.csv", []string{"season", "episode", "spoiler", "body", "created_at"},
			`SELECT c.media_id, c.season, c.episode, c.spoiler, c.body, c.created_at FROM comments c WHERE c.user_id=? ORDER BY c.id`,
			func(scan func(...any) error) []string {
				var mid int64
				var season, ep int
				var spoiler bool
				var body, at string
				if scan(&mid, &season, &ep, &spoiler, &body, &at) != nil {
					return nil
				}
				return []string{strconv.FormatInt(mid, 10), strconv.Itoa(season), strconv.Itoa(ep), b2s(spoiler), body, at}
			}},
	}
	keys := map[int64][3]string{}
	keyOf := func(mid int64) [3]string {
		if k, ok := keys[mid]; ok {
			return k
		}
		var k [3]string
		if m, err := st.GetMedia(mid); err == nil {
			k = [3]string{string(m.Type), idsString(m.IDs), m.Title}
		}
		keys[mid] = k
		return k
	}
	for _, f := range files {
		rows, err := st.DB.Query(f.query, userID)
		if err != nil {
			return err
		}
		var got [][]string
		for rows.Next() {
			if r := f.row(rows.Scan); r != nil {
				got = append(got, r)
			}
		}
		_ = rows.Close()
		w, err := create(f.name)
		if err != nil {
			return err
		}
		cw := csv.NewWriter(w)
		_ = cw.Write(append([]string{"type", "ids", "title"}, f.header...))
		for _, r := range got {
			mid, _ := strconv.ParseInt(r[0], 10, 64)
			k := keyOf(mid)
			_ = cw.Write(append(k[:], r[1:]...))
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
	}
	return nil
}

// parseExtras reads the four files back, by title key.
func parseExtras(files []File) map[string]*Extras {
	out := map[string]*Extras{}
	get := func(t *CSVTable, r []string) *Extras {
		k := t.Get(r, "type") + "|" + t.Get(r, "ids") + "|" + t.Get(r, "title")
		x := out[k]
		if x == nil {
			x = &Extras{Seasons: map[int]float64{}}
			out[k] = x
		}
		return x
	}
	for _, f := range files {
		name := strings.ToLower(lastPath(f.Name))
		switch name {
		case "plays.csv", "rewatches.csv", "season_scores.csv", "comments.csv":
		default:
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil {
			continue
		}
		for _, r := range t.Rows {
			x := get(t, r)
			switch name {
			case "plays.csv":
				x.Plays = append(x.Plays, ExtraPlay{PlayedAt: t.Get(r, "played_at"), Unit: t.Int(r, "unit"), Cycle: t.Int(r, "cycle"), Source: t.Get(r, "source")})
			case "rewatches.csv":
				rw := core.Rewatch{Cycle: t.Int(r, "cycle"), Started: t.Get(r, "started"), Finished: t.Get(r, "finished"), Note: t.Get(r, "note")}
				if t.Get(r, "score") != "" {
					v := t.Float(r, "score")
					rw.Score = &v
				}
				x.Rewatches = append(x.Rewatches, rw)
			case "season_scores.csv":
				x.Seasons[t.Int(r, "season")] = t.Float(r, "score")
			case "comments.csv":
				x.Comments = append(x.Comments, core.Comment{Season: t.Int(r, "season"), Episode: t.Int(r, "episode"), Spoiler: t.Get(r, "spoiler") == "1",
					Body: t.Get(r, "body"), CreatedAt: t.Get(r, "created_at")})
			}
		}
	}
	return out
}

// applyExtras restores an entry's extras, skipping what is already there.
func applyExtras(st *core.Store, userID, entryID, mediaID int64, x *Extras) {
	if x == nil {
		return
	}
	for _, p := range x.Plays {
		_, _ = st.DB.Exec(`INSERT INTO plays(user_id,entry_id,played_at,unit,cycle,source) SELECT ?,?,?,?,?,?
			WHERE NOT EXISTS (SELECT 1 FROM plays WHERE entry_id=? AND played_at=? AND unit=?)`,
			userID, entryID, p.PlayedAt, p.Unit, max(1, p.Cycle), p.Source, entryID, p.PlayedAt, p.Unit)
	}
	for _, r := range x.Rewatches {
		var sc any
		if r.Score != nil {
			sc = *r.Score
		}
		_, _ = st.DB.Exec(`INSERT INTO rewatches(user_id,entry_id,cycle,started,finished,score,note) SELECT ?,?,?,?,?,?,?
			WHERE NOT EXISTS (SELECT 1 FROM rewatches WHERE entry_id=? AND cycle=?)`,
			userID, entryID, r.Cycle, r.Started, r.Finished, sc, r.Note, entryID, r.Cycle)
	}
	for n, v := range x.Seasons {
		if v >= 0 {
			_ = st.SetSeasonScore(userID, entryID, n, v)
		}
	}
	for _, c := range x.Comments {
		_, _ = st.DB.Exec(`INSERT INTO comments(user_id,media_id,season,episode,body,spoiler,created_at) SELECT ?,?,?,?,?,?,?
			WHERE NOT EXISTS (SELECT 1 FROM comments WHERE user_id=? AND media_id=? AND body=? AND created_at=?)`,
			userID, mediaID, c.Season, c.Episode, c.Body, c.Spoiler, c.CreatedAt, userID, mediaID, c.Body, c.CreatedAt)
	}
}
