package app

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/say"
)

var sayNone = say.Intent{}

func (s *service) peopleRoutes() {
	a := s.a
	a.Member("GET /app/people", "viewer", s.colleaguePage)
	a.Member("POST /app/people/plan", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		title := cal.Clean(c.F("title"), 200)
		m, e1 := strconv.Atoi(c.F("minutes"))
		u, e2 := strconv.ParseInt(c.F("start"), 10, 64)
		if title == "" || e1 != nil || e2 != nil || m < 5 || m > 1440 || u < p.now.Unix() || u > p.now.Unix()+400*86400 {
			return platform.UserError("Give the meeting a title and choose one of the times.")
		}
		ids := []int64{}
		for _, v := range c.R.Form["with"] {
			id, _ := strconv.ParseInt(v, 10, 64)
			x, err := s.person(a.DB, p.ws, id)
			if err != nil {
				return err
			}
			if x == nil || id == p.uid || slices.Contains(ids, id) || len(ids) >= 30 {
				return platform.UserError("Choose colleagues from this workspace.")
			}
			ids = append(ids, id)
		}
		l := p.local(time.Unix(u, 0))
		x := s.fresh(p, cal.Event{UID: platform.Token(12) + "@calendar", Title: title, Zone: l.Location().String(), Start: cal.Wall(l).Format(cal.Local), Minutes: m, Remind: -1, Source: "own"}, "", nil)
		if x.Invite = ids; len(ids) > 0 {
			x.Notes = append(x.Notes, fmt.Sprintf("When you save this, %d of your colleagues get a card to confirm it in their own calendar.", len(ids)))
		}
		return s.toCard(c, p, "add", "Planned with colleagues", []choice{x})
	})
}

// invite puts a card with the same meeting into the conversation of a colleague.
func (s *service) invite(p *person, uid int64, ps []cal.Pair) {
	x, err := s.person(s.a.DB, p.ws, uid)
	if err != nil || x == nil || len(ps) != 1 {
		return
	}
	n := ps[0].New
	e := cal.Event{UID: platform.Token(12) + "@calendar", Title: n.Title, Place: n.Place, Zone: n.Zone, Start: n.Start, Minutes: n.Minutes, Remind: -1, Source: "own"}
	id, err := s.propose(s.a.DB, x, "add", "Suggested by "+p.Name, "invite", []choice{s.fresh(x, e, "", nil)})
	if err != nil {
		return
	}
	_ = s.tell(x, answer{Text: p.Name + " suggests a meeting. It is not in your calendar yet.", Change: id}, "invite")
	s.a.Notify(uid, p.Name+" suggests “"+n.Title+"”", fmt.Sprintf("/app/changes/%d", id))
	s.send(x, answer{Text: p.Name + " suggests a meeting. It is not in your calendar yet.", Change: id})
}

// seen is what a colleague may see of a start.
func seen(o cal.Occ, share string) string {
	if share == "details" && !o.Event.Private {
		return o.Title
	}
	return ""
}

func (s *service) colleaguePage(c *ctx) error {
	p, err := s.me(c)
	if err != nil {
		return err
	}
	all, err := s.people(s.a.DB, p.ws, 0)
	if err != nil {
		return err
	}
	if err := c.R.ParseForm(); err != nil {
		return err
	}
	d := p.today()
	if x, e := time.Parse("2006-01-02", c.F("day")); e == nil && x.Year() > 1900 && x.Year() < 2200 {
		d = x
	}
	from := d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	z := p.zones()
	with := []*person{p}
	list := []Row{}
	const first, last = 7 * 60, 21 * 60 // hours of a day that the overview shows
	for _, x := range all {
		self := x.uid == p.uid
		share := x.prefs.S("share")
		picked := slices.Contains(c.R.Form["with"], strconv.FormatInt(x.uid, 10))
		if picked && !self && share != "none" {
			with = append(with, x)
		}
		r := Row{"ID": x.uid, "Name": x.Name, "Self": self, "Share": share, "Picked": picked && share != "none", "Zone": city(x.zones()(d).String())}
		days := []Row{}
		var os []cal.Occ
		if self || share != "none" {
			// the overview is in the time of the person who looks at it
			es, err := s.events(s.a.DB, x, cal.Midnight(from, z).AddDate(0, 0, -1), cal.Midnight(from.AddDate(0, 0, 7), z).AddDate(0, 0, 1))
			if err != nil {
				return err
			}
			os = cal.All(es, cal.Midnight(from, z), cal.Midnight(from.AddDate(0, 0, 7), z), x.zones())
		}
		for i := range 7 {
			day := from.AddDate(0, 0, i)
			lo := cal.Midnight(day, z)
			at := func(t time.Time) float64 {
				m := t.Sub(lo).Minutes()
				return (min(max(m, first), last) - first) / (last - first) * 100
			}
			bars := []Row{}
			for _, o := range os {
				t := o.Taken()
				if o.Event.Free || at(t.End) <= at(t.Start) {
					continue
				}
				b := Row{"Left": at(t.Start), "Width": at(t.End) - at(t.Start), "Time": p.local(t.Start).Format("15:04") + "–" + p.local(t.End).Format("15:04"), "Text": seen(o, share)}
				if self {
					b["Text"] = o.Title
				}
				bars = append(bars, b)
			}
			days = append(days, Row{"Bars": bars, "Off": x.off(day) != "" || x.hours[day.Weekday()][1] <= x.hours[day.Weekday()][0]})
		}
		r["Days"] = days
		list = append(list, r)
	}
	head := []Row{}
	for i := range 7 {
		x := from.AddDate(0, 0, i)
		head = append(head, Row{"Name": x.Format("Mon"), "Day": x.Day(), "Today": x.Equal(p.today())})
	}
	out := Row{"Title": "Colleagues", "People": list, "Head": head, "Range": from.Format("2 January") + " – " + from.AddDate(0, 0, 6).Format("2 January 2006"), "Day": from.Format("2006-01-02"), "Prev": from.AddDate(0, 0, -7).Format("2006-01-02"), "Next": from.AddDate(0, 0, 7).Format("2006-01-02"), "Minutes": 30, "Meeting": cal.Clean(c.F("title"), 200)}
	if c.F("find") != "" {
		m, e := strconv.Atoi(c.F("minutes"))
		if e != nil || m < 5 || m > 600 {
			return platform.UserError("The length must be between 5 and 600 minutes.")
		}
		gs, err := s.free(s.a.DB, with, from, from.AddDate(0, 0, 13), m, "")
		if err != nil {
			return err
		}
		slots := []Row{}
		for _, g := range p.spread(gs, 9) {
			slots = append(slots, Row{"Start": g.Start.Unix(), "Text": p.gap(cal.Span{Start: g.Start, End: g.Start.Add(time.Duration(m) * time.Minute)})})
		}
		out["Searched"], out["Slots"], out["Minutes"], out["N"] = true, slots, m, len(with)
	}
	return c.Render("people", out)
}
