package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Repeats counts data that is in the database more than once. It only counts:
// nothing it finds is shown, because notes and reviews are among it.
type Repeats struct {
	Texts, People, Rows, Titles int   // copies beyond the first
	TextBytes, PeopleBytes      int64 // what those copies take up
}

// longText is the shortest text worth counting; below it a copy costs less
// than pointing to the first one would.
const longText = 200

// FindRepeats reads every table once.
func (s *Store) FindRepeats() (Repeats, error) {
	var r Repeats
	texts, people := map[[32]byte]bool{}, map[[32]byte]bool{}
	seen := func(m map[[32]byte]bool, v string) bool {
		k := sha256.Sum256([]byte(v))
		was := m[k]
		m[k] = true
		return was
	}
	if err := s.EachText(func(v string) {
		if len(v) >= longText && seen(texts, v) {
			r.Texts++
			r.TextBytes += int64(len(v))
		}
	}); err != nil {
		return r, err
	}
	// the same person listed on several titles
	rows, err := s.DB.Query(`SELECT cast_json, staff, creators FROM media`)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var lists [3]string
		if rows.Scan(&lists[0], &lists[1], &lists[2]) != nil {
			continue
		}
		for _, l := range lists {
			var ps []json.RawMessage
			_ = json.Unmarshal([]byte(l), &ps)
			for _, p := range ps {
				if seen(people, string(p)) {
					r.People++
					r.PeopleBytes += int64(len(p))
				}
			}
		}
	}
	_ = rows.Close()
	if r.Rows, err = s.repeatedRows(); err != nil {
		return r, err
	}
	r.Titles, err = s.repeatedTitles()
	return r, err
}

// repeatedRows counts records that say exactly the same as another one, apart
// from the number the database gave them.
func (s *Store) repeatedRows() (int, error) {
	list, err := s.DB.Query(`SELECT m.name, p.name FROM sqlite_master m JOIN pragma_table_info(m.name) p
		WHERE m.type='table' AND m.name NOT LIKE 'sqlite_%' AND NOT (p.name='id' AND p.pk=1) ORDER BY m.name, p.cid`)
	if err != nil {
		return 0, err
	}
	cols, names := map[string][]string{}, []string{}
	for list.Next() {
		var t, c string
		if list.Scan(&t, &c) != nil || strings.ContainsAny(t+c, "\"`[]") {
			continue
		}
		if cols[t] == nil {
			names = append(names, t)
		}
		cols[t] = append(cols[t], `"`+c+`"`)
	}
	_ = list.Close()
	total := 0
	for _, t := range names {
		n := 0
		q := fmt.Sprintf(`SELECT coalesce(sum(n-1),0) FROM (SELECT count(*) n FROM "%s" GROUP BY %s HAVING n>1)`, t, strings.Join(cols[t], ",")) // #nosec G201 -- names read from sqlite_master
		if err := s.DB.QueryRow(q).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// repeatedTitles counts titles that are there twice: the same library, name
// and year, or the same id on a site.
func (s *Store) repeatedTitles() (int, error) {
	twice := map[int64]bool{}
	first := map[string]int64{}
	note := func(k string, id int64) {
		if f, ok := first[k]; !ok {
			first[k] = id
		} else if f != id {
			twice[max(f, id)] = true
		}
	}
	for _, q := range []string{
		`SELECT id, type, title, year FROM media ORDER BY id`,
		`SELECT m.id, m.type||' '||i.provider, i.external_id, -1 FROM media_ids i JOIN media m ON m.id=i.media_id WHERE i.external_id<>'' ORDER BY m.id`,
	} {
		rows, err := s.DB.Query(q)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var id, year int64
			var kind, name string
			if rows.Scan(&id, &kind, &name, &year) != nil {
				continue
			}
			if year >= 0 {
				if name = NormTitle(name); name == "" {
					continue
				}
			}
			note(kind+"\x00"+name+"\x00"+strconv.FormatInt(year, 10), id)
		}
		_ = rows.Close()
	}
	return len(twice), nil
}
