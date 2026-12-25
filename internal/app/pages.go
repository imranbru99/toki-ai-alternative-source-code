package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,48}[a-z0-9]$`)

var errTaken = platform.UserError("That time was just taken. Please choose another one.")

func lengths(r Row) []int {
	out := []int{}
	for _, x := range strings.Split(r.S("lengths"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n >= 5 && n <= 480 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func (s *service) pageRoutes() {
	a := s.a
	a.Member("GET /app/pages", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT p.*,(SELECT COUNT(*) FROM bookings b WHERE b.page_id=p.id AND b.state='booked' AND b.start>?) AS coming FROM pages p WHERE workspace_id=? AND user_id=? ORDER BY id", p.now.Unix(), p.ws, p.uid)
		if err != nil {
			return err
		}
		bs, err := a.DB.All("SELECT * FROM bookings WHERE workspace_id=? AND user_id=? AND start>? ORDER BY start LIMIT 100", p.ws, p.uid, p.now.Unix()-7*86400)
		if err != nil {
			return err
		}
		for _, b := range bs {
			b["When"] = p.gap(cal.Span{Start: time.Unix(b.I("start"), 0), End: time.Unix(b.I("start")+b.I("minutes")*60, 0)})
			b["Over"] = b.I("start") < p.now.Unix()
		}
		return c.Render("pages", Row{"Title": "Booking pages", "Pages": ps, "Bookings": bs, "Base": a.Cfg.BaseURL})
	})
	form := func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		r := Row{"title": "", "slug": "", "lengths": "30", "before": 0, "after": 10, "notice": 4, "ahead": 30, "per_day": 4, "step": 30, "active": int64(1)}
		if c.R.PathValue("id") != "" {
			if r, err = a.DB.One("SELECT * FROM pages WHERE id=? AND workspace_id=? AND user_id=?", c.ID("id"), p.ws, p.uid); err != nil {
				return err
			} else if r == nil {
				return platform.ErrNotFound
			}
		}
		return c.Render("page_form", Row{"Title": "Booking page", "P": r, "Base": a.Cfg.BaseURL, "Hours": hoursText(p.hours)})
	}
	a.Member("GET /app/pages/add", "editor", form)
	a.Member("GET /app/pages/{id}", "editor", form)
	save := func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		num := func(k string, lo, hi int, name string) int {
			n, x := strconv.Atoi(c.F(k))
			if (x != nil || n < lo || n > hi) && err == nil {
				err = platform.UserError(fmt.Sprintf("%s must be between %d and %d.", name, lo, hi))
			}
			return n
		}
		r := Row{"title": cal.Clean(c.F("title"), 120), "slug": strings.ToLower(c.F("slug")), "about": platform.Trunc(2000, c.F("about")), "place": cal.Clean(c.F("place"), 200), "lengths": c.F("lengths"),
			"before": num("before", 0, 240, "The time before"), "after": num("after", 0, 240, "The time after"), "notice": num("notice", 0, 720, "The notice"), "ahead": num("ahead", 1, 180, "The number of days ahead"), "per_day": num("per_day", 0, 50, "The limit for a day"), "step": num("step", 5, 240, "The distance between starts"), "active": 0}
		if err != nil {
			return err
		}
		if c.F("active") != "" {
			r["active"] = 1
		}
		if r.S("title") == "" {
			return platform.UserError("Give the page a title.")
		}
		if !slugRe.MatchString(r.S("slug")) {
			return platform.UserError("The address needs 4 to 50 small letters, digits or hyphens.")
		}
		ls := lengths(r)
		if len(ls) == 0 || len(ls) > 5 {
			return platform.UserError("Enter one to five lengths between 5 and 480 minutes, such as 30, 60.")
		}
		r["lengths"] = strings.Trim(strings.Join(strings.Fields(fmt.Sprint(ls)), ", "), "[]")
		id := c.ID("id")
		err = s.write(func(q query) error {
			if x, err := one(q, "SELECT id FROM pages WHERE slug=? AND id<>?", r.S("slug"), id); err != nil || x != nil {
				if err == nil {
					err = platform.UserError("That address is already used. Choose another one.")
				}
				return err
			}
			if id == 0 {
				lim, ok := a.PlanOf(c.WS).Limits["pages"]
				if n, err := one(q, "SELECT COUNT(*) AS n FROM pages WHERE workspace_id=?", p.ws); err != nil || ok && lim >= 0 && n.I("n") >= lim {
					if err == nil {
						err = platform.UserError(fmt.Sprintf("Your plan includes %d booking pages for the workspace. Remove one or upgrade.", lim))
					}
					return err
				}
				_, err := q.Exec("INSERT INTO pages(workspace_id,user_id,slug,title,about,place,lengths,before,after,notice,ahead,per_day,step,active,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", p.ws, p.uid, r["slug"], r["title"], r["about"], r["place"], r["lengths"], r["before"], r["after"], r["notice"], r["ahead"], r["per_day"], r["step"], r["active"], platform.Now())
				return err
			}
			res, err := q.Exec("UPDATE pages SET slug=?,title=?,about=?,place=?,lengths=?,before=?,after=?,notice=?,ahead=?,per_day=?,step=?,active=? WHERE id=? AND workspace_id=? AND user_id=?", r["slug"], r["title"], r["about"], r["place"], r["lengths"], r["before"], r["after"], r["notice"], r["ahead"], r["per_day"], r["step"], r["active"], id, p.ws, p.uid)
			if err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					err = platform.ErrNotFound
				}
			}
			return err
		})
		if err != nil {
			return err
		}
		return c.Go("/app/pages", "Booking page saved.")
	}
	a.Member("POST /app/pages", "editor", save)
	a.Member("POST /app/pages/{id}", "editor", save)
	a.Member("POST /app/pages/{id}/remove", "editor", func(c *ctx) error {
		n, err := a.DB.Changed("DELETE FROM pages WHERE id=? AND workspace_id=? AND user_id=?", c.ID("id"), c.WSID(), c.UID())
		if err != nil {
			return err
		} else if n == 0 {
			return platform.ErrNotFound
		}
		return c.Go("/app/pages", "The page is gone. Meetings that were already booked stay in your calendar.")
	})

	a.Public("GET /b/{slug}", s.bookPage)
	a.Public("POST /b/{slug}", s.book)
	a.Public("GET /booking/{token}", s.bookingPage)
	a.Public("GET /booking/{token}/invite.ics", func(c *ctx) error {
		b, p, err := s.booking(c)
		if err != nil {
			return err
		}
		if b.S("state") != "booked" {
			return platform.ErrNotFound
		}
		t := time.Unix(b.I("start"), 0).UTC()
		e := cal.Event{UID: "booking-" + platform.Hash(b.S("token"))[:24], Title: b.S("title") + " with " + p.Name, Place: b.S("place"), Zone: "UTC", Start: cal.Wall(t).Format(cal.Local), Minutes: int(b.I("minutes"))}
		return ics(c.W, "booking.ics", cal.WriteICS("Booking", []cal.Event{e}, false, p.now))
	})
	a.Public("POST /booking/{token}/cancel", func(c *ctx) error {
		b, p, err := s.booking(c)
		if err != nil {
			return err
		}
		to := "/booking/" + c.R.PathValue("token")
		err = s.write(func(q query) error {
			res, err := q.Exec("UPDATE bookings SET state='cancelled' WHERE id=? AND state='booked' AND start>?", b.I("id"), p.now.Unix())
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return platform.UserError("This booking can no longer be cancelled here.")
			}
			e, err := s.entry(q, p, b.I("entry_id"))
			if err == platform.ErrNotFound {
				return nil
			} else if err != nil {
				return err
			}
			e.Gone = true
			_, err = s.put(q, p, e, newRev())
			return err
		})
		var ue platform.UserError
		if errors.As(err, &ue) {
			return c.Fail(to, ue.Error())
		} else if err != nil {
			return err
		}
		when := p.gap(cal.Span{Start: time.Unix(b.I("start"), 0), End: time.Unix(b.I("start")+b.I("minutes")*60, 0)})
		msg := answer{Text: b.S("name") + " cancelled “" + b.S("title") + "”, " + when + ". It is no longer in your calendar."}
		_ = s.tell(p, msg, "booking")
		a.Notify(p.uid, b.S("name")+" cancelled "+when, "/app/pages")
		s.send(p, msg)
		return c.Go(to, "The booking was cancelled.")
	})
}

// page loads an active booking page and the person behind it.
func (s *service) page(q query, slug string) (Row, *person, error) {
	r, err := one(q, "SELECT * FROM pages WHERE slug=? AND active=1", strings.ToLower(slug))
	if err != nil || r == nil {
		if err == nil {
			err = platform.ErrNotFound
		}
		return nil, nil, err
	}
	p, err := s.person(q, r.I("workspace_id"), r.I("user_id"))
	if err == nil && (p == nil || p.Role == "viewer") {
		err = platform.ErrNotFound
	}
	return r, p, err
}

// slots lists the starts that a stranger can book. skip is an entry that will be moved away.
func (s *service) slots(q query, r Row, p *person, minutes int, skip int64) ([]time.Time, error) {
	from, to := p.today(), p.today().AddDate(0, 0, int(r.I("ahead")))
	z := p.zones()
	os, err := s.occs(q, p, cal.Midnight(from, z).AddDate(0, 0, -1), cal.Midnight(to, z).AddDate(0, 0, 2))
	if err != nil {
		return nil, err
	}
	os = slices.DeleteFunc(os, func(o cal.Occ) bool { return o.Event.ID == skip })
	taken := cal.Busy(os)
	// a meeting that was booked keeps the space of its page, also against other pages
	bs, err := rows(q, "SELECT b.entry_id,p.before,p.after FROM bookings b JOIN pages p ON p.id=b.page_id WHERE b.workspace_id=? AND b.user_id=? AND b.state='booked' AND b.start>?", p.ws, p.uid, p.now.Unix()-2*86400)
	if err != nil {
		return nil, err
	}
	pad := map[int64]Row{}
	for _, b := range bs {
		pad[b.I("entry_id")] = b
	}
	for _, o := range os {
		if b := pad[o.Event.ID]; b != nil {
			t := o.Taken()
			taken = append(taken, cal.Span{Start: t.Start.Add(-time.Duration(b.I("before")) * time.Minute), End: t.End.Add(time.Duration(b.I("after")) * time.Minute)})
		}
	}
	day := map[string]int64{}
	if r.I("per_day") > 0 {
		bs, err := rows(q, "SELECT start FROM bookings WHERE page_id=? AND state='booked' AND entry_id<>? AND start>?", r.I("id"), skip, p.now.Unix()-2*86400)
		if err != nil {
			return nil, err
		}
		for _, b := range bs {
			day[p.local(time.Unix(b.I("start"), 0)).Format("2006-01-02")]++
		}
	}
	long, step := time.Duration(minutes)*time.Minute, time.Duration(max(5, r.I("step")))*time.Minute
	before, after := time.Duration(r.I("before"))*time.Minute, time.Duration(r.I("after"))*time.Minute
	soon := p.now.Add(time.Duration(r.I("notice")) * time.Hour)
	out := []time.Time{}
	for _, o := range p.open(from, to, "") {
		for t := o.Start; !t.Add(long).After(o.End); t = t.Add(step) {
			w := cal.Span{Start: t.Add(-before), End: t.Add(long + after)}
			if t.Before(soon) || !t.After(p.now) || r.I("per_day") > 0 && day[p.local(t).Format("2006-01-02")] >= r.I("per_day") || slices.ContainsFunc(taken, w.Overlaps) {
				continue
			}
			out = append(out, t)
		}
	}
	return out, nil
}

// visitor returns the time zone in which a stranger wants to see times.
func visitor(c *ctx, p *person) *time.Location {
	if z := c.F("zone"); cal.ValidZone(z) && len(z) < 60 {
		return cal.Zone(z)
	}
	return p.home
}

func zonesFor(z ...string) []string {
	out := []string{}
	for _, x := range append(z, zoneList...) {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func (s *service) bookPage(c *ctx) error {
	if !s.a.Allow("page:"+c.IP(), 60, time.Minute) {
		return platform.UserError("Too many requests. Please wait a minute.")
	}
	r, p, err := s.page(s.a.DB, c.R.PathValue("slug"))
	if err != nil {
		return err
	}
	ls := lengths(r)
	m := ls[0]
	if n, e := strconv.Atoi(c.F("minutes")); e == nil && slices.Contains(ls, n) {
		m = n
	}
	skip, move := int64(0), c.F("move")
	if move != "" {
		b, err := s.a.DB.One("SELECT * FROM bookings WHERE token=? AND page_id=? AND state='booked' AND start>?", move, r.I("id"), p.now.Unix())
		if err != nil {
			return err
		} else if b == nil {
			return platform.ErrNotFound
		}
		skip, m = b.I("entry_id"), int(b.I("minutes"))
	}
	ts, err := s.slots(s.a.DB, r, p, m, skip)
	if err != nil {
		return err
	}
	z := visitor(c, p)
	days := []Row{}
	for _, t := range ts {
		l := t.In(z)
		k := l.Format("2006-01-02")
		if n := len(days); n == 0 || days[n-1].S("K") != k {
			days = append(days, Row{"K": k, "Name": l.Format("Monday"), "Date": l.Format("2 January"), "Times": []Row{}})
		}
		d := days[len(days)-1]
		d["Times"] = append(d["Times"].([]Row), Row{"T": l.Format("15:04"), "U": t.Unix()})
	}
	out := Row{"Title": r.S("title") + " with " + p.Name, "Host": p.Name, "P": Row{"title": r["title"], "about": r["about"], "place": r["place"], "slug": r["slug"]}, "Lengths": ls, "Minutes": m, "Days": days, "Zone": z.String(), "ZoneName": city(z.String()), "Zones": zonesFor(p.home.String(), z.String()), "Asked": c.F("zone") != "", "Move": move}
	if u, e := strconv.ParseInt(c.F("start"), 10, 64); e == nil && slices.ContainsFunc(ts, func(t time.Time) bool { return t.Unix() == u }) {
		l := time.Unix(u, 0).In(z)
		out["Start"], out["Picked"] = u, l.Format("Monday 2 January 2006, 15:04")+"–"+l.Add(time.Duration(m)*time.Minute).Format("15:04")
	}
	return c.Render("book", out)
}

func (s *service) book(c *ctx) error {
	slug := c.R.PathValue("slug")
	move := c.F("move")
	name, email, note := cal.Clean(c.F("name"), 80), strings.ToLower(c.F("email")), platform.Trunc(1000, c.F("note"))
	z := c.F("zone")
	if !cal.ValidZone(z) || len(z) > 60 {
		z = ""
	}
	back := func(err error) error {
		var ue platform.UserError
		if !errors.As(err, &ue) {
			return err
		}
		v := url.Values{"minutes": {c.F("minutes")}, "zone": {z}}
		if move != "" {
			v.Set("move", move)
		}
		if err != errTaken {
			v.Set("start", c.F("start"))
		}
		return c.Fail("/b/"+url.PathEscape(slug)+"?"+v.Encode(), ue.Error())
	}
	if c.F("website") != "" { // a field that people do not see
		return platform.ErrNotFound
	}
	if !s.a.Allow("book:"+c.IP(), 20, time.Hour) || !s.a.Allow("bookpage:"+slug, 120, time.Hour) {
		return platform.UserError("Too many bookings from here. Please try again later.")
	}
	if move == "" {
		if ad, err := mail.ParseAddress(email); err != nil || ad.Address != email || len(email) > 200 || name == "" {
			return back(platform.UserError("Enter your name and a valid email address."))
		}
	}
	m, e1 := strconv.Atoi(c.F("minutes"))
	u, e2 := strconv.ParseInt(c.F("start"), 10, 64)
	if e1 != nil || e2 != nil {
		return back(platform.UserError("Choose a time first."))
	}
	var p *person
	var r, b Row
	token := platform.Token(24)
	var entryID int64
	err := s.write(func(q query) error {
		var err error
		if r, p, err = s.page(q, slug); err != nil {
			return err
		}
		skip := int64(0)
		if move != "" {
			if b, err = one(q, "SELECT * FROM bookings WHERE token=? AND page_id=? AND state='booked' AND start>?", move, r.I("id"), p.now.Unix()); err != nil {
				return err
			} else if b == nil {
				return platform.ErrNotFound
			}
			m, skip = int(b.I("minutes")), b.I("entry_id")
		} else if !slices.Contains(lengths(r), m) {
			return platform.UserError("Choose one of the lengths.")
		}
		ts, err := s.slots(q, r, p, m, skip)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(ts, func(t time.Time) bool { return t.Unix() == u }) {
			return errTaken
		}
		l := p.local(time.Unix(u, 0))
		start, zone := cal.Wall(l).Format(cal.Local), l.Location().String()
		if move != "" {
			e, err := s.entry(q, p, skip)
			if err != nil {
				return err
			}
			e.Start, e.Zone = start, zone
			if e, err = s.put(q, p, e, newRev()); err != nil {
				return err
			}
			token, entryID = move, e.ID
			_, err = q.Exec("UPDATE bookings SET start=? WHERE id=?", u, b.I("id"))
			return err
		}
		if n, err := one(q, "SELECT COUNT(*) AS n FROM bookings WHERE page_id=? AND email=? AND state='booked' AND start>?", r.I("id"), email, p.now.Unix()); err != nil || n.I("n") >= 5 {
			if err == nil {
				err = platform.UserError("There are already five bookings with this address. Cancel one first.")
			}
			return err
		}
		notes := "Booked by " + name + " <" + email + ">"
		if note != "" {
			notes += "\n\n" + note
		}
		n := cal.Event{UID: platform.Token(12) + "@calendar", Title: name + ": " + r.S("title"), Place: r.S("place"), Notes: notes, Zone: zone, Start: start, Minutes: m, Remind: -1, Source: "booking", Ex: map[string]cal.Change{}}
		done, err := s.apply(q, p, []cal.Pair{{New: &n}})
		if err != nil {
			return err
		}
		entryID = done[0].New.ID
		o, _ := done[0].New.Find("", p.zones())
		cb, _ := json.Marshal([]choice{{Label: p.when(o), After: []side{p.side(o, false)}, Notes: []string{"Booked on your page. If you undo this, the guest is told by email."}}})
		ab, _ := json.Marshal(applied{Pairs: done})
		if _, err := q.Exec("INSERT INTO changes(workspace_id,user_id,kind,words,via,state,choices,applied,created_at,decided_at) VALUES(?,?,'add',?,'booking','done',?,?,?,?)", p.ws, p.uid, "Booked on “"+r.S("title")+"”", string(cb), string(ab), p.now.Unix(), p.now.Unix()); err != nil {
			return err
		}
		if z == "" {
			z = zone
		}
		_, err = q.Exec("INSERT INTO bookings(workspace_id,user_id,page_id,entry_id,title,start,minutes,name,email,note,zone,token,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", p.ws, p.uid, r.I("id"), entryID, r.S("title"), u, m, name, email, note, z, token, p.now.Unix())
		return err
	})
	if err != nil {
		return back(err)
	}
	b, err = s.a.DB.One("SELECT * FROM bookings WHERE token=?", token)
	if err != nil || b == nil {
		return err
	}
	word := "booked"
	if move != "" {
		word = "moved"
	}
	s.mailGuest(p, b, word)
	when := p.gap(cal.Span{Start: time.Unix(u, 0), End: time.Unix(u+int64(m)*60, 0)})
	msg := answer{Text: b.S("name") + " " + word + " “" + b.S("title") + "”.", Items: []item{{A: b.S("name") + ": " + b.S("title"), B: when, Href: fmt.Sprintf("/app/entries/%d", entryID)}}}
	_ = s.tell(p, msg, "booking")
	s.a.Notify(p.uid, b.S("name")+" "+word+" "+when, fmt.Sprintf("/app/entries/%d", entryID))
	s.send(p, msg)
	s.refresh(p)
	return c.Go("/booking/"+token, "")
}

func (s *service) mailGuest(p *person, b Row, what string) {
	l := time.Unix(b.I("start"), 0).In(cal.Zone(b.S("zone")))
	when := l.Format("Monday 2 January 2006, 15:04") + " (" + city(b.S("zone")) + " time)"
	text := map[string]string{
		"booked":    "Your meeting is booked.",
		"moved":     "Your meeting has a new time.",
		"cancelled": "Your meeting was cancelled by " + p.Name + ".",
		"again":     "Your meeting takes place after all.",
	}[what]
	subject := map[string]string{"booked": "Booked", "moved": "New time", "cancelled": "Cancelled", "again": "Booked"}[what] + ": " + b.S("title") + " with " + p.Name
	body := fmt.Sprintf("%s\n\n%s with %s\n%s\n%d minutes\n", text, b.S("title"), p.Name, when, b.I("minutes"))
	if what != "cancelled" {
		body += "\nSee, move or cancel it here:\n" + s.a.Cfg.BaseURL + "/booking/" + b.S("token") + "\n"
	}
	s.a.MailPrivate(b.S("email"), subject, body)
}

// guest keeps a booking in step with its entry after the host changed the calendar.
func (s *service) guest(p *person, entryID int64) {
	b, err := s.a.DB.One("SELECT * FROM bookings WHERE entry_id=? AND workspace_id=? AND user_id=? ORDER BY id DESC LIMIT 1", entryID, p.ws, p.uid)
	if err != nil || b == nil {
		return
	}
	e, err := s.entry(s.a.DB, p, entryID)
	if err != nil {
		return
	}
	o, ok := e.Find("", p.zones())
	what := ""
	switch {
	case (e.Gone || !ok) && b.S("state") == "booked":
		what = "cancelled"
		_, err = s.a.DB.Run("UPDATE bookings SET state='cancelled' WHERE id=?", b.I("id"))
	case ok && (b.S("state") != "booked" || o.Start.Unix() != b.I("start") || int64(o.Minutes) != b.I("minutes")):
		what = "moved"
		if b.S("state") != "booked" {
			what = "again"
		}
		_, err = s.a.DB.Run("UPDATE bookings SET state='booked',start=?,minutes=? WHERE id=?", o.Start.Unix(), o.Minutes, b.I("id"))
	}
	if err != nil || what == "" || b.I("start") < p.now.Unix() && (!ok || o.Start.Before(p.now)) {
		return
	}
	if b, err = s.a.DB.One("SELECT * FROM bookings WHERE id=?", b.I("id")); err == nil && b != nil {
		s.mailGuest(p, b, what)
	}
}

func (s *service) booking(c *ctx) (Row, *person, error) {
	c.W.Header().Set("Referrer-Policy", "no-referrer")
	b, err := s.a.DB.One("SELECT b.*,p.slug,p.place,p.active FROM bookings b LEFT JOIN pages p ON p.id=b.page_id WHERE b.token=?", c.R.PathValue("token"))
	if err != nil || b == nil {
		if err == nil {
			err = platform.ErrNotFound
		}
		return nil, nil, err
	}
	p, err := s.person(s.a.DB, b.I("workspace_id"), b.I("user_id"))
	if err == nil && p == nil {
		err = platform.ErrNotFound
	}
	return b, p, err
}

func (s *service) bookingPage(c *ctx) error {
	b, p, err := s.booking(c)
	if err != nil {
		return err
	}
	l := time.Unix(b.I("start"), 0).In(cal.Zone(b.S("zone")))
	return c.Render("booking", Row{"Title": b.S("title") + " with " + p.Name, "Host": p.Name, "When": l.Format("Monday 2 January 2006, 15:04") + "–" + l.Add(time.Duration(b.I("minutes"))*time.Minute).Format("15:04"), "Zone": city(b.S("zone")), "State": b.S("state"), "Over": b.I("start") < p.now.Unix(), "Name": b.S("name"), "Place": b.S("place"), "Token": b.S("token"), "Slug": b.S("slug"), "CanMove": b.I("active") == 1, "Meeting": b.S("title"), "TZ": b.S("zone")})
}
