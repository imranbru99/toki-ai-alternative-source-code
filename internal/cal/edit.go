package cal

import (
	"slices"
	"strings"
	"time"
)

// Scopes of a change to a series.
const (
	This      = "this"
	Following = "following"
	Whole     = "all"
)

// Edit is a new version of one start. The rule stays unless Rule is set.
type Edit struct {
	Title, Place, Notes, Zone, Start string
	Minutes, Days                    int
}

// Same returns an edit that changes nothing.
func (o Occ) Same() Edit {
	return Edit{o.Title, o.Place, o.Notes, o.Zone, o.Local, o.Minutes, o.Days}
}

// Pair is an event before and after a change. Old is nil for a new event.
type Pair struct {
	Old *Event `json:"old"`
	New *Event `json:"new"`
}

func (e *Event) set(d Edit) {
	e.Title, e.Place, e.Notes, e.Zone, e.Start, e.Minutes, e.Days = d.Title, d.Place, d.Notes, d.Zone, d.Start, d.Minutes, d.Days
}

func daysBetween(a, b time.Time) int {
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(day(b).Sub(day(a)).Hours() / 24)
}

// shift moves the pattern of a rule along when one of its days moves.
func (r *Rule) shift(from, to time.Time) {
	if from.Format("2006-01-02") == to.Format("2006-01-02") {
		return
	}
	last := time.Date(to.Year(), to.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	switch {
	case r.Freq == "WEEKLY" || r.Freq == "DAILY":
		for i, d := range r.Days {
			if d.Day == from.Weekday() {
				r.Days[i].Day = to.Weekday()
			}
		}
		slices.SortFunc(r.Days, func(a, b Nth) int { return (int(a.Day)+6)%7 - (int(b.Day)+6)%7 })
		r.Days = slices.Compact(r.Days)
	case len(r.Days) == 1 && len(r.Pos) == 0:
		n := (to.Day()-1)/7 + 1
		if r.Days[0].N < 0 && to.Day()+7 > last || n == 5 {
			n = -1
		}
		r.Days[0] = Nth{n, to.Weekday()}
	case len(r.Dates) == 1:
		r.Dates[0] = to.Day()
	}
	if len(r.Months) == 1 {
		r.Months[0] = int(to.Month())
	}
}

// CanMoveAll reports whether a whole series can follow the move of one start.
func (o Occ) CanMoveAll(d Edit) bool {
	a, _ := Parse(o.Key)
	b, ok := Parse(d.Start)
	r, err := ParseRule(o.Event.Rule)
	if !ok || err != nil {
		return false
	}
	n := daysBetween(a, b)
	lim := map[string]int{"DAILY": 0, "WEEKLY": 6, "MONTHLY": 27, "YEARLY": 364}[r.Freq]
	return n >= -lim && n <= lim && (len(r.Pos) == 0 && len(r.Days) <= 1 || r.Freq == "WEEKLY" || r.Freq == "DAILY" || n == 0) && (len(r.Dates) <= 1 || n == 0)
}

// rebase turns a series so that the start key becomes d, and returns the new series.
func rebase(e Event, key string, d Edit) Event {
	k, _ := Parse(key)
	to, _ := Parse(d.Start)
	base, _ := Parse(e.Start)
	r, _ := ParseRule(e.Rule)
	delta := daysBetween(k, to)
	move := func(t time.Time) string {
		n := delta
		if (r.Freq == "WEEKLY" || r.Freq == "DAILY") && len(r.Days) > 1 && t.Weekday() != k.Weekday() {
			n = 0
		}
		return t.AddDate(0, 0, n).Format("2006-01-02") + "T" + to.Format("15:04")
	}
	n := e.Clone()
	ex := map[string]Change{}
	for x, c := range e.Ex {
		if t, ok := Parse(x); ok {
			ex[move(t)] = c
		}
	}
	start := move(base)
	if (r.Freq == "MONTHLY" || r.Freq == "YEARLY") && delta != 0 {
		start = d.Start // positions differ from month to month, so the series starts again here
	}
	r.shift(k, to)
	if r.Until != "" && len(r.Until) >= 10 {
		if t, err := time.Parse("2006-01-02", r.Until[:10]); err == nil && delta > 0 {
			r.Until = t.AddDate(0, 0, delta).Format("2006-01-02") + "T23:59"
		} else {
			r.Until = r.Until[:10] + "T23:59"
		}
	}
	d.Start = start
	n.set(d)
	n.Ex, n.Rule = ex, r.String()
	return n
}

// Apply plans the change of one start of an event, or of its series.
// uid names the second series that a split creates.
func (o Occ) Apply(d Edit, scope, uid string) []Pair {
	old := o.Event.Clone()
	e := o.Event.Clone()
	if e.Rule == "" {
		e.set(d)
		return []Pair{{&old, &e}}
	}
	if scope == Following && e.Before(o.Key) == 0 {
		scope = Whole
	}
	switch scope {
	case Whole:
		e = rebase(e, o.Key, d)
		return []Pair{{&old, &e}}
	case Following:
		tail := e.Clone()
		split(&e, &tail, o.Key)
		tail.Start = o.Key
		tail = rebase(tail, o.Key, d)
		tail.ID, tail.Rev, tail.UID = 0, 0, uid
		return []Pair{{&old, &e}, {nil, &tail}}
	}
	e.Ex[o.Key] = Change{Start: d.Start, Zone: d.Zone, Minutes: d.Minutes, Days: d.Days, Title: d.Title, Place: d.Place, Notes: d.Notes}
	return []Pair{{&old, &e}}
}

// split ends e before key and leaves the rest of the rule and its changes to tail.
func split(e, tail *Event, key string) {
	r, _ := ParseRule(e.Rule)
	t := r
	before := e.Before(key)
	k, _ := Parse(key)
	r.Until = k.AddDate(0, 0, -1).Format("2006-01-02") + "T23:59" // a rule starts at most once a day
	if r.Count > 0 {
		t.Count = max(1, r.Count-before)
		r.Count = 0
	}
	e.Rule, tail.Rule = r.String(), t.String()
	for x := range e.Ex {
		if x >= key {
			delete(e.Ex, x)
		} else {
			delete(tail.Ex, x)
		}
	}
}

// Drop plans the removal of one start, the rest of a series, or everything.
func (o Occ) Drop(scope string) []Pair {
	old := o.Event.Clone()
	e := o.Event.Clone()
	switch {
	case e.Rule == "" || scope == Whole || scope == Following && e.Before(o.Key) == 0:
		e.Gone = true
	case scope == Following:
		tail := e.Clone()
		split(&e, &tail, o.Key)
	default:
		e.Ex[o.Key] = Change{Cancel: true}
	}
	return []Pair{{&old, &e}}
}

// Clean limits texts of an event to one line and a length.
func Clean(s string, n int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}
