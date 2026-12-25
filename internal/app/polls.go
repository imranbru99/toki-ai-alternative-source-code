package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

func (s *service) pollRoutes() {
	a := s.a
	a.Member("GET /app/polls", "viewer", func(c *ctx) error {
		ps, err := a.DB.All("SELECT p.*,(SELECT COUNT(*) FROM poll_people x WHERE x.poll_id=p.id) AS people,(SELECT COUNT(*) FROM poll_times t WHERE t.poll_id=p.id) AS times FROM polls p WHERE workspace_id=? AND user_id=? ORDER BY id DESC", c.WSID(), c.UID())
		if err != nil {
			return err
		}
		return c.Render("polls", Row{"Title": "Polls", "Polls": ps})
	})
	a.Member("GET /app/polls/add", "editor", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		m, e := strconv.Atoi(c.F("minutes"))
		if e != nil || m < 5 || m > 600 {
			m = 60
		}
		t := p.today()
		gs, err := s.free(a.DB, []*person{p}, t.AddDate(0, 0, 1), t.AddDate(0, 0, 14), m, "")
		if err != nil {
			return err
		}
		times := []Row{}
		for _, g := range p.spread(gs, 12) {
			l := p.local(g.Start)
			times = append(times, Row{"V": cal.Wall(l).Format(cal.Local), "T": l.Format("Mon 2 Jan, 15:04") + "–" + l.Add(time.Duration(m)*time.Minute).Format("15:04"), "On": len(times) < 5})
		}
		return c.Render("poll_form", Row{"Title": "New poll", "Times": times, "Minutes": m, "Meeting": cal.Clean(c.F("title"), 200), "Zone": city(p.zones()(t).String()), "Own": []int{1, 2, 3}})
	})
	a.Member("POST /app/polls", "editor", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		title := cal.Clean(c.F("title"), 200)
		m, e := strconv.Atoi(c.F("minutes"))
		if title == "" || e != nil || m < 5 || m > 600 {
			return platform.UserError("Enter a title and a length between 5 and 600 minutes.")
		}
		at := []int64{}
		for _, v := range append(slices.Clone(c.R.Form["time"]), c.R.Form["own"]...) {
			if v == "" {
				continue
			}
			w, ok := cal.Parse(v)
			if !ok {
				return platform.UserError("One of the times cannot be read.")
			}
			t, _, _ := cal.At(w, p.zones()(w))
			if t.Before(p.now) {
				return platform.UserError("All times must be in the future.")
			}
			if !slices.Contains(at, t.Unix()) {
				at = append(at, t.Unix())
			}
		}
		if len(at) < 2 || len(at) > 20 {
			return platform.UserError("Offer between 2 and 20 times.")
		}
		slices.Sort(at)
		hide := 0
		if c.F("hide") != "" {
			hide = 1
		}
		var id int64
		err = s.write(func(q query) error {
			lim, ok := a.PlanOf(c.WS).Limits["polls"]
			if n, err := one(q, "SELECT COUNT(*) AS n FROM polls WHERE workspace_id=? AND state='open'", p.ws); err != nil || ok && lim >= 0 && n.I("n") >= lim {
				if err == nil {
					err = platform.UserError(fmt.Sprintf("Your plan includes %d open polls for the workspace. Close one or upgrade.", lim))
				}
				return err
			}
			res, err := q.Exec("INSERT INTO polls(workspace_id,user_id,token,title,about,place,minutes,hide,created_at) VALUES(?,?,?,?,?,?,?,?,?)", p.ws, p.uid, platform.Token(12), title, platform.Trunc(2000, c.F("about")), cal.Clean(c.F("place"), 200), m, hide, p.now.Unix())
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
			for _, t := range at {
				if _, err := q.Exec("INSERT INTO poll_times(poll_id,start) VALUES(?,?)", id, t); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/polls/%d", id), "The poll is open. Send the link to everyone who should answer.")
	})
	own := func(c *ctx) (*person, Row, error) {
		p, err := s.me(c)
		if err != nil {
			return nil, nil, err
		}
		r, err := a.DB.One("SELECT * FROM polls WHERE id=? AND workspace_id=? AND user_id=?", c.ID("id"), p.ws, p.uid)
		if err == nil && r == nil {
			err = platform.ErrNotFound
		}
		return p, r, err
	}
	a.Member("GET /app/polls/{id}", "viewer", func(c *ctx) error {
		p, r, err := own(c)
		if err != nil {
			return err
		}
		d, err := s.tally(r, p.local, true)
		if err != nil {
			return err
		}
		for _, t := range d["Times"].([]Row) {
			o := cal.Span{Start: time.Unix(t.I("start"), 0), End: time.Unix(t.I("start")+r.I("minutes")*60, 0)}
			os, err := s.occs(a.DB, p, o.Start.AddDate(0, 0, -1), o.End.AddDate(0, 0, 1))
			if err != nil {
				return err
			}
			for _, x := range os {
				if !x.Event.Free && x.Taken().Overlaps(o) {
					t["Clash"] = x.Title
				}
			}
		}
		d["Title"], d["Poll"], d["Link"] = r.S("title"), r, a.Cfg.BaseURL+"/p/"+r.S("token")
		return c.Render("poll", d)
	})
	a.Member("POST /app/polls/{id}", "editor", func(c *ctx) error {
		p, r, err := own(c)
		if err != nil {
			return err
		}
		to := fmt.Sprintf("/app/polls/%d", r.I("id"))
		switch c.F("do") {
		case "close", "open":
			st := map[string]string{"close": "closed", "open": "open"}[c.F("do")]
			_, err = a.DB.Run("UPDATE polls SET state=? WHERE id=?", st, r.I("id"))
		case "remove":
			_, err = a.DB.Run("DELETE FROM polls WHERE id=?", r.I("id"))
			to = "/app/polls"
		case "choose":
			t, e := a.DB.One("SELECT * FROM poll_times WHERE id=? AND poll_id=?", c.F("time"), r.I("id"))
			if e != nil || t == nil {
				return platform.UserError("Choose one of the times.")
			}
			l := p.local(time.Unix(t.I("start"), 0))
			n := cal.Event{UID: platform.Token(12) + "@calendar", Title: r.S("title"), Place: r.S("place"), Notes: r.S("about"), Zone: l.Location().String(), Start: cal.Wall(l).Format(cal.Local), Minutes: int(r.I("minutes")), Remind: -1, Source: "own"}
			if _, err := a.DB.Run("UPDATE polls SET state='closed',chosen=? WHERE id=?", t.I("id"), r.I("id")); err != nil {
				return err
			}
			return s.toCard(c, p, "add", "Chosen in a poll", []choice{s.fresh(p, n, "", nil)})
		default:
			return platform.ErrNotFound
		}
		if err != nil {
			return err
		}
		return c.Go(to, "Done.")
	})

	a.Public("GET /p/{token}", func(c *ctx) error {
		if !a.Allow("page:"+c.IP(), 60, time.Minute) {
			return platform.UserError("Too many requests. Please wait a minute.")
		}
		r, p, err := s.openPoll(c.R.PathValue("token"))
		if err != nil {
			return err
		}
		z := visitor(c, p)
		d, err := s.tally(r, func(t time.Time) time.Time { return t.In(z) }, !r.B("hide"))
		if err != nil {
			return err
		}
		if x := s.voter(c, r); x != nil {
			v := map[string]string{}
			_ = json.Unmarshal([]byte(x.S("votes")), &v)
			for _, t := range d["Times"].([]Row) {
				t["Mine"] = v[t.S("id")]
			}
			d["Me"] = x.S("name")
		}
		d["Title"], d["Host"], d["Zone"], d["ZoneName"], d["Zones"], d["Asked"] = r.S("title"), p.Name, z.String(), city(z.String()), zonesFor(p.home.String(), z.String()), c.F("zone") != ""
		d["Poll"] = Row{"title": r["title"], "about": r["about"], "place": r["place"], "minutes": r["minutes"], "state": r["state"], "token": r["token"], "hide": r["hide"], "chosen": r["chosen"]}
		return c.Render("vote", d)
	})
	a.Public("POST /p/{token}", func(c *ctx) error {
		r, _, err := s.openPoll(c.R.PathValue("token"))
		if err != nil {
			return err
		}
		if !a.Allow("vote:"+c.IP(), 30, time.Hour) {
			return platform.UserError("Too many answers from here. Please try again later.")
		}
		back := "/p/" + r.S("token")
		if z := c.F("zone"); cal.ValidZone(z) && len(z) < 60 {
			back += "?zone=" + strings.ReplaceAll(z, "+", "%2B")
		}
		if r.S("state") != "open" {
			return c.Fail(back, "This poll is closed.")
		}
		name := cal.Clean(c.F("name"), 60)
		if name == "" || c.F("website") != "" {
			return c.Fail(back, "Enter your name.")
		}
		ts, err := a.DB.All("SELECT id FROM poll_times WHERE poll_id=?", r.I("id"))
		if err != nil {
			return err
		}
		votes := map[string]string{}
		for _, t := range ts {
			if v := c.F("t" + t.S("id")); v == "yes" || v == "maybe" {
				votes[t.S("id")] = v
			}
		}
		b, _ := json.Marshal(votes)
		if x := s.voter(c, r); x != nil {
			_, err = a.DB.Run("UPDATE poll_people SET name=?,votes=? WHERE id=?", name, string(b), x.I("id"))
		} else {
			token := platform.Token(16)
			err = s.write(func(q query) error {
				if n, err := one(q, "SELECT COUNT(*) AS n FROM poll_people WHERE poll_id=?", r.I("id")); err != nil || n.I("n") >= 200 {
					if err == nil {
						err = platform.UserError("This poll has reached 200 answers.")
					}
					return err
				}
				_, err := q.Exec("INSERT INTO poll_people(poll_id,name,token,votes,created_at) VALUES(?,?,?,?,?)", r.I("id"), name, platform.Hash(token), string(b), platform.Now())
				return err
			})
			if err == nil {
				http.SetCookie(c.W, &http.Cookie{Name: "vote", Value: token, Path: "/p/" + r.S("token"), MaxAge: 90 * 86400, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(a.Cfg.BaseURL, "https://")})
				a.Notify(r.I("user_id"), name+" answered “"+r.S("title")+"”", fmt.Sprintf("/app/polls/%d", r.I("id")))
			}
		}
		if err != nil {
			return err
		}
		return c.Go(back, "Thank you. Your answer was saved. You can change it from this browser.")
	})
}

func (s *service) openPoll(token string) (Row, *person, error) {
	r, err := s.a.DB.One("SELECT * FROM polls WHERE token=?", token)
	if err != nil || r == nil {
		if err == nil {
			err = platform.ErrNotFound
		}
		return nil, nil, err
	}
	p, err := s.person(s.a.DB, r.I("workspace_id"), r.I("user_id"))
	if err == nil && p == nil {
		err = platform.ErrNotFound
	}
	return r, p, err
}

func (s *service) voter(c *ctx, r Row) Row {
	k, err := c.R.Cookie("vote")
	if err != nil {
		return nil
	}
	x, _ := s.a.DB.One("SELECT * FROM poll_people WHERE poll_id=? AND token=?", r.I("id"), platform.Hash(k.Value))
	return x
}

// tally counts the answers of a poll.
func (s *service) tally(r Row, local func(time.Time) time.Time, names bool) (Row, error) {
	ts, err := s.a.DB.All("SELECT * FROM poll_times WHERE poll_id=? ORDER BY start", r.I("id"))
	if err != nil {
		return nil, err
	}
	ps, err := s.a.DB.All("SELECT id,name,votes FROM poll_people WHERE poll_id=? ORDER BY id", r.I("id"))
	if err != nil {
		return nil, err
	}
	best := -1
	for _, t := range ts {
		l := local(time.Unix(t.I("start"), 0))
		t["Day"], t["Date"], t["At"] = l.Format("Mon"), l.Format("2 Jan"), l.Format("15:04")+"–"+l.Add(time.Duration(r.I("minutes"))*time.Minute).Format("15:04")
		t["Yes"], t["Maybe"], t["Chosen"] = 0, 0, r.I("chosen") == t.I("id")
	}
	people := []Row{}
	for _, x := range ps {
		v := map[string]string{}
		_ = json.Unmarshal([]byte(x.S("votes")), &v)
		cells := []string{}
		for _, t := range ts {
			a := v[t.S("id")]
			if a == "yes" {
				t["Yes"] = t["Yes"].(int) + 1
			} else if a == "maybe" {
				t["Maybe"] = t["Maybe"].(int) + 1
			}
			cells = append(cells, a)
		}
		people = append(people, Row{"Name": x.S("name"), "Cells": cells})
	}
	for _, t := range ts {
		best = max(best, t["Yes"].(int)*3+t["Maybe"].(int))
	}
	for _, t := range ts {
		t["Best"] = len(ps) > 0 && t["Yes"].(int)*3+t["Maybe"].(int) == best
	}
	if !names {
		people = nil
	}
	return Row{"Times": ts, "People": people, "Count": len(ps)}, nil
}
