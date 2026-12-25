package cal

import (
	"slices"
	"strings"
	"time"
)

// Change replaces or cancels one start of a series.
type Change struct {
	Cancel  bool   `json:"cancel,omitempty"`
	Start   string `json:"start,omitempty"`
	Zone    string `json:"zone,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	Days    int    `json:"days,omitempty"`
	Title   string `json:"title,omitempty"`
	Place   string `json:"place,omitempty"`
	Notes   string `json:"notes,omitempty"`
}

// Event is one entry, possibly repeating. Start is local time in Zone.
type Event struct {
	ID      int64             `json:"id"`
	Rev     int64             `json:"rev"`
	Gone    bool              `json:"gone,omitempty"`
	UID     string            `json:"uid"`
	Title   string            `json:"title"`
	Place   string            `json:"place"`
	Notes   string            `json:"notes"`
	Zone    string            `json:"zone"`
	Start   string            `json:"start"`
	Minutes int               `json:"minutes"`
	Days    int               `json:"days"` // more than 0 for entries without a time
	Rule    string            `json:"rule"`
	Ex      map[string]Change `json:"ex,omitempty"`
	Free    bool              `json:"free"`    // does not take time
	Private bool              `json:"private"` // colleagues see only that the time is taken
	Colour  string            `json:"colour"`
	Remind  int               `json:"remind"` // minutes before, -1 follows the person's setting
	Source  string            `json:"source"`
	Travel  int               `json:"travel"` // minutes on the road before and after
}

// Clone returns an independent copy.
func (e Event) Clone() Event {
	ex := map[string]Change{}
	for k, v := range e.Ex {
		ex[k] = v
	}
	e.Ex = ex
	return e
}

// AllDay reports whether the entry covers whole days.
func (e Event) AllDay() bool { return e.Days > 0 }

// Occ is one start of an event.
type Occ struct {
	Event               Event
	Key                 string // the start that the rule gave, also after a move
	Start, End          time.Time
	Title, Place, Notes string
	Zone                string
	Minutes, Days       int
	Local               string
	Moved               bool
}

// Taken is the time of a start with its travel.
func (o Occ) Taken() Span {
	t := time.Duration(o.Event.Travel) * time.Minute
	return Span{o.Start.Add(-t), o.End.Add(t)}
}

// Parse reads a local time as a UTC value.
func Parse(s string) (time.Time, bool) {
	t, err := time.Parse(Local, s)
	return t, err == nil && t.Year() >= 1900 && t.Year() <= 2200
}

// Zone loads a time zone and falls back to UTC.
func Zone(name string) *time.Location {
	if l, err := time.LoadLocation(name); err == nil && name != "" && name != "Local" {
		return l
	}
	return time.UTC
}

// ValidZone reports whether a time zone is known.
func ValidZone(name string) bool {
	_, err := time.LoadLocation(name)
	return err == nil && name != "" && name != "Local"
}

// At turns a local time into a moment. When clocks go forward, a missing time moves
// forward with them. When they go back, the first of the two is used.
func At(local time.Time, loc *time.Location) (t time.Time, missing, twice bool) {
	w := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, time.UTC)
	_, before := w.Add(-26 * time.Hour).In(loc).Zone()
	_, after := w.Add(26 * time.Hour).In(loc).Zone()
	a, b := w.Add(-time.Duration(before)*time.Second).In(loc), w.Add(-time.Duration(after)*time.Second).In(loc)
	same := func(x time.Time) bool { return x.Format("2006-01-02T15:04:05") == w.Format("2006-01-02T15:04:05") }
	switch {
	case same(a) && same(b) && !a.Equal(b):
		if b.Before(a) {
			a = b
		}
		return a, false, true
	case same(a):
		return a, false, false
	case same(b):
		return b, false, false
	}
	return a, true, false
}

// Wall writes a moment as local time in UTC form.
func Wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
}

// Zones returns the time zone in which a person spends a date.
type Zones func(date time.Time) *time.Location

// Fixed is the same zone every day.
func Fixed(l *time.Location) Zones { return func(time.Time) *time.Location { return l } }

// Midnight is the first moment of a date.
func Midnight(date time.Time, z Zones) time.Time {
	t, _, _ := At(time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC), z(date))
	return t
}

func (e Event) occ(key string, view Zones) Occ {
	o := Occ{Event: e, Key: key, Title: e.Title, Place: e.Place, Notes: e.Notes, Zone: e.Zone, Minutes: e.Minutes, Days: e.Days, Local: key}
	if c, ok := e.Ex[key]; ok && !c.Cancel {
		o.Title, o.Place, o.Notes, o.Minutes, o.Days, o.Local, o.Moved = c.Title, c.Place, c.Notes, c.Minutes, c.Days, c.Start, true
		if c.Zone != "" {
			o.Zone = c.Zone
		}
	}
	w, _ := Parse(o.Local)
	if o.Days > 0 {
		o.Start, o.End = Midnight(w, view), Midnight(w.AddDate(0, 0, o.Days), view)
		return o
	}
	o.Start, _, _ = At(w, Zone(o.Zone))
	o.End = o.Start.Add(time.Duration(o.Minutes) * time.Minute)
	return o
}

// Find returns one start of an event by its key.
func (e Event) Find(key string, view Zones) (Occ, bool) {
	w, ok := Parse(e.Start)
	if !ok || e.Gone || e.Ex[key].Cancel {
		return Occ{}, false
	}
	if e.Rule == "" {
		if key != "" && key != e.Start {
			return Occ{}, false
		}
		return e.occ(e.Start, view), true
	}
	r, err := ParseRule(e.Rule)
	k, ok := Parse(key)
	if err != nil || !ok {
		return Occ{}, false
	}
	found := false
	r.each(w, k, func(t time.Time) bool { found = t.Equal(k); return false })
	if !found {
		return Occ{}, false
	}
	return e.occ(key, view), true
}

// Between returns the starts of an event that touch a period, at most max of them.
func (e Event) Between(from, to time.Time, view Zones, limit int) []Occ {
	w, ok := Parse(e.Start)
	if !ok || e.Gone || !to.After(from) {
		return nil
	}
	hit := func(o Occ) bool { return o.Start.Before(to) && (o.End.After(from) || o.Start.Equal(from)) }
	if e.Rule == "" {
		if o := e.occ(e.Start, view); hit(o) {
			return []Occ{o}
		}
		return nil
	}
	r, err := ParseRule(e.Rule)
	if err != nil {
		return nil
	}
	out := []Occ{}
	for k, c := range e.Ex {
		if !c.Cancel {
			if o := e.occ(k, view); hit(o) {
				out = append(out, o)
			}
		}
	}
	long := time.Duration(e.Minutes)*time.Minute + time.Duration(e.Days)*24*time.Hour
	last := to.UTC().Add(38 * time.Hour)
	r.each(w, from.UTC().Add(-long-38*time.Hour), func(t time.Time) bool {
		if t.After(last) || len(out) >= limit {
			return false
		}
		k := t.Format(Local)
		if _, changed := e.Ex[k]; !changed {
			if o := e.occ(k, view); hit(o) {
				out = append(out, o)
			}
		}
		return true
	})
	Sort(out)
	return out
}

// Before counts the starts of a series before a key.
func (e Event) Before(key string) int {
	w, _ := Parse(e.Start)
	r, err := ParseRule(e.Rule)
	if err != nil {
		return 0
	}
	n := 0
	r.each(w, w, func(t time.Time) bool {
		if t.Format(Local) >= key {
			return false
		}
		n++
		return n < 100000
	})
	return n
}

// All collects the starts of many events in a period, in order.
func All(es []Event, from, to time.Time, view Zones) []Occ {
	out := []Occ{}
	for _, e := range es {
		out = append(out, e.Between(from, to, view, 2000)...)
	}
	Sort(out)
	return out
}

// Sort orders starts by time. Whole days come first.
func Sort(os []Occ) {
	slices.SortStableFunc(os, func(a, b Occ) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		if a.Days != b.Days {
			return b.Days - a.Days
		}
		return strings.Compare(a.Title, b.Title)
	})
}

// Span is a piece of time.
type Span struct{ Start, End time.Time }

// Overlaps reports whether two pieces share time.
func (s Span) Overlaps(o Span) bool { return s.Start.Before(o.End) && o.Start.Before(s.End) }

// Busy returns the taken time of a list of starts, merged and in order.
func Busy(os []Occ) []Span {
	out := []Span{}
	for _, o := range os {
		if s := o.Taken(); !o.Event.Free && s.End.After(s.Start) {
			out = append(out, s)
		}
	}
	return Merge(out)
}

// Merge joins pieces that touch each other.
func Merge(ss []Span) []Span {
	slices.SortFunc(ss, func(a, b Span) int { return a.Start.Compare(b.Start) })
	out := []Span{}
	for _, s := range ss {
		if n := len(out); n > 0 && !s.Start.After(out[n-1].End) {
			if s.End.After(out[n-1].End) {
				out[n-1].End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// Both returns the time that two lists share.
func Both(a, b []Span) []Span {
	out := []Span{}
	for _, x := range Merge(slices.Clone(a)) {
		for _, y := range b {
			if x.Overlaps(y) {
				s := x
				if y.Start.After(s.Start) {
					s.Start = y.Start
				}
				if y.End.Before(s.End) {
					s.End = y.End
				}
				out = append(out, s)
			}
		}
	}
	return Merge(out)
}

// Gaps returns what is left of the open hours after removing taken time. Each taken piece
// keeps the given distance, and pieces shorter than need are left out.
func Gaps(open, taken []Span, need, distance time.Duration) []Span {
	wide := []Span{}
	for _, b := range taken {
		wide = append(wide, Span{b.Start.Add(-distance), b.End.Add(distance)})
	}
	wide = Merge(wide)
	out := []Span{}
	for _, o := range Merge(slices.Clone(open)) {
		at := o.Start
		for _, b := range wide {
			if !b.End.After(at) || !b.Start.Before(o.End) {
				continue
			}
			if b.Start.Sub(at) >= need && b.Start.After(at) {
				out = append(out, Span{at, b.Start})
			}
			at = b.End
		}
		if o.End.After(at) && o.End.Sub(at) >= need {
			out = append(out, Span{at, o.End})
		}
	}
	return out
}
