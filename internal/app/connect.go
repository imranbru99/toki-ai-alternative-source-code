package app

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

// clockValue reads 09:30 as minutes. An empty value gives none.
func clockValue(v string, none int) (int, error) {
	if v == "" {
		return none, nil
	}
	if v == "24:00" {
		return 1440, nil
	}
	t, err := time.Parse("15:04", v)
	if err != nil {
		return 0, platform.UserError("Enter times as 09:30.")
	}
	return t.Hour()*60 + t.Minute(), nil
}

func clockText(m int64, none int64) string {
	if m == none {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

func (s *service) settingRoutes() {
	a := s.a
	a.Member("GET /app/hours", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		days := []Row{}
		for k := range 7 {
			d := (k + 1) % 7
			h := p.hours[d]
			r := Row{"N": d, "Name": time.Weekday(d).String(), "On": h[1] > h[0], "From": "09:00", "To": "17:00"}
			if h[1] > h[0] {
				r["From"], r["To"] = clockText(int64(h[0]), -1), clockText(int64(min(h[1], 1439)), -1)
			}
			days = append(days, r)
		}
		x := p.prefs
		trips := []Row{}
		for _, t := range p.trips {
			trips = append(trips, Row{"ID": t.ID, "City": t.City, "Zone": t.Zone, "First": t.First, "Last": t.Last, "Over": t.Last < p.today().Format("2006-01-02")})
		}
		return c.Render("hours", Row{"Title": "Hours and habits", "Days": days, "Set": Row{
			"nobefore": clockText(x.I("nobefore"), 0), "noafter": clockText(x.I("noafter"), 1440), "lunch_from": clockText(x.I("lunch_from"), 0), "lunch_to": clockText(x.I("lunch_to"), 0),
			"buffer": x["buffer"], "usual": x["usual"], "remind": x["remind"], "share": x["share"], "brief": x["brief"],
		}, "Reminds": reminds(int(x.I("remind")), false), "Trips": trips, "Zones": zonesFor(p.home.String()), "Home": p.home.String(), "Off": p.closed})
	})
	a.Member("POST /app/hours", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		clock := func(k string, none int) int {
			n, e := clockValue(c.F(k), none)
			if e != nil && err == nil {
				err = e
			}
			return n
		}
		num := func(k string, lo, hi int, name string) int {
			n, e := strconv.Atoi(c.F(k))
			if (e != nil || n < lo || n > hi) && err == nil {
				err = platform.UserError(fmt.Sprintf("%s must be between %d and %d.", name, lo, hi))
			}
			return n
		}
		var h [7][2]int
		for d := range 7 {
			if c.F(fmt.Sprintf("on%d", d)) == "" {
				continue
			}
			h[d] = [2]int{clock(fmt.Sprintf("from%d", d), 0), clock(fmt.Sprintf("to%d", d), 0)}
			if h[d][1] == 23*60+59 {
				h[d][1] = 1440
			}
			if h[d][1] <= h[d][0] && err == nil {
				err = platform.UserError(time.Weekday(d).String() + " must end after it starts.")
			}
		}
		b, e, l, m := clock("nobefore", 0), clock("noafter", 1440), clock("lunch_from", 0), clock("lunch_to", 0)
		buf, usual, remind := num("buffer", 0, 240, "The time between meetings"), num("usual", 5, 600, "The usual length"), num("remind", -2, 10080, "The reminder")
		if err != nil {
			return err
		}
		if b >= e {
			return platform.UserError("The earliest start must be before the latest end.")
		}
		if m < l {
			return platform.UserError("The break must end after it starts.")
		}
		brief := c.F("brief")
		if _, err := clockValue(brief, 0); err != nil {
			return err
		}
		share := c.F("share")
		if !slices.Contains([]string{"busy", "details", "none"}, share) {
			return platform.UserError("Choose what colleagues see.")
		}
		z := c.F("zone")
		if !cal.ValidZone(z) {
			return platform.UserError("Choose a time zone from the list.")
		}
		if _, err := a.DB.Run("UPDATE prefs SET hours=?,nobefore=?,noafter=?,lunch_from=?,lunch_to=?,buffer=?,usual=?,remind=?,share=?,brief=? WHERE workspace_id=? AND user_id=?", hoursJSON(h), b, e, l, m, buf, usual, remind, share, brief, p.ws, p.uid); err != nil {
			return err
		}
		if _, err := a.DB.Run("UPDATE users SET timezone=? WHERE id=?", z, p.uid); err != nil {
			return err
		}
		return c.Go("/app/hours", "Saved.")
	})
	a.Member("POST /app/trips", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		x, e1 := time.Parse("2006-01-02", c.F("first"))
		y, e2 := time.Parse("2006-01-02", c.F("last"))
		z := c.F("zone")
		if e1 != nil || e2 != nil || y.Before(x) || y.Sub(x) > 366*24*time.Hour || !cal.ValidZone(z) {
			return platform.UserError("Choose a time zone, a first and a last day.")
		}
		name := cal.Clean(c.F("city"), 60)
		if name == "" {
			name = city(z)
		}
		return s.toCard(c, p, "trip", "Trip added with the form", []choice{p.tripCard(trip{City: name, Zone: z, First: c.F("first"), Last: c.F("last")})})
	})
	a.Member("POST /app/trips/{id}/remove", "viewer", func(c *ctx) error {
		n, err := a.DB.Changed("DELETE FROM trips WHERE id=? AND workspace_id=? AND user_id=?", c.ID("id"), c.WSID(), c.UID())
		if err != nil {
			return err
		} else if n == 0 {
			return platform.ErrNotFound
		}
		return c.Go("/app/hours", "The trip was removed.")
	})
	a.Member("GET /app/connect", "viewer", func(c *ctx) error { return s.connectPage(c, Row{}) })
	a.Member("POST /app/feed", "viewer", func(c *ctx) error {
		if _, err := s.me(c); err != nil {
			return err
		}
		if c.F("do") == "off" {
			if _, err := a.DB.Run("UPDATE prefs SET feed_hash='',feed_at=0 WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()); err != nil {
				return err
			}
			return c.Go("/app/connect", "The address no longer works.")
		}
		mode := "full"
		if c.F("mode") == "busy" {
			mode = "busy"
		}
		t := platform.Token(24)
		if _, err := a.DB.Run("UPDATE prefs SET feed_hash=?,feed_mode=?,feed_at=? WHERE workspace_id=? AND user_id=?", platform.Hash(t), mode, platform.Now(), c.WSID(), c.UID()); err != nil {
			return err
		}
		return s.connectPage(c, Row{"Feed": a.Cfg.BaseURL + "/feed/" + t + ".ics"})
	})
	a.Public("GET /feed/{file}", func(c *ctx) error {
		t, ok := strings.CutSuffix(c.R.PathValue("file"), ".ics")
		if !ok || len(t) != 48 {
			return platform.ErrNotFound
		}
		r, err := a.DB.One("SELECT * FROM prefs WHERE feed_hash=?", platform.Hash(t))
		if err != nil {
			return err
		} else if r == nil {
			return platform.ErrNotFound
		}
		if !a.Allow("feed:"+r.S("feed_hash"), 30, time.Minute) {
			c.W.Header().Set("Retry-After", "60")
			c.W.WriteHeader(429)
			return nil
		}
		p, err := s.person(a.DB, r.I("workspace_id"), r.I("user_id"))
		if err != nil {
			return err
		} else if p == nil {
			return platform.ErrNotFound
		}
		es, err := s.events(a.DB, p, p.now.AddDate(0, -6, 0), p.now.AddDate(3, 0, 0))
		if err != nil {
			return err
		}
		busy := r.S("feed_mode") != "full"
		name := p.Name
		if busy {
			name += " (busy times)"
		}
		return ics(c.W, "calendar.ics", cal.WriteICS(name, es, busy, p.now))
	})
	a.Member("POST /app/import", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		if !a.Allow(fmt.Sprintf("import:%d", p.uid), 20, time.Hour) {
			return platform.UserError("Too many imports. Please try again later.")
		}
		f, _, err := c.R.FormFile("file")
		if err != nil {
			return platform.UserError("Choose an .ics file of at most 3 MB.")
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, cal.MaxFile+1))
		if err != nil {
			return platform.UserError("The file could not be read.")
		}
		im, err := cal.ReadICS(b, p.home.String())
		if err != nil {
			return platform.UserError(err.Error())
		}
		x, err := s.planImport(p, im)
		if err != nil {
			return err
		}
		return s.toCard(c, p, "import", "Import of a calendar file", []choice{x})
	})
	a.Member("POST /app/mykeys", "viewer", func(c *ctx) error {
		if _, err := s.me(c); err != nil {
			return err
		}
		name, scope := cal.Clean(c.F("name"), 60), c.F("scope")
		if name == "" || scope != "read" && scope != "write" {
			return platform.UserError("Give the key a name and choose what it may do.")
		}
		if a.DB.Int("SELECT COUNT(*) FROM mykeys WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()) >= 10 {
			return platform.UserError("You can have ten keys. Remove one first.")
		}
		k := "pk_" + platform.Token(24)
		if _, err := a.DB.Insert("mykeys", Row{"workspace_id": c.WSID(), "user_id": c.UID(), "name": name, "prefix": k[:9], "hash": platform.Hash(k), "scope": scope, "created_at": platform.Now()}); err != nil {
			return err
		}
		return s.connectPage(c, Row{"Key": k})
	})
	a.Member("POST /app/mykeys/{id}/remove", "viewer", func(c *ctx) error {
		n, err := a.DB.Changed("DELETE FROM mykeys WHERE id=? AND workspace_id=? AND user_id=?", c.ID("id"), c.WSID(), c.UID())
		if err != nil {
			return err
		} else if n == 0 {
			return platform.ErrNotFound
		}
		return c.Go("/app/connect", "The key no longer works.")
	})
}

func (s *service) connectPage(c *ctx, d Row) error {
	p, err := s.me(c)
	if err != nil {
		return err
	}
	ks, err := s.a.DB.All("SELECT id,name,prefix,scope,last_seen,created_at FROM mykeys WHERE workspace_id=? AND user_id=? ORDER BY id", p.ws, p.uid)
	if err != nil {
		return err
	}
	b, err := s.a.DB.One("SELECT name,mode,chat,chat_name,error,code_until FROM bots WHERE workspace_id=? AND user_id=?", p.ws, p.uid)
	if err != nil {
		return err
	}
	d["Title"], d["Keys"], d["Bot"], d["FeedOn"], d["FeedMode"], d["FeedAt"], d["Base"] = "Connections", ks, b, p.prefs.S("feed_hash") != "", p.prefs.S("feed_mode"), p.prefs.I("feed_at"), s.a.Cfg.BaseURL
	c.W.Header().Set("Cache-Control", "no-store")
	return c.Render("connect", d)
}

// planImport compares a file with the calendar. Entries from bookings are never replaced.
func (s *service) planImport(p *person, im cal.Import) (choice, error) {
	rs, err := s.a.DB.All("SELECT * FROM entries WHERE workspace_id=? AND user_id=?", p.ws, p.uid)
	if err != nil {
		return choice{}, err
	}
	have := map[string]cal.Event{}
	for _, r := range rs {
		have[r.S("uid")] = entry(r)
	}
	c := choice{Label: "Import"}
	add, edit, same := 0, 0, 0
	for _, e := range im.Events {
		old, ok := have[e.UID]
		if !ok {
			add++
			c.Pairs = append(c.Pairs, cal.Pair{New: &e})
		} else {
			if old.Source == "booking" {
				same++
				continue
			}
			e.ID, e.Remind, e.Colour, e.Travel, e.Source = old.ID, old.Remind, old.Colour, old.Travel, old.Source
			x, y := e.Clone(), old.Clone()
			x.Rev, y.Rev = 0, 0
			if fmt.Sprintf("%+v", x) == fmt.Sprintf("%+v", y) {
				same++
				continue
			}
			if old.Gone {
				add++
			} else {
				edit++
			}
			c.Pairs = append(c.Pairs, cal.Pair{Old: &old, New: &e})
		}
		if len(c.After) < 12 {
			if os := e.Between(time.Unix(0, 0).AddDate(-70, 0, 0), time.Unix(1<<33, 0), p.zones(), 1); len(os) > 0 {
				c.After = append(c.After, p.side(os[0], true))
			}
		}
	}
	if len(c.Pairs) == 0 {
		t := "There is nothing new in this file."
		if len(im.Skipped) > 0 {
			t += fmt.Sprintf(" %d entries cannot be read, for example: %s", len(im.Skipped), im.Skipped[0])
		}
		return c, platform.UserError(platform.Trunc(400, t))
	}
	c.Notes = []string{fmt.Sprintf("%d new, %d changed, %d already here.", add, edit, same)}
	if n := len(c.Pairs) - len(c.After); n > 0 {
		c.Notes = append(c.Notes, fmt.Sprintf("The first %d are shown, and %d more follow.", len(c.After), n))
	}
	for n, x := range slices.Concat(im.Skipped, im.Notes) {
		if n == 8 {
			c.Notes = append(c.Notes, fmt.Sprintf("And %d more remarks.", len(im.Skipped)+len(im.Notes)-n))
			break
		}
		if n < len(im.Skipped) {
			x = "Left out: " + x
		}
		c.Notes = append(c.Notes, x)
	}
	return c, nil
}

// personal serves a route for keys that open the calendar of one person.
func (s *service) personal(pattern, scope string, h func(c *ctx, p *person) error) {
	s.a.Mux.HandleFunc(pattern, s.keyed(scope, h))
}

func (s *service) apiRoutes() {
	moment := func(p *person, v string, def time.Time) (time.Time, error) {
		if v == "" {
			return def, nil
		}
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t, nil
		}
		d, err := time.Parse("2006-01-02", v)
		if err != nil || d.Year() < 1900 || d.Year() > 2200 {
			return def, platform.UserError("Write times as 2026-01-31 or 2026-01-31T09:00:00Z.")
		}
		return cal.Midnight(d, p.zones()), nil
	}
	occ := func(o cal.Occ) Row {
		return Row{"id": o.Event.ID, "key": o.Key, "title": o.Title, "place": o.Place, "notes": o.Notes, "start": o.Start.UTC().Format(time.RFC3339), "end": o.End.UTC().Format(time.RFC3339), "zone": o.Zone, "all_day": o.Days > 0, "repeats": o.Event.Rule, "free": o.Event.Free, "private": o.Event.Private, "travel_minutes": o.Event.Travel}
	}
	card := func(ch Row) Row {
		cs := []Row{}
		for n, x := range choices(ch) {
			cs = append(cs, Row{"n": n, "label": x.Label, "before": x.Before, "after": x.After, "notes": append(slices.Clone(x.Notes), x.Clash...)})
		}
		return Row{"id": ch["id"], "state": ch["state"], "choices": cs}
	}
	s.personal("GET /api/v1/me", "read", func(c *ctx, p *person) error {
		return c.JSON(200, Row{"name": p.Name, "workspace": c.WS.S("name"), "zone": p.zones()(p.today()).String(), "now": p.local(p.now).Format(time.RFC3339)})
	})
	s.personal("GET /api/v1/me/entries", "read", func(c *ctx, p *person) error {
		from, err := moment(p, c.F("from"), cal.Midnight(p.today(), p.zones()))
		if err != nil {
			return err
		}
		to, err := moment(p, c.F("to"), from.AddDate(0, 0, 7))
		if err != nil {
			return err
		}
		if !to.After(from) || to.Sub(from) > 370*24*time.Hour {
			return platform.UserError("The period must be positive and at most a year long.")
		}
		os, err := s.occs(s.a.DB, p, from, to)
		if err != nil {
			return err
		}
		out := []Row{}
		for _, o := range os {
			if len(out) < 2000 {
				out = append(out, occ(o))
			}
		}
		return c.JSON(200, Row{"entries": out, "complete": len(out) == len(os)})
	})
	s.personal("GET /api/v1/me/free", "read", func(c *ctx, p *person) error {
		m, err := strconv.Atoi(c.F("minutes"))
		if err != nil || m < 5 || m > 600 {
			return platform.UserError("minutes must be between 5 and 600.")
		}
		from, err := moment(p, c.F("from"), p.now)
		if err != nil {
			return err
		}
		to, err := moment(p, c.F("to"), from.AddDate(0, 0, 7))
		if err != nil {
			return err
		}
		if to.Before(from) || to.Sub(from) > 100*24*time.Hour {
			return platform.UserError("The period must be positive and at most 100 days long.")
		}
		day := func(t time.Time) time.Time {
			l := cal.Wall(p.local(t))
			return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
		}
		gs, err := s.free(s.a.DB, []*person{p}, day(from), day(to), m, "")
		if err != nil {
			return err
		}
		out := []Row{}
		for _, g := range gs {
			out = append(out, Row{"start": g.Start.UTC().Format(time.RFC3339), "end": g.End.UTC().Format(time.RFC3339)})
		}
		return c.JSON(200, Row{"gaps": out})
	})
	s.personal("POST /api/v1/me/say", "write", func(c *ctx, p *person) error {
		var in struct{ Text string }
		if err := readJSON(c, &in); err != nil {
			return err
		}
		an, err := s.hear(c.R.Context(), p, in.Text, "api")
		if err != nil {
			return err
		}
		out := Row{"text": an.Text, "items": an.Items}
		if an.Items == nil {
			out["items"] = []item{}
		}
		if an.Change > 0 {
			ch, err := s.change(s.a.DB, p, an.Change)
			if err != nil {
				return err
			}
			out["change"] = card(ch)
		}
		return c.JSON(200, out)
	})
	s.personal("POST /api/v1/me/changes/{id}", "write", func(c *ctx, p *person) error {
		var in struct {
			Do     string
			Choice *int
		}
		if err := readJSON(c, &in); err != nil {
			return err
		}
		id := c.ID("id")
		var err error
		switch in.Do {
		case "confirm":
			if in.Choice == nil {
				return platform.UserError("Send choice, the number of the possibility.")
			}
			_, err = s.confirm(p, id, *in.Choice)
		case "undo":
			_, err = s.undo(p, id)
		case "drop":
			err = s.drop(p, id)
		default:
			err = platform.UserError("do must be confirm, undo or drop.")
		}
		if err != nil {
			return err
		}
		ch, err := s.change(s.a.DB, p, id)
		if err != nil {
			return err
		}
		return c.JSON(200, card(ch))
	})
}

var errJSON = platform.UserError("Send a JSON object.")

func fail(c *ctx, err error) {
	var ue platform.UserError
	switch {
	case err == nil:
	case errors.As(err, &ue):
		_ = c.JSON(422, Row{"error": ue.Error()})
	case errors.Is(err, platform.ErrNotFound):
		_ = c.JSON(404, Row{"error": "not found"})
	default:
		_ = c.JSON(500, Row{"error": "internal error"})
	}
}
