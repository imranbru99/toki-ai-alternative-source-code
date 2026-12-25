package app

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

// Seed fills the demo workspace. All dates are counted from the current week.
func Seed(a *platform.App, ws, owner int64) error {
	s := newService(a)
	for _, z := range [][2]string{{"owner", "Europe/London"}, {"manager", "Asia/Dhaka"}, {"editor", "Europe/Berlin"}, {"viewer", "Europe/Lisbon"}} {
		if _, err := a.DB.Run("UPDATE users SET timezone=? WHERE email=?", z[1], z[0]+"@demo.test"); err != nil {
			return err
		}
	}
	p, err := s.person(a.DB, ws, owner)
	if err != nil || p == nil {
		return fmt.Errorf("no demo owner: %v", err)
	}
	monday := p.today().AddDate(0, 0, -(int(p.today().Weekday())+6)%7)
	at := func(day int, clock string) string {
		return monday.AddDate(0, 0, day).Format("2006-01-02") + "T" + clock
	}
	for _, r := range [][4]any{{"standup", 15, "Video room", 0}, {"dentist", 45, "Mill Lane 4", 20}, {"interview", 45, "", 0}, {"climbing", 90, "The Wall", 25}, {"lunch", 60, "", 0}} {
		if _, err := a.DB.Insert("kinds", Row{"workspace_id": ws, "word": r[0], "minutes": r[1], "place": r[2], "travel": r[3], "created_at": platform.Now(), "updated_at": platform.Now()}); err != nil {
			return err
		}
	}
	for _, r := range [][3]string{{"Office closed for moving", at(18, "")[:10], ""}, {"Company days", at(44, "")[:10], at(45, "")[:10]}} {
		if _, err := a.DB.Insert("holidays", Row{"workspace_id": ws, "name": r[0], "day": r[1], "until": r[2], "created_at": platform.Now(), "updated_at": platform.Now()}); err != nil {
			return err
		}
	}
	put := func(p *person, title string, day int, clock string, minutes int, more func(*cal.Event)) error {
		e := cal.Event{UID: platform.Token(12) + "@calendar", Title: title, Zone: p.home.String(), Start: at(day, clock), Minutes: minutes, Remind: -1, Source: "own", Ex: map[string]cal.Change{}}
		if more != nil {
			more(&e)
		}
		_, err := s.put(a.DB, p, e, newRev())
		return err
	}
	rule := func(r, place, hue string) func(*cal.Event) {
		return func(e *cal.Event) { e.Rule, e.Place, e.Colour = r, place, hue }
	}
	const weekdays = "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	for _, err := range []error{
		put(p, "Standup", -14, "09:15", 15, func(e *cal.Event) {
			rule(weekdays, "Video room", "stone")(e)
			e.Ex[at(9, "09:15")] = cal.Change{Start: at(9, "10:00"), Zone: e.Zone, Minutes: 15, Title: e.Title, Place: e.Place}
		}),
		put(p, "Design review", -13, "14:00", 60, rule("FREQ=WEEKLY", "Room Oak", "violet")),
		put(p, "Climbing", -11, "18:00", 90, func(e *cal.Event) { rule("FREQ=WEEKLY", "The Wall", "lime")(e); e.Travel = 25 }),
		put(p, "1:1 with Mahin", -12, "11:00", 30, rule("FREQ=WEEKLY;INTERVAL=2", "", "amber")),
		put(p, "Focus: pricing page", 0, "10:00", 120, rule("FREQ=WEEKLY", "", "sky")),
		put(p, "Rent and invoices", -30, "08:30", 30, rule("FREQ=MONTHLY;BYMONTHDAY=1", "", "rose")),
		put(p, "Lunch with Tomasz", 1, "12:30", 60, rule("", "Canteen Nine", "amber")),
		put(p, "Call with the landlord", 2, "15:00", 30, func(e *cal.Event) { e.Private, e.Colour = true, "rose" }),
		put(p, "Interview: Priya N.", 3, "11:00", 45, rule("", "Room Elm", "sky")),
		put(p, "Interview: Jonas B.", 3, "11:30", 45, rule("", "Room Elm", "sky")),
		put(p, "Dinner at Mira's", 4, "19:00", 150, rule("", "", "rose")),
		put(p, "Interview: Leila K.", 7, "14:00", 45, rule("", "Room Elm", "sky")),
		put(p, "Lunch with Ines", 7, "12:30", 60, rule("", "Harbour Café", "amber")),
		put(p, "Dentist", 8, "15:30", 45, func(e *cal.Event) { rule("", "Mill Lane 4", "rose")(e); e.Travel = 20 }),
		put(p, "Board prep", 9, "13:00", 90, rule("", "Room Oak", "violet")),
		put(p, "Call with Osaka", 10, "09:00", 60, func(e *cal.Event) { rule("", "", "lime")(e); e.Zone, e.Start = "Asia/Tokyo", at(10, "18:00") }),
		put(p, "Workshop: booking flow", 10, "13:30", 150, rule("", "Room Oak", "sky")),
		put(p, "Visit from Lisbon", 9, "00:00", 0, func(e *cal.Event) { e.Days, e.Free, e.Colour = 3, true, "lime" }),
		put(p, "Conference in Tokyo", 22, "00:00", 0, func(e *cal.Event) { e.Days, e.Colour = 3, "violet" }),
	} {
		if err != nil {
			return err
		}
	}
	if _, err := a.DB.Insert("trips", Row{"workspace_id": ws, "user_id": owner, "city": "Tokyo", "zone": "Asia/Tokyo", "first": at(21, "")[:10], "last": at(26, "")[:10]}); err != nil {
		return err
	}
	if _, err := a.DB.Run("UPDATE prefs SET buffer=10,lunch_from=720,lunch_to=750 WHERE workspace_id=? AND user_id=?", ws, owner); err != nil {
		return err
	}
	all, err := s.people(a.DB, ws, 0)
	if err != nil {
		return err
	}
	for _, x := range all {
		switch x.Email {
		case "manager@demo.test":
			_, err = a.DB.Run("UPDATE prefs SET share='details',hours='[[540,1020],[540,1020],[540,1020],[540,1020],[540,1020],[0,0],[0,0]]' WHERE workspace_id=? AND user_id=?", ws, x.uid)
			for _, e := range []error{err, put(x, "Payroll", 1, "16:00", 90, rule("FREQ=WEEKLY", "", "")), put(x, "Supplier call", 2, "14:30", 60, rule("FREQ=WEEKLY", "", "")), put(x, "Doctor", 3, "15:00", 60, func(e *cal.Event) { e.Private = true })} {
				if e != nil {
					return e
				}
			}
		case "editor@demo.test":
			for _, e := range []error{put(x, "Writing", -7, "09:00", 150, rule("FREQ=WEEKLY;BYDAY=TU,TH", "", "")), put(x, "Violin lesson", 2, "17:00", 60, rule("FREQ=WEEKLY", "", "")), put(x, "Proofreading", 0, "13:00", 180, rule("FREQ=WEEKLY", "", ""))} {
				if e != nil {
					return e
				}
			}
		case "viewer@demo.test":
			if err := put(x, "Archive day", -5, "10:00", 240, rule("FREQ=WEEKLY", "", "")); err != nil {
				return err
			}
		}
	}

	page := Row{"workspace_id": ws, "user_id": owner, "slug": "coffee-with-olivia", "title": "Coffee and questions", "about": "Thirty minutes to talk about your project. Bring the question that you keep putting off.", "place": "Video call, the link comes by email", "lengths": "30, 60", "before": 0, "after": 10, "notice": 12, "ahead": 21, "per_day": 3, "step": 30, "active": 1, "created_at": platform.Now()}
	id, err := a.DB.Insert("pages", page)
	if err != nil {
		return err
	}
	page["id"] = id
	for n, g := range [][3]string{{"Hanna Lindqvist", "hanna@example.org", "We want to move from spreadsheets. Where do we start?"}, {"Samuel Okoro", "samuel@example.org", ""}} {
		ts, err := s.slots(a.DB, page, p, 30, 0)
		if err != nil || len(ts) < 12 {
			return err
		}
		t := ts[5+n*6]
		l := p.local(t)
		e := cal.Event{UID: platform.Token(12) + "@calendar", Title: g[0] + ": " + page.S("title"), Place: page.S("place"), Notes: g[2], Zone: l.Location().String(), Start: cal.Wall(l).Format(cal.Local), Minutes: 30, Remind: -1, Source: "booking"}
		if e, err = s.put(a.DB, p, e, newRev()); err != nil {
			return err
		}
		if _, err = a.DB.Insert("bookings", Row{"workspace_id": ws, "user_id": owner, "page_id": id, "entry_id": e.ID, "title": page["title"], "start": t.Unix(), "minutes": 30, "name": g[0], "email": g[1], "note": g[2], "zone": "Europe/Stockholm", "token": platform.Token(24), "created_at": platform.Now()}); err != nil {
			return err
		}
	}

	poll, err := a.DB.Insert("polls", Row{"workspace_id": ws, "user_id": owner, "token": platform.Token(12), "title": "Book club: The Overstory", "about": "We meet at Mira's place. Please finish part two.", "place": "Mira's place", "minutes": 120, "created_at": platform.Now()})
	if err != nil {
		return err
	}
	times := []string{}
	for _, d := range [][2]any{{11, "19:00"}, {14, "19:00"}, {16, "18:30"}, {19, "16:00"}} {
		w, _ := cal.Parse(at(d[0].(int), d[1].(string)))
		t, _, _ := cal.At(w, p.home)
		n, err := a.DB.Insert("poll_times", Row{"poll_id": poll, "start": t.Unix()})
		if err != nil {
			return err
		}
		times = append(times, fmt.Sprint(n))
	}
	for _, v := range []struct {
		name  string
		votes []string
	}{{"Mira", []string{"yes", "yes", "", "maybe"}}, {"Tomasz", []string{"", "yes", "yes", "yes"}}, {"Ines", []string{"maybe", "yes", "", "yes"}}, {"Ana", []string{"yes", "maybe", "maybe", ""}}} {
		m := map[string]string{}
		for i, x := range v.votes {
			if x != "" {
				m[times[i]] = x
			}
		}
		b, _ := json.Marshal(m)
		if _, err := a.DB.Insert("poll_people", Row{"poll_id": poll, "name": v.name, "token": platform.Hash(platform.Token(16)), "votes": string(b), "created_at": platform.Now()}); err != nil {
			return err
		}
	}

	// the conversation of the demo is read by the same rules as any other
	for n, line := range []string{"Lunch with Ana next Thursday 12:30 for an hour at Canteen Nine", "When am I free for two hours in the next 7 days?", "Move the dentist by one week"} {
		if p, err = s.person(a.DB, ws, owner); err != nil {
			return err
		}
		an, err := s.hear(context.Background(), p, line, "web")
		if err != nil {
			return err
		}
		if n == 0 && an.Change > 0 {
			if _, err := s.confirm(p, an.Change, 0); err != nil {
				return err
			}
		}
	}
	_, err = a.DB.Run("UPDATE prefs SET last_entry=0,last_key='' WHERE workspace_id=?", ws)
	return err
}
