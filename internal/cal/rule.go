// Package cal holds the calendar: events, repeating rules, time zones, free
// time and the iCalendar format. It knows nothing about people or storage.
package cal

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Local is the layout of times without a zone.
const Local = "2006-01-02T15:04"

// Nth is a weekday with an optional position in the month: 2 is the second, -1 the last, 0 every one.
type Nth struct {
	N   int
	Day time.Weekday
}

// Rule says how an event repeats. It covers the parts of RFC 5545 that calendars use in practice.
type Rule struct {
	Freq     string // DAILY, WEEKLY, MONTHLY or YEARLY
	Interval int
	Days     []Nth
	Dates    []int // days of the month, negative from the end
	Months   []int
	Pos      []int
	Count    int
	Until    string // last local start that may happen
	WeekSun  bool   // weeks start on Sunday
}

var dayCodes = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// ParseRule reads an RRULE value. Rules that cannot be followed exactly are refused.
func ParseRule(s string) (Rule, error) {
	r := Rule{Interval: 1}
	if len(s) > 500 {
		return r, errors.New("the repeating rule is too long")
	}
	ints := func(v string, lo, hi int) ([]int, error) {
		out := []int{}
		for _, p := range strings.Split(v, ",") {
			n, err := strconv.Atoi(strings.TrimPrefix(p, "+"))
			if err != nil || n == 0 || n < lo || n > hi || len(out) > 60 {
				return nil, fmt.Errorf("the repeating rule has an unknown value %q", cut(p))
			}
			out = append(out, n)
		}
		return out, nil
	}
	seen := map[string]bool{}
	for _, part := range strings.Split(strings.ToUpper(strings.TrimSpace(s)), ";") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		if seen[k] {
			return r, errors.New("the repeating rule names a part twice")
		}
		seen[k] = true
		var err error
		var ns []int
		switch k {
		case "FREQ":
			if !slices.Contains([]string{"DAILY", "WEEKLY", "MONTHLY", "YEARLY"}, v) {
				return r, fmt.Errorf("repeating %q is not supported", cut(strings.ToLower(v)))
			}
			r.Freq = v
		case "INTERVAL":
			if ns, err = ints(v, 1, 1000); err == nil {
				r.Interval = ns[0]
			}
		case "COUNT":
			if ns, err = ints(v, 1, 100000); err == nil {
				r.Count = ns[0]
			}
		case "UNTIL":
			r.Until = v
		case "WKST":
			r.WeekSun = v == "SU"
		case "BYMONTHDAY":
			r.Dates, err = ints(v, -31, 31)
		case "BYMONTH":
			r.Months, err = ints(v, 1, 12)
		case "BYSETPOS":
			r.Pos, err = ints(v, -366, 366)
		case "BYDAY":
			for _, p := range strings.Split(v, ",") {
				if len(p) < 2 || len(r.Days) > 60 {
					return r, errors.New("the repeating rule has an unknown weekday")
				}
				d := slices.Index(dayCodes, p[len(p)-2:])
				n := 0
				if q := p[:len(p)-2]; q != "" {
					if n, err = strconv.Atoi(strings.TrimPrefix(q, "+")); err != nil || n < -5 || n > 5 || n == 0 {
						return r, errors.New("the repeating rule has an unknown weekday")
					}
				}
				if d < 0 {
					return r, errors.New("the repeating rule has an unknown weekday")
				}
				r.Days = append(r.Days, Nth{n, time.Weekday(d)})
			}
		default:
			return r, fmt.Errorf("the repeating rule uses %s, which is not supported", cut(k))
		}
		if err != nil {
			return r, err
		}
	}
	switch {
	case r.Freq == "":
		return r, errors.New("the repeating rule has no frequency")
	case r.Count > 0 && r.Until != "":
		return r, errors.New("the repeating rule has two ends")
	case r.Freq == "YEARLY" && len(r.Days) > 0 && len(r.Months) == 0:
		return r, errors.New("weekdays counted within a year are not supported")
	case (r.Freq == "DAILY" || r.Freq == "WEEKLY") && slices.ContainsFunc(r.Days, func(n Nth) bool { return n.N != 0 }):
		return r, errors.New("the repeating rule mixes weeks and positions")
	case r.Freq == "WEEKLY" && len(r.Dates) > 0:
		return r, errors.New("the repeating rule mixes weeks and dates")
	case r.Freq == "YEARLY" && len(r.Dates) > 0 && len(r.Months) == 0:
		return r, errors.New("dates counted within a year are not supported")
	}
	if r.Until != "" {
		if t, err := time.Parse(Local, r.Until); err == nil { // our own form
			r.Until = t.Format(Local)
		} else if t, err := time.Parse("20060102T150405Z", r.Until); err == nil {
			r.Until = t.Format("20060102T150405Z") // resolved by the caller, who knows the zone
		} else if t, err := time.Parse("20060102T150405", r.Until); err == nil {
			r.Until = t.Format(Local)
		} else if t, err := time.Parse("20060102", r.Until); err == nil {
			r.Until = t.Format("2006-01-02") + "T23:59"
		} else {
			return r, errors.New("the repeating rule has an unknown end")
		}
	}
	return r, nil
}

func cut(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// String writes the rule. The end is written in local time.
func (r Rule) String() string {
	b := []string{"FREQ=" + r.Freq}
	join := func(k string, ns []int) {
		if len(ns) > 0 {
			ss := []string{}
			for _, n := range ns {
				ss = append(ss, strconv.Itoa(n))
			}
			b = append(b, k+"="+strings.Join(ss, ","))
		}
	}
	if r.Interval > 1 {
		b = append(b, "INTERVAL="+strconv.Itoa(r.Interval))
	}
	join("BYMONTH", r.Months)
	join("BYMONTHDAY", r.Dates)
	if len(r.Days) > 0 {
		ds := []string{}
		for _, d := range r.Days {
			c := dayCodes[d.Day]
			if d.N != 0 {
				c = strconv.Itoa(d.N) + c
			}
			ds = append(ds, c)
		}
		b = append(b, "BYDAY="+strings.Join(ds, ","))
	}
	join("BYSETPOS", r.Pos)
	if r.Count > 0 {
		b = append(b, "COUNT="+strconv.Itoa(r.Count))
	}
	if r.Until != "" {
		b = append(b, "UNTIL="+r.Until)
	}
	if r.WeekSun {
		b = append(b, "WKST=SU")
	}
	return strings.Join(b, ";")
}

func (r Rule) monthDays(y int, m time.Month, start time.Time) []int {
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	out := []int{}
	add := func(d int) {
		if d >= 1 && d <= last && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	wd := func(d int) time.Weekday { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Weekday() }
	byDay := func(d int) bool {
		return slices.ContainsFunc(r.Days, func(n Nth) bool {
			return wd(d) == n.Day && (n.N == 0 || n.N > 0 && (d-1)/7+1 == n.N || n.N < 0 && (last-d)/7+1 == -n.N)
		})
	}
	switch {
	case len(r.Dates) > 0:
		for _, d := range r.Dates {
			if d < 0 {
				d = last + 1 + d
			}
			if len(r.Days) == 0 || d >= 1 && d <= last && byDay(d) {
				add(d)
			}
		}
	case len(r.Days) > 0:
		for d := 1; d <= last; d++ {
			if byDay(d) {
				add(d)
			}
		}
	default:
		add(start.Day())
	}
	slices.Sort(out)
	return out
}

// each visits the starts of a series in order, from the first one that is not before after.
// Times are local times written in UTC. The visitor stops the walk by returning false.
func (r Rule) each(start, after time.Time, visit func(time.Time) bool) {
	step := max(1, r.Interval)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	clock := start.Sub(day)
	n, first := 0, 0
	stop := false
	give := func(t time.Time) {
		if stop {
			return
		}
		if r.Until != "" && t.Format(Local) > r.Until || t.Year() > 2200 {
			stop = true
			return
		}
		n++
		if r.Count > 0 && n > r.Count {
			stop = true
			return
		}
		if !t.Before(after) && !visit(t) {
			stop = true
		}
	}
	give(start) // the first one counts even when the pattern would not include it
	if r.Count == 0 && after.After(start) {
		gap := after.Sub(day).Hours() / 24
		switch r.Freq {
		case "DAILY":
			first = int(gap)/step - 1
		case "WEEKLY":
			first = int(gap)/7/step - 1
		case "MONTHLY":
			first = ((after.Year()-day.Year())*12+int(after.Month())-int(day.Month()))/step - 1
		case "YEARLY":
			first = (after.Year()-day.Year())/step - 1
		}
		first = max(0, first)
	}
	week := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	if r.WeekSun {
		week = day.AddDate(0, 0, -int(day.Weekday()))
	}
	empty := 0
	for i := first; !stop && empty < 1500; i++ {
		set := []time.Time{}
		switch r.Freq {
		case "DAILY":
			d := day.AddDate(0, 0, i*step)
			if len(r.Days) > 0 && !slices.ContainsFunc(r.Days, func(n Nth) bool { return n.Day == d.Weekday() }) {
				break
			}
			last := time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
			if len(r.Dates) > 0 && !slices.Contains(r.Dates, d.Day()) && !slices.Contains(r.Dates, d.Day()-last-1) {
				break
			}
			set = append(set, d)
		case "WEEKLY":
			w := week.AddDate(0, 0, i*step*7)
			for k := range 7 {
				d := w.AddDate(0, 0, k)
				if len(r.Days) == 0 && d.Weekday() == day.Weekday() || slices.ContainsFunc(r.Days, func(n Nth) bool { return n.Day == d.Weekday() }) {
					set = append(set, d)
				}
			}
		case "MONTHLY":
			m := time.Date(day.Year(), day.Month()+time.Month(i*step), 1, 0, 0, 0, 0, time.UTC)
			for _, d := range r.monthDays(m.Year(), m.Month(), day) {
				set = append(set, m.AddDate(0, 0, d-1))
			}
		case "YEARLY":
			y := day.Year() + i*step
			ms := slices.Clone(r.Months)
			if len(ms) == 0 {
				ms = []int{int(day.Month())}
			}
			slices.Sort(ms)
			for _, m := range ms {
				for _, d := range r.monthDays(y, time.Month(m), day) {
					set = append(set, time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC))
				}
			}
		}
		if r.Freq != "YEARLY" && len(r.Months) > 0 {
			set = slices.DeleteFunc(set, func(t time.Time) bool { return !slices.Contains(r.Months, int(t.Month())) })
		}
		if len(r.Pos) > 0 {
			keep := []time.Time{}
			for k, t := range set {
				if slices.Contains(r.Pos, k+1) || slices.Contains(r.Pos, k-len(set)) {
					keep = append(keep, t)
				}
			}
			set = keep
		}
		empty++
		for _, d := range set {
			if t := d.Add(clock); t.After(start) {
				empty = 0
				give(t)
			}
		}
	}
}

// Words describes the rule in plain English.
func (r Rule) Words(start time.Time) string {
	unit := map[string]string{"DAILY": "day", "WEEKLY": "week", "MONTHLY": "month", "YEARLY": "year"}[r.Freq]
	s := "every " + unit
	switch {
	case r.Interval == 2:
		s = "every other " + unit
	case r.Interval > 2:
		s = fmt.Sprintf("every %d %ss", r.Interval, unit)
	}
	days := []string{}
	for _, d := range r.Days {
		w := d.Day.String()
		if d.N == -1 {
			w = "last " + w
		} else if d.N != 0 {
			w = Ordinal(d.N) + " " + w
		}
		days = append(days, w)
	}
	switch {
	case r.Freq == "WEEKLY" && len(days) == 0:
		days = []string{start.Weekday().String()}
	case len(r.Days) == 5 && !slices.ContainsFunc(r.Days, func(n Nth) bool {
		return n.N != 0 || n.Day == time.Saturday || n.Day == time.Sunday
	}) && len(r.Pos) == 0:
		days = []string{"weekdays"}
	}
	if len(days) > 0 {
		if r.Freq == "WEEKLY" && r.Interval == 1 && days[0] != "weekdays" {
			s = "every " + list(days)
		} else if r.Freq == "MONTHLY" || r.Freq == "YEARLY" {
			s += " on the " + list(days)
		} else {
			s += " on " + list(days)
		}
	}
	if len(r.Dates) > 0 {
		ds := []string{}
		for _, d := range r.Dates {
			if d == -1 {
				ds = append(ds, "last day")
			} else {
				ds = append(ds, Ordinal(d))
			}
		}
		s += " on the " + list(ds)
	} else if len(r.Days) == 0 && r.Freq == "MONTHLY" {
		s += " on the " + Ordinal(start.Day())
	} else if len(r.Days) == 0 && r.Freq == "YEARLY" {
		s += " on " + start.Format("2 January")
	}
	if len(r.Pos) > 0 {
		s += " (chosen days)"
	}
	if r.Count > 0 {
		s += fmt.Sprintf(", %d times", r.Count)
	}
	if len(r.Until) >= 10 {
		if t, err := time.Parse("2006-01-02", r.Until[:10]); err == nil {
			s += ", until " + t.Format("2 January 2006")
		}
	}
	return s
}

// Ordinal writes 1st, 2nd, 3rd.
func Ordinal(n int) string {
	if n < 0 {
		return strings.TrimSuffix(Ordinal(-n), "") + " last"
	}
	suf := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suf = "st"
		case 2:
			suf = "nd"
		case 3:
			suf = "rd"
		}
	}
	return strconv.Itoa(n) + suf
}

func list(s []string) string {
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// Fits reports whether a series that starts on from could have its first day on d.
func (r Rule) Fits(d, from time.Time) bool {
	day := func(n Nth) bool { return n.Day == d.Weekday() }
	switch r.Freq {
	case "DAILY", "WEEKLY":
		return len(r.Days) == 0 || slices.ContainsFunc(r.Days, day)
	case "MONTHLY":
		return slices.Contains(r.monthDays(d.Year(), d.Month(), from), d.Day())
	}
	return true
}
