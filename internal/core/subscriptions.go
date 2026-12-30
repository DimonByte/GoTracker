package core

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Subscription is a service somebody pays for: what it is for, what it costs
// and when it renews. It belongs to one account.
type Subscription struct {
	ID       int64
	UserID   int64
	Name     string
	Plan     string
	URL      string // the account or profile page there
	For      []MediaType
	Price    *float64
	Currency string
	Every    int    // renews every so many …
	Unit     string // … week, month or year
	Renews   string // one day it renews on (2006-01-02); the later ones follow from it
	Ends     bool   // cancelled: it stops on that day
	Remind   int    // days before, -1 = not at all
	Notes    string
	Rang     string // the renewal that was announced last
}

// SubUnits are how often a subscription can renew.
var SubUnits = []string{"week", "month", "year"}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Next is the day it renews (or ends) next, counted from now; the zero time
// when no day is set, or when it has ended.
func (s *Subscription) Next(now time.Time) time.Time {
	from, err := time.Parse("2006-01-02", s.Renews)
	if err != nil {
		return time.Time{}
	}
	today := dayOf(now)
	if s.Ends {
		if from.Before(today) {
			return time.Time{}
		}
		return from
	}
	every := max(1, s.Every)
	if s.Unit == "week" {
		step := 7 * 24 * time.Hour * time.Duration(every)
		if from.Before(today) {
			n := (today.Sub(from) + step - 1) / step
			from = from.Add(n * step)
		}
		return from
	}
	if s.Unit == "year" {
		every *= 12
	}
	if !from.Before(today) {
		return from
	}
	// counted from the first day each time, so the 31st stays the last day of
	// a month instead of wandering to the 28th
	gone := (today.Year()-from.Year())*12 + int(today.Month()) - int(from.Month())
	for k := max(1, gone/every); ; k++ {
		if d := addMonths(from, k*every); !d.Before(today) {
			return d
		}
	}
}

func addMonths(d time.Time, n int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(d.Day(), last)-1)
}

// Ended says that a cancelled one has run out.
func (s *Subscription) Ended(now time.Time) bool {
	return s.Ends && s.Renews != "" && s.Next(now).IsZero()
}

// Monthly is what it comes to in a month (0 once cancelled: it isn't charged again).
func (s *Subscription) Monthly() float64 {
	if s.Price == nil || s.Ends {
		return 0
	}
	every := float64(max(1, s.Every))
	switch s.Unit {
	case "week":
		return *s.Price * 365.25 / 7 / 12 / every
	case "year":
		return *s.Price / 12 / every
	}
	return *s.Price / every
}

// Has says whether it is for this kind of title (one that names none is for all).
func (s *Subscription) Has(t MediaType) bool {
	for _, x := range s.For {
		if x == t {
			return true
		}
	}
	return len(s.For) == 0
}

const subCols = `id,user_id,name,plan,url,provides,price,currency,every,unit,renews,ends,remind,notes,rang`

func scanSub(row interface{ Scan(...any) error }) (*Subscription, error) {
	s := &Subscription{}
	var price sql.NullFloat64
	var kinds string
	if err := row.Scan(&s.ID, &s.UserID, &s.Name, &s.Plan, &s.URL, &kinds, &price, &s.Currency, &s.Every, &s.Unit, &s.Renews, &s.Ends, &s.Remind, &s.Notes, &s.Rang); err != nil {
		return nil, err
	}
	if price.Valid {
		s.Price = &price.Float64
	}
	for _, k := range strings.Split(kinds, ",") {
		if t := MediaType(k); t.Valid() {
			s.For = append(s.For, t)
		}
	}
	s.URL, s.Notes = decField(s.UserID, s.URL), decField(s.UserID, s.Notes)
	return s, nil
}

// Subscriptions lists somebody's subscriptions, by name.
func (s *Store) Subscriptions(userID int64) []*Subscription {
	rows, err := s.DB.Query(`SELECT `+subCols+` FROM subscriptions WHERE user_id=? ORDER BY lower(name), id LIMIT 500`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*Subscription
	for rows.Next() {
		if x, err := scanSub(rows); err == nil {
			out = append(out, x)
		}
	}
	return out
}

// Subscription is one of somebody's subscriptions.
func (s *Store) Subscription(userID, id int64) (*Subscription, error) {
	x, err := scanSub(s.DB.QueryRow(`SELECT `+subCols+` FROM subscriptions WHERE id=? AND user_id=?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

// SaveSubscription adds a subscription (ID 0) or changes one.
func (s *Store) SaveSubscription(x *Subscription) error {
	x.Name = strings.TrimSpace(x.Name)
	if x.Name == "" {
		return errors.New("give the subscription a name")
	}
	if x.Every < 1 || x.Every > 100 {
		x.Every = 1
	}
	if x.Unit != "week" && x.Unit != "year" {
		x.Unit = "month"
	}
	x.Remind = min(max(x.Remind, -1), 90)
	var price any
	if x.Price != nil {
		price = *x.Price
	}
	kinds := make([]string, len(x.For))
	for i, t := range x.For {
		kinds[i] = string(t)
	}
	args := []any{x.Name, x.Plan, encField(x.UserID, x.URL), strings.Join(kinds, ","), price, x.Currency, x.Every, x.Unit, x.Renews, x.Ends, x.Remind, encField(x.UserID, x.Notes)}
	if x.ID == 0 {
		var n int
		_ = s.DB.QueryRow(`SELECT count(*) FROM subscriptions WHERE user_id=?`, x.UserID).Scan(&n)
		if n >= 500 {
			return errors.New("that's more subscriptions than GoTracker keeps")
		}
		res, err := s.DB.Exec(`INSERT INTO subscriptions(name,plan,url,provides,price,currency,every,unit,renews,ends,remind,notes,user_id,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(args, x.UserID, Now())...)
		if err != nil {
			return err
		}
		x.ID, err = res.LastInsertId()
		return err
	}
	res, err := s.DB.Exec(`UPDATE subscriptions SET name=?,plan=?,url=?,provides=?,price=?,currency=?,every=?,unit=?,renews=?,ends=?,remind=?,notes=? WHERE id=? AND user_id=?`, append(args, x.ID, x.UserID)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSubscription removes one.
func (s *Store) DeleteSubscription(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM subscriptions WHERE id=? AND user_id=?`, id, userID)
	return err
}

// SubscriptionsToAnnounce returns the ones that renew or end within the days
// their owner chose, once for each renewal.
func (s *Store) SubscriptionsToAnnounce(userID int64, now time.Time) []*Subscription {
	var out []*Subscription
	for _, x := range s.Subscriptions(userID) {
		next := x.Next(now)
		if x.Remind < 0 || next.IsZero() || next.Sub(dayOf(now)) > time.Duration(x.Remind)*24*time.Hour {
			continue
		}
		d := next.Format("2006-01-02")
		if x.Rang == d {
			continue
		}
		if _, err := s.DB.Exec(`UPDATE subscriptions SET rang=? WHERE id=? AND user_id=?`, d, x.ID, userID); err == nil {
			out = append(out, x)
		}
	}
	return out
}
