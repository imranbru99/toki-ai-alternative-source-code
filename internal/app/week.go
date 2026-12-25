package app

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

func (s *service) calendarRoutes() {
	a := s.a
	a.Member("GET /app/week", "viewer", s.week)
	a.Member("GET /app/month", "viewer", s.month)
	a.Member("GET /app/entries/add", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		l := cal.Wall(p.local(p.now.Add(time.Hour))).Truncate(time.Hour)
		if w, ok := cal.Parse(c.F("at")); ok {
			l = w
		}
		m, _ := strconv.Atoi(c.F("minutes"))
		if m < 5 || m > 1440 {
			m = int(p.prefs.I("usual"))
		}
		e := cal.Event{Zone: p.zones()(l).String(), Start: l.Format(cal.Local), Minutes: m, Remind: -1}
		return c.Render("entry", s.form(p, e, "", "Add an entry"))
	})
	a.Member("GET /app/entries/{id}", "viewer", func(c *ctx) error {
		p, o, err := s.start(c)
		if err != nil {
			return err
		}
		d := s.form(p, o.Event, o.Key, o.Title)
		d["When"], d["Repeats"] = p.when(o), p.side(o, true).Rule
		e := d["E"].(Row)
		e["title"], e["place"], e["notes"], e["day"], e["time"], e["minutes"], e["zone"] = o.Title, o.Place, o.Notes, o.Local[:10], o.Local[11:], o.Minutes, o.Zone
		e["days"] = max(1, o.Days)
		if b, _ := a.DB.One("SELECT * FROM bookings WHERE entry_id=? AND user_id=? ORDER BY id DESC LIMIT 1", o.Event.ID, p.uid); b != nil {
			d["Booking"] = b
		}
		if err := s.remember(a.DB, p, o.Event.ID, o.Key); err != nil {
			return err
		}
		return c.Render("entry", d)
	})
	a.Member("POST /app/entries", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		e, d, err := readForm(c)
		if err != nil {
			return err
		}
		e.UID, e.Source = platform.Token(12)+"@calendar", "own"
		e.Title, e.Place, e.Notes, e.Zone, e.Start, e.Minutes, e.Days = d.Title, d.Place, d.Notes, d.Zone, d.Start, d.Minutes, d.Days
		if r := c.F("repeat"); r != "" {
			w, _ := cal.Parse(e.Start)
			x, err := cal.ParseRule(repeats(w)[r])
			if err != nil {
				return platform.UserError("Choose how the entry repeats.")
			}
			if u := c.F("until"); u != "" {
				if _, err := time.Parse("2006-01-02", u); err != nil || u < e.Start[:10] {
					return platform.UserError("The series must end after it starts.")
				}
				x.Until = u + "T23:59"
			}
			e.Rule = x.String()
		}
		return s.toCard(c, p, "add", "Added with the form", []choice{s.fresh(p, e, "", nil)})
	})
	a.Member("POST /app/entries/{id}", "viewer", func(c *ctx) error {
		p, o, err := s.start(c)
		if err != nil {
			return err
		}
		if c.F("do") == "remove" {
			cs := []choice{}
			for _, sc := range scopes(sayNone, o, false) {
				series := o.Event.Rule != "" && sc != cal.This
				l := scopeWords[sc]
				if o.Event.Rule == "" {
					l = o.Title
				}
				x := choice{Label: l, Before: []side{p.side(o, series)}, Pairs: o.Drop(sc), Key: o.Key}
				if strings.HasPrefix(o.Event.Source, "booking") {
					x.Notes = []string{"The guest who booked this is told by email."}
				}
				cs = append(cs, x)
			}
			return s.toCard(c, p, "cancel", "Remove "+o.Title, cs)
		}
		n, d, err := readForm(c)
		if err != nil {
			return err
		}
		was := o.Event.Clone()
		attr := was.Travel != n.Travel || was.Free != n.Free || was.Private != n.Private || was.Colour != n.Colour || was.Remind != n.Remind
		if !attr && d == o.Same() {
			return platform.UserError("Nothing is different from before.")
		}
		before := o
		o.Event.Travel, o.Event.Free, o.Event.Private, o.Event.Colour, o.Event.Remind = n.Travel, n.Free, n.Private, n.Colour, n.Remind
		cs := []choice{}
		for _, sc := range scopes(sayNone, o, false) {
			l := scopeWords[sc]
			if o.Event.Rule == "" {
				l = o.Title
			}
			if attr && sc == cal.This && o.Event.Rule != "" {
				if d == o.Same() {
					continue // these settings belong to the series
				}
			}
			use := o
			if sc == cal.This && o.Event.Rule != "" {
				use = before
			}
			x, ok := s.edited(p, use, d, sc, l, nil)
			if !ok {
				continue
			}
			if x.Pairs[0].Old != nil {
				old := was.Clone()
				x.Pairs[0].Old = &old
			}
			x.Before = []side{p.side(before, o.Event.Rule != "" && sc != cal.This)}
			if attr && sc == cal.This && o.Event.Rule != "" {
				x.Notes = append(x.Notes, "Travel, reminder, colour and privacy belong to the whole series and stay as they are.")
			}
			cs = append(cs, x)
		}
		if len(cs) == 0 {
			return platform.UserError("The series cannot follow that move. Change one date, or end the series and start a new one.")
		}
		return s.toCard(c, p, "edit", "Changed with the form", cs)
	})
	// a drag, a resize or arrow keys in the week view
	a.Member("POST /app/week/drag", "viewer", func(c *ctx) error {
		p, o, err := s.start(c)
		if err != nil {
			return err
		}
		w, ok := cal.Parse(c.F("to"))
		m, e := strconv.Atoi(c.F("minutes"))
		if !ok || e != nil || o.Days > 0 || m < 5 || m > 14*1440 {
			return platform.UserError("That move is not possible.")
		}
		d := o.Same()
		notes := []string{}
		if w.Format(cal.Local) != cal.Wall(p.local(o.Start)).Format(cal.Local) {
			t, missing, _ := cal.At(w, p.zones()(w))
			if missing {
				notes = append(notes, w.Format("15:04")+" does not exist on that day, because the clocks go forward. This uses "+t.Format("15:04")+".")
			}
			d.Start = cal.Wall(t.In(cal.Zone(o.Zone))).Format(cal.Local)
		}
		d.Minutes = m
		if d == o.Same() {
			return platform.UserError("Nothing is different from before.")
		}
		cs := []choice{}
		for _, sc := range scopes(sayNone, o, false) {
			l := scopeWords[sc]
			if o.Event.Rule == "" {
				l = o.Title
			}
			if x, ok := s.edited(p, o, d, sc, l, notes); ok {
				cs = append(cs, x)
			}
		}
		return s.toCard(c, p, "move", "Moved in the week view", cs)
	})
	a.Member("GET /app/calendar.ics", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		es, err := s.events(a.DB, p, time.Unix(0, 0).AddDate(-70, 0, 0), time.Unix(1<<39, 0))
		if err != nil {
			return err
		}
		return ics(c.W, "calendar.ics", cal.WriteICS(p.Name, es, false, p.now))
	})
}

func ics(w http.ResponseWriter, name, body string) error {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, err := w.Write([]byte(body))
	return err
}

// toCard stores the possibilities and opens the page that asks for a confirmation.
func (s *service) toCard(c *ctx, p *person, kind, words string, cs []choice) error {
	id, err := s.propose(s.a.DB, p, kind, words, "web", cs)
	if err != nil {
		return err
	}
	back := "/app/week"
	if b := c.F("back"); strings.HasPrefix(b, "/app/week?") && !strings.ContainsAny(b, "\\\r\n") {
		back = b
	}
	return c.Go(fmt.Sprintf("/app/changes/%d?back=%s", id, strings.NewReplacer("?", "%3F", "=", "%3D", "&", "%26").Replace(back)), "")
}

// start loads the start of an entry that a page is about.
func (s *service) start(c *ctx) (*person, cal.Occ, error) {
	p, err := s.me(c)
	if err != nil {
		return nil, cal.Occ{}, err
	}
	e, err := s.entry(s.a.DB, p, c.ID("id"))
	if c.R.PathValue("id") == "" {
		id, _ := strconv.ParseInt(c.F("id"), 10, 64)
		e, err = s.entry(s.a.DB, p, id)
	}
	if err != nil {
		return p, cal.Occ{}, err
	}
	key := c.F("at")
	if key == "" {
		if os := e.Between(p.now, p.now.AddDate(3, 0, 0), p.zones(), 1); len(os) > 0 {
			key = os[0].Key
		} else {
			key = e.Start
		}
	}
	o, ok := e.Find(key, p.zones())
	if !ok {
		return p, o, platform.ErrNotFound
	}
	return p, o, nil
}

func repeats(w time.Time) map[string]string {
	return map[string]string{
		"daily": "FREQ=DAILY", "weekdays": "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", "weekly": "FREQ=WEEKLY", "fortnight": "FREQ=WEEKLY;INTERVAL=2", "monthly": "FREQ=MONTHLY",
		"nth": fmt.Sprintf("FREQ=MONTHLY;BYDAY=%d%s", min((w.Day()-1)/7+1, 4), strings.ToUpper(w.Weekday().String()[:2])), "yearly": "FREQ=YEARLY",
	}
}

func (s *service) form(p *person, e cal.Event, key, title string) Row {
	z := []string{p.home.String()}
	for _, t := range p.trips {
		z = append(z, t.Zone)
	}
	for _, x := range append(zoneList, e.Zone) {
		if !slices.Contains(z, x) {
			z = append(z, x)
		}
	}
	return Row{"Title": title, "ID": e.ID, "Key": key, "Zones": z, "Hues": hues, "Series": e.Rule != "", "Reminds": reminds(e.Remind, true), "E": Row{
		"title": e.Title, "place": e.Place, "notes": e.Notes, "day": e.Start[:10], "time": e.Start[11:], "minutes": e.Minutes, "zone": e.Zone, "days": max(1, e.Days), "whole": e.Days > 0,
		"travel": e.Travel, "free": e.Free, "private": e.Private, "colour": e.Colour, "remind": e.Remind,
	}}
}

var zoneList = []string{"UTC", "Europe/London", "Europe/Berlin", "Europe/Paris", "Europe/Helsinki", "Europe/Istanbul", "Africa/Cairo", "Africa/Lagos", "Africa/Johannesburg", "Africa/Nairobi", "Asia/Dubai", "Asia/Karachi", "Asia/Kolkata", "Asia/Dhaka", "Asia/Bangkok", "Asia/Singapore", "Asia/Shanghai", "Asia/Tokyo", "Asia/Seoul", "Australia/Sydney", "Pacific/Auckland", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Mexico_City", "America/Bogota", "America/Sao_Paulo"}

func readForm(c *ctx) (e cal.Event, d cal.Edit, err error) {
	num := func(k string, lo, hi int, name string) int {
		n, x := strconv.Atoi(c.F(k))
		if (x != nil || n < lo || n > hi) && err == nil {
			err = platform.UserError(fmt.Sprintf("%s must be between %d and %d.", name, lo, hi))
		}
		return n
	}
	d = cal.Edit{Title: cal.Clean(c.F("title"), 200), Place: cal.Clean(c.F("place"), 200), Notes: strings.ReplaceAll(platform.Trunc(5000, c.F("notes")), "\r", ""), Zone: c.F("zone")}
	if d.Title == "" {
		return e, d, platform.UserError("Give the entry a title.")
	}
	if !cal.ValidZone(d.Zone) {
		return e, d, platform.UserError("Choose a time zone from the list.")
	}
	t := c.F("time")
	if c.F("whole") != "" {
		t, d.Days = "00:00", num("days", 1, 366, "The number of days")
	} else {
		d.Minutes = num("minutes", 0, 14*1440, "The length")
	}
	d.Start = c.F("day") + "T" + t
	if _, ok := cal.Parse(d.Start); !ok {
		return e, d, platform.UserError("Enter a valid day and time.")
	}
	e.Travel, e.Free, e.Private = num("travel", 0, 600, "Travel"), c.F("free") != "", c.F("private") != ""
	e.Remind = num("remind", -2, 10080, "The reminder")
	if h := c.F("colour"); slices.Contains(hues, h) {
		e.Colour = h
	}
	return e, d, err
}

type block struct {
	ID                    int64
	Key, Title, Time      string
	Place, Hue, Start     string
	Minutes               int
	Top, Height           float64 // per cent of the day
	Left, Width           float64
	Free, Over, Fixed     bool
	Short                 bool
	Private, Series, Trip bool
	Before, After         float64 // travel in per cent of the day
}

// layout places the starts of one day next to each other where they share time.
func (p *person) layout(os []cal.Occ, d time.Time) []block {
	z := p.zones()
	lo, hi := cal.Midnight(d, z), cal.Midnight(d.AddDate(0, 0, 1), z)
	min := func(t time.Time) float64 {
		if !t.After(lo) {
			return 0
		}
		if !t.Before(hi) {
			return 1440
		}
		l := t.In(z(d))
		return float64(l.Hour()*60 + l.Minute())
	}
	out := []block{}
	ends := []float64{}
	group, first := 0.0, 0
	flush := func() {
		n := 0
		for _, b := range out[first:] {
			n = max(n, int(b.Left)+1)
		}
		for i := first; i < len(out); i++ {
			out[i].Width = 100 / float64(n)
			out[i].Left *= out[i].Width
		}
		first, ends = len(out), nil
	}
	for _, o := range os {
		if o.Days > 0 || !o.Start.Before(hi) || !o.End.After(lo) && !o.Start.Equal(o.End) {
			continue
		}
		a, e := min(o.Start), min(o.End)
		if e <= a {
			e = math.Min(1440, a+math.Max(15, o.End.Sub(o.Start).Minutes())) // an hour that happens twice
		}
		if e-a < 24 {
			e = a + 24
		}
		if a >= group && len(out) > first {
			flush()
		}
		group = math.Max(group, e)
		col := slices.IndexFunc(ends, func(x float64) bool { return x <= a })
		if col < 0 {
			col, ends = len(ends), append(ends, 0)
		}
		ends[col] = e
		l := p.local(o.Start)
		b := block{ID: o.Event.ID, Key: o.Key, Title: o.Title, Place: o.Place, Hue: hue(o.Event), Start: cal.Wall(l).Format(cal.Local), Minutes: o.Minutes, Time: l.Format("15:04"), Free: o.Event.Free, Private: o.Event.Private, Over: o.End.Before(p.now), Series: o.Event.Rule != ""}
		b.Short = e-a < 45
		b.Fixed = o.Start.Before(lo) || o.End.After(hi)
		b.Top, b.Height, b.Left = a/14.4, (e-a)/14.4, float64(col)
		b.Before, b.After = math.Min(a, float64(o.Event.Travel))/14.4, math.Min(1440-e, float64(o.Event.Travel))/14.4
		if o.Minutes > 0 {
			b.Time += "–" + p.local(o.End).Format("15:04")
		}
		out = append(out, b)
	}
	if len(out) > 0 {
		flush()
	}
	return out
}

func (s *service) week(c *ctx) error {
	p, err := s.me(c)
	if err != nil {
		return err
	}
	n := 7
	if c.F("days") == "1" {
		n = 1
	}
	t := p.today()
	d := t
	if x, e := time.Parse("2006-01-02", c.F("day")); e == nil && x.Year() > 1900 && x.Year() < 2200 {
		d = x
	}
	from := d
	if n == 7 {
		from = d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	}
	z := p.zones()
	os, err := s.occs(s.a.DB, p, cal.Midnight(from, z), cal.Midnight(from.AddDate(0, 0, n), z))
	if err != nil {
		return err
	}
	cols := []Row{}
	whole := false
	for i := range n {
		x := from.AddDate(0, 0, i)
		bars := []Row{}
		for _, o := range os {
			if w, _ := cal.Parse(o.Local); o.Days > 0 && !x.Before(w) && x.Before(w.AddDate(0, 0, o.Days)) {
				bars, whole = append(bars, Row{"ID": o.Event.ID, "Key": o.Key, "Title": o.Title, "Hue": hue(o.Event), "Free": o.Event.Free}), true
			}
		}
		h := p.hours[x.Weekday()]
		a, b := max(h[0], int(p.prefs.I("nobefore"))), min(h[1], int(p.prefs.I("noafter")))
		if p.off(x) != "" || b < a {
			a, b = 0, 0
		}
		r := Row{"Date": x.Format("2006-01-02"), "Name": x.Format("Mon"), "Day": x.Day(), "Today": x.Equal(t), "Off": p.off(x), "Blocks": p.layout(os, x), "Bars": bars, "Open": float64(a) / 14.4, "Shut": float64(b-a) / 14.4}
		if zn := z(x).String(); zn != p.home.String() {
			r["Zone"] = city(zn)
		}
		if x.Equal(t) {
			l := p.local(p.now)
			r["Now"] = float64(l.Hour()*60+l.Minute()) / 14.4
		}
		cols = append(cols, r)
	}
	step := n
	last := from.AddDate(0, 0, n-1)
	title := from.Format("2 January") + " – " + last.Format("2 January 2006")
	if n == 1 {
		title = d.Format("Monday, 2 January 2006")
	} else if from.Month() == last.Month() {
		title = from.Format("2") + " – " + last.Format("2 January 2006")
	}
	hours := []string{}
	for h := range 24 {
		hours = append(hours, fmt.Sprintf("%02d:00", h))
	}
	on := "week"
	if n == 1 {
		on = "day"
	}
	return c.Render("week", Row{"Title": "Calendar", "On": on, "Range": title, "Cols": cols, "Hours": hours, "N": n, "Whole": whole, "Day": d.Format("2006-01-02"), "Prev": from.AddDate(0, 0, -step).Format("2006-01-02"), "Next": from.AddDate(0, 0, step).Format("2006-01-02"), "Home": city(p.home.String())})
}

func (s *service) month(c *ctx) error {
	p, err := s.me(c)
	if err != nil {
		return err
	}
	d := p.today()
	if x, e := time.Parse("2006-01-02", c.F("day")); e == nil && x.Year() > 1900 && x.Year() < 2200 {
		d = x
	}
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	from := first.AddDate(0, 0, -(int(first.Weekday())+6)%7)
	z := p.zones()
	os, err := s.occs(s.a.DB, p, cal.Midnight(from, z), cal.Midnight(from.AddDate(0, 0, 42), z))
	if err != nil {
		return err
	}
	weeks := [][]Row{}
	for i := range 42 {
		x := from.AddDate(0, 0, i)
		if i%7 == 0 {
			if i > 28 && x.Month() != d.Month() {
				break
			}
			weeks = append(weeks, nil)
		}
		list, more := []Row{}, 0
		for _, o := range os {
			on := !o.Start.Before(cal.Midnight(x, z)) && o.Start.Before(cal.Midnight(x.AddDate(0, 0, 1), z))
			if o.Days > 0 {
				w, _ := cal.Parse(o.Local)
				on = !x.Before(w) && x.Before(w.AddDate(0, 0, o.Days))
			}
			if on && len(list) == 4 {
				more++
			} else if on {
				list = append(list, p.brief(o, x))
			}
		}
		weeks[len(weeks)-1] = append(weeks[len(weeks)-1], Row{"Day": x.Day(), "Date": x.Format("2006-01-02"), "Other": x.Month() != d.Month(), "Today": x.Equal(p.today()), "Off": p.off(x), "List": list, "More": more})
	}
	return c.Render("month", Row{"Title": "Calendar", "Range": d.Format("January 2006"), "Weeks": weeks, "Day": d.Format("2006-01-02"), "Prev": first.AddDate(0, -1, 0).Format("2006-01-02"), "Next": first.AddDate(0, 1, 0).Format("2006-01-02")})
}

// hoursJSON writes working hours for the database.
func hoursJSON(h [7][2]int) string { b, _ := json.Marshal(h); return string(b) }

// reminds lists the choices for a reminder, including an unusual one that is already set.
func reminds(now int, entry bool) []Row {
	out := []Row{}
	add := func(v int, t string) { out = append(out, Row{"V": v, "T": t, "On": v == now}) }
	if entry {
		add(-1, "As in my settings")
	}
	add(-2, "None")
	ms := []int{0, 5, 10, 15, 30, 60, 120, 1440}
	if now >= 0 && !slices.Contains(ms, now) {
		ms = append(ms, now)
		slices.Sort(ms)
	}
	for _, m := range ms {
		if m == 0 {
			add(0, "At the start")
		} else {
			add(m, span(m)+" before")
		}
	}
	return out
}
