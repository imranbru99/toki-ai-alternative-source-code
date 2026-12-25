package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/say"
)

// off returns the name of a day off, or "".
func (p *person) off(d time.Time) string {
	k := d.Format("2006-01-02")
	for _, h := range p.closed {
		last := h.S("until")
		if last == "" {
			last = h.S("day")
		}
		if h.S("day") <= k && k <= last {
			return h.S("name")
		}
	}
	return ""
}

// parts of a day in minutes
var parts = map[string][2]int{"morning": {0, 720}, "afternoon": {720, 1080}, "evening": {1080, 1320}}

// open returns the time in which somebody accepts meetings, from one date to another.
// An evening is outside of the usual hours, so asking for one replaces them.
func (p *person) open(from, to time.Time, part string) []cal.Span {
	out := []cal.Span{}
	for d, n := from, 0; !d.After(to) && n < 400; d, n = d.AddDate(0, 0, 1), n+1 {
		h := p.hours[d.Weekday()]
		if p.off(d) != "" || h[1] <= h[0] && part != "evening" {
			continue
		}
		a, b := max(h[0], int(p.prefs.I("nobefore"))), min(h[1], int(p.prefs.I("noafter")))
		if x, ok := parts[part]; ok {
			a, b = max(a, x[0]), min(b, x[1])
			if part == "evening" {
				a, b = x[0], x[1]
			}
		}
		z := p.zones()(d)
		at := func(m int) time.Time { t, _, _ := cal.At(d.Add(time.Duration(m)*time.Minute), z); return t }
		cuts := [][2]int{{a, b}}
		if l, m := int(p.prefs.I("lunch_from")), int(p.prefs.I("lunch_to")); m > l {
			cuts = [][2]int{{a, min(b, l)}, {max(a, m), b}}
		}
		for _, c := range cuts {
			if s := (cal.Span{Start: at(c[0]), End: at(c[1])}); c[1] > c[0] && s.End.After(s.Start) {
				out = append(out, s)
			}
		}
	}
	return out
}

// free finds the gaps of at least some minutes that all people share.
func (s *service) free(q query, ps []*person, from, to time.Time, minutes int, part string) ([]cal.Span, error) {
	var open []cal.Span
	need := time.Duration(minutes) * time.Minute
	for i, p := range ps {
		o := p.open(from, to, part)
		os, err := s.occs(q, p, from.AddDate(0, 0, -2), to.AddDate(0, 0, 3))
		if err != nil {
			return nil, err
		}
		gaps := cal.Gaps(o, cal.Busy(os), need, time.Duration(p.prefs.I("buffer"))*time.Minute)
		if i == 0 {
			open = gaps
		} else {
			open = cal.Both(open, gaps)
		}
	}
	out := []cal.Span{}
	now := s.now().Add(5 * time.Minute)
	for _, g := range open {
		if g.Start.Before(now) {
			g.Start = now
		}
		if r := g.Start.Truncate(15 * time.Minute); r.Before(g.Start) {
			g.Start = r.Add(15 * time.Minute)
		}
		if g.End.Sub(g.Start) >= need {
			out = append(out, g)
		}
	}
	return out, nil
}

// spread picks some gaps, at most two on one day.
func (p *person) spread(gs []cal.Span, n int) []cal.Span {
	out := []cal.Span{}
	day := map[string]int{}
	for _, g := range gs {
		k := p.local(g.Start).Format("2006-01-02")
		if day[k]++; day[k] <= 2 && len(out) < n {
			out = append(out, g)
		}
	}
	return out
}

// period returns the days that a line asks about.
func (p *person) period(w say.When, days int) (from, to time.Time, words string) {
	t := p.today()
	switch {
	case w.Span != nil:
		from, to, words = w.Span.From, w.Span.To, w.Span.Words
		if to.Sub(from) > 366*24*time.Hour {
			to = from.AddDate(0, 0, 366)
		}
	case len(w.Dates) > 0:
		from, to = w.Dates[0], w.Dates[0]
	case w.Shift == "week":
		from = t.AddDate(0, 0, 7-(int(t.Weekday())+6)%7)
		to = from.AddDate(0, 0, 6)
	case w.Part != "" && days > 1:
		from, to = t, t.AddDate(0, 0, days-1)
	default:
		from, to, words = t, t.AddDate(0, 0, days-1), "in the next "+span(days*1440)
	}
	if words == "" {
		words = "on " + p.day(from)
		if to.After(from) {
			words = "from " + p.day(from) + " to " + p.day(to)
		}
	}
	return from, to, words
}

func (p *person) day(d time.Time) string {
	switch d.Sub(p.today()).Hours() / 24 {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	}
	if d.Year() != p.today().Year() {
		return d.Format("Monday 2 January 2006")
	}
	return d.Format("Monday 2 January")
}

func (p *person) gap(g cal.Span) string {
	a, b := p.local(g.Start), p.local(g.End)
	return a.Format("Mon 2 Jan, 15:04") + "–" + b.Format("15:04")
}

// colleagues finds people of the workspace by the names in a text.
func (s *service) colleagues(p *person, text string) (found []*person, closed string, err error) {
	if text == "" {
		return nil, "", nil
	}
	all, err := s.people(s.a.DB, p.ws, 0)
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(" ,.&+", r) })
	first := map[string]int{}
	for _, x := range all {
		first[strings.ToLower(strings.Fields(x.Name + " ?")[0])]++
	}
	for _, x := range all {
		n := strings.ToLower(x.Name)
		f := strings.Fields(n + " ?")[0]
		if x.uid == p.uid || !strings.Contains(strings.ToLower(text), n) && (!slices.Contains(words, f) || first[f] > 1) {
			continue
		}
		if x.prefs.S("share") == "none" {
			closed = x.Name
			continue
		}
		found = append(found, x)
	}
	return found, closed, err
}

// lookFree answers a question about free time.
func (s *service) lookFree(p *person, i say.Intent) (answer, error) {
	with, closed, err := s.colleagues(p, i.Title)
	if err != nil {
		return answer{}, err
	}
	who, names := []*person{p}, []string{"You"}
	for _, x := range with {
		who, names = append(who, x), append(names, x.Name)
	}
	extra := ""
	if closed != "" {
		extra = " " + closed + " does not share free and busy times, so I only looked at the others."
	}
	need := i.When.Minutes
	if i.When.HasTime() {
		// a question about one moment
		if need == 0 {
			need = int(p.prefs.I("usual"))
		}
		a := answer{Text: "I looked at " + span(need) + " from then on." + extra}
		for _, st := range i.When.Starts(s.now(), p.zones(), need, false) {
			w, _ := cal.Parse(st.Local)
			t, _, _ := cal.At(w, cal.Zone(st.Zone))
			g := cal.Span{Start: t, End: t.Add(time.Duration(need) * time.Minute)}
			it := item{A: p.gap(g), B: "Free"}
			for n, x := range who {
				os, err := s.occs(s.a.DB, x, g.Start.AddDate(0, 0, -1), g.End.AddDate(0, 0, 1))
				if err != nil {
					return a, err
				}
				for _, o := range os {
					if o.Event.Free || !o.Taken().Overlaps(g) {
						continue
					}
					if it.B = names[n] + " " + map[bool]string{true: "have", false: "has"}[n == 0] + " something else then"; n == 0 {
						it.B = "Taken by “" + o.Title + "”"
					}
				}
			}
			a.Items = append(a.Items, it)
		}
		return a, nil
	}
	if need == 0 {
		need = 30
	}
	from, to, words := p.period(i.When, 7)
	if to.Before(p.today()) {
		return answer{Text: "That is in the past."}, nil
	}
	gs, err := s.free(s.a.DB, who, from, to, need, i.When.Part)
	if err != nil {
		return answer{}, err
	}
	part := map[string]string{"morning": " in the morning", "afternoon": " in the afternoon", "evening": " in the evening"}[i.When.Part]
	if len(gs) == 0 {
		return answer{Text: fmt.Sprintf("%s are not free for %s %s%s inside working hours.%s", list(names), span(need), words, part, extra)}, nil
	}
	title := i.Title
	if title == "" {
		title = "Blocked time"
	} else if len(with) > 0 && len(strings.Fields(title)) <= 2*len(with) {
		title = "Meeting with " + title
	}
	a := answer{Text: fmt.Sprintf("%s are free %s%s. These gaps hold at least %s.%s", list(names), words, part, span(need), extra)}
	for _, g := range p.spread(gs, 8) {
		it := item{A: p.gap(g)}
		if i.When.Minutes > 0 || i.Title != "" {
			it.Say = fmt.Sprintf("“%s” %s for %d minutes", strings.NewReplacer("“", "", "”", "", `"`, "").Replace(title), p.local(g.Start).Format("2006-01-02 at 15:04"), need)
		}
		a.Items = append(a.Items, it)
	}
	return a, nil
}

func list(s []string) string {
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// openChoices offers free times for something without a time.
func (s *service) openChoices(p *person, from, to time.Time, minutes int, part string, n int, make func(start time.Time, label string) []choice) ([]choice, error) {
	gs, err := s.free(s.a.DB, []*person{p}, from, to, minutes, part)
	out := []choice{}
	for _, g := range p.spread(gs, n) {
		out = append(out, make(g.Start, p.gap(cal.Span{Start: g.Start, End: g.Start.Add(time.Duration(minutes) * time.Minute)}))...)
	}
	return out, err
}

// outside notes that a time is outside of the hours of a person.
func (p *person) outside(o cal.Occ) string {
	if o.Days > 0 || o.Event.Free {
		return ""
	}
	a := cal.Wall(p.local(o.Start))
	d := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	m := a.Hour()*60 + a.Minute()
	switch {
	case p.off(d) != "":
		return "That day is off: " + p.off(d) + "."
	case p.prefs.I("nobefore") > 0 && m < int(p.prefs.I("nobefore")) && m >= 300:
		return "This is before " + say.Hm(int(p.prefs.I("nobefore"))) + ", when you want no meetings."
	}
	return ""
}
