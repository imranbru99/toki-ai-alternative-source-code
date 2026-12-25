package app

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

// maxEntries is the most entries that one calendar holds.
const maxEntries = 20000

type trip struct {
	ID          int64
	City, Zone  string
	First, Last string
}

// person is somebody with a calendar in one workspace.
type person struct {
	ws, uid     int64
	Name, Email string
	Role        string
	now         time.Time
	home        *time.Location
	trips       []trip
	prefs       Row
	hours       [7][2]int
	closed      []Row // days off of the workspace
}

const live = "SELECT u.id,u.name,u.email,u.timezone,m.role,m.workspace_id FROM members m JOIN users u ON u.id=m.user_id AND u.status='active' JOIN workspaces w ON w.id=m.workspace_id AND w.status='active' WHERE m.workspace_id=? "

// person loads somebody who still belongs to an active workspace, or nil.
func (s *service) person(q query, ws, uid int64) (*person, error) {
	ps, err := s.people(q, ws, uid)
	if err != nil || len(ps) == 0 {
		return nil, err
	}
	return ps[0], nil
}

// people loads one person, or everybody in a workspace when uid is 0.
func (s *service) people(q query, ws, uid int64) ([]*person, error) {
	us, err := rows(q, live+"AND (?=0 OR u.id=?) ORDER BY u.name,u.id", ws, uid, uid)
	if err != nil {
		return nil, err
	}
	closed, err := rows(q, "SELECT name,day,until FROM holidays WHERE workspace_id=?", ws)
	if err != nil {
		return nil, err
	}
	out := []*person{}
	for _, u := range us {
		p := &person{ws: ws, uid: u.I("id"), Name: u.S("name"), Email: u.S("email"), Role: u.S("role"), now: s.now(), home: cal.Zone(u.S("timezone")), closed: closed}
		if p.prefs, err = one(q, "SELECT * FROM prefs WHERE workspace_id=? AND user_id=?", ws, p.uid); err != nil {
			return nil, err
		}
		if p.prefs == nil {
			if _, err = q.Exec("INSERT OR IGNORE INTO prefs(workspace_id,user_id) VALUES(?,?)", ws, p.uid); err != nil {
				return nil, err
			}
			if p.prefs, err = one(q, "SELECT * FROM prefs WHERE workspace_id=? AND user_id=?", ws, p.uid); err != nil {
				return nil, err
			}
		}
		_ = json.Unmarshal([]byte(p.prefs.S("hours")), &p.hours)
		ts, err := rows(q, "SELECT * FROM trips WHERE workspace_id=? AND user_id=? ORDER BY first,id", ws, p.uid)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			p.trips = append(p.trips, trip{t.I("id"), t.S("city"), t.S("zone"), t.S("first"), t.S("last")})
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *service) me(c *ctx) (*person, error) {
	p, err := s.person(s.a.DB, c.WSID(), c.UID())
	if err == nil && p == nil {
		err = platform.ErrForbidden
	}
	return p, err
}

// zones tells where the person is on a date.
func (p *person) zones() cal.Zones {
	return func(d time.Time) *time.Location {
		k := d.Format("2006-01-02")
		for i := len(p.trips) - 1; i >= 0; i-- {
			if t := p.trips[i]; t.First <= k && k <= t.Last {
				return cal.Zone(t.Zone)
			}
		}
		return p.home
	}
}

// local turns a moment into the time that the person sees.
func (p *person) local(t time.Time) time.Time {
	l := t.In(p.home)
	z := p.zones()(l)
	if m := t.In(z); m.Format("2006-01-02") == l.Format("2006-01-02") || p.zones()(m).String() == z.String() {
		return m
	}
	return l
}

func (p *person) today() time.Time {
	t := cal.Wall(p.local(p.now))
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// entry reads an event from its row.
func entry(r Row) cal.Event {
	var e cal.Event
	_ = json.Unmarshal([]byte(r.S("data")), &e)
	e.ID, e.Rev, e.Gone, e.UID = r.I("id"), r.I("rev"), r.B("gone"), r.S("uid")
	if e.Ex == nil {
		e.Ex = map[string]cal.Change{}
	}
	return e
}

// events loads what may touch a period.
func (s *service) events(q query, p *person, from, to time.Time) ([]cal.Event, error) {
	rs, err := rows(q, "SELECT * FROM entries WHERE workspace_id=? AND user_id=? AND gone=0 AND hi>? AND lo<?", p.ws, p.uid, from.Unix(), to.Unix())
	out := []cal.Event{}
	for _, r := range rs {
		out = append(out, entry(r))
	}
	return out, err
}

func (s *service) occs(q query, p *person, from, to time.Time) ([]cal.Occ, error) {
	es, err := s.events(q, p, from, to)
	return cal.All(es, from, to, p.zones()), err
}

func (s *service) entry(q query, p *person, id int64) (cal.Event, error) {
	r, err := one(q, "SELECT * FROM entries WHERE id=? AND workspace_id=? AND user_id=?", id, p.ws, p.uid)
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	if err != nil {
		return cal.Event{}, err
	}
	return entry(r), nil
}

// reach gives the period in which an event can happen, with room for time zones.
func reach(e cal.Event) (lo, hi int64) {
	const slack = 3 * 86400
	w, _ := cal.Parse(e.Start)
	long := int64(e.Minutes+e.Travel)*60 + int64(e.Days)*86400
	lo, hi = w.Unix()-slack-int64(e.Travel)*60, w.Unix()+long+slack
	if r, err := cal.ParseRule(e.Rule); e.Rule != "" && err == nil {
		hi = 1 << 40
		if u, ok := cal.Parse(r.Until); ok {
			hi = u.Unix() + long + slack
		}
	}
	for _, c := range e.Ex {
		if w, ok := cal.Parse(c.Start); ok && !c.Cancel {
			lo = min(lo, w.Unix()-slack-int64(e.Travel)*60)
			hi = max(hi, w.Unix()+int64(c.Minutes+e.Travel)*60+int64(c.Days)*86400+slack)
		}
	}
	return lo, hi
}

func newRev() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return int64(binary.BigEndian.Uint64(b[:])>>2) + 1
}

// put stores a version of an entry and returns it with its id and rev.
func (s *service) put(q query, p *person, e cal.Event, rev int64) (cal.Event, error) {
	e.Rev = rev
	d, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	if len(d) > 1<<20 {
		return e, platform.UserError("This series has too many single changes. End it and start a new one.")
	}
	lo, hi := reach(e)
	gone := 0
	if e.Gone {
		gone = 1
	}
	if e.ID > 0 {
		_, err = q.Exec("UPDATE entries SET uid=?,rev=?,data=?,title=?,lo=?,hi=?,gone=?,updated_at=? WHERE id=? AND workspace_id=? AND user_id=?", e.UID, rev, string(d), e.Title, lo, hi, gone, platform.Now(), e.ID, p.ws, p.uid)
		return e, err
	}
	res, err := q.Exec("INSERT INTO entries(workspace_id,user_id,uid,rev,data,title,lo,hi,gone,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)", p.ws, p.uid, e.UID, rev, string(d), e.Title, lo, hi, gone, platform.Now())
	if err != nil {
		return e, err
	}
	e.ID, err = res.LastInsertId()
	return e, err
}

// choice is one possible reading of a wish, with everything needed to carry it out.
type choice struct {
	Label  string            `json:"label"`
	Before []side            `json:"before,omitempty"`
	After  []side            `json:"after,omitempty"`
	Notes  []string          `json:"notes,omitempty"`
	Clash  []string          `json:"clash,omitempty"`
	Keys   []string          `json:"keys,omitempty"` // entries that share time
	Pairs  []cal.Pair        `json:"pairs,omitempty"`
	Key    string            `json:"key,omitempty"` // start of the series that a change is about
	Trip   *trip             `json:"trip,omitempty"`
	Prefs  map[string]string `json:"prefs,omitempty"`
	Was    map[string]string `json:"was,omitempty"`
	Invite []int64           `json:"invite,omitempty"`
}

// side is one half of a card.
type side struct {
	Title string `json:"title"`
	When  string `json:"when,omitempty"`
	Place string `json:"place,omitempty"`
	Rule  string `json:"rule,omitempty"`
	More  string `json:"more,omitempty"`
}

type applied struct {
	Pairs []cal.Pair        `json:"pairs,omitempty"`
	Trip  int64             `json:"trip,omitempty"`
	Prefs map[string]string `json:"prefs,omitempty"`
	Was   map[string]string `json:"was,omitempty"`
}

// prefNames are the settings that a change may touch.
var prefNames = []string{"hours", "nobefore", "noafter", "lunch_from", "lunch_to", "buffer"}

func (s *service) propose(q query, p *person, kind, words, via string, cs []choice) (int64, error) {
	b, err := json.Marshal(cs)
	if err != nil {
		return 0, err
	}
	res, err := q.Exec("INSERT INTO changes(workspace_id,user_id,kind,words,via,state,choices,created_at) VALUES(?,?,?,?,?,'open',?,?)", p.ws, p.uid, kind, cal.Clean(words, 500), via, string(b), p.now.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *service) change(q query, p *person, id int64) (Row, error) {
	r, err := one(q, "SELECT * FROM changes WHERE id=? AND workspace_id=? AND user_id=?", id, p.ws, p.uid)
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

func choices(r Row) []choice {
	var cs []choice
	_ = json.Unmarshal([]byte(r.S("choices")), &cs)
	return cs
}

// apply writes the pairs of a change after checking that nothing else touched the entries.
func (s *service) apply(q query, p *person, ps []cal.Pair) ([]cal.Pair, error) {
	out := []cal.Pair{}
	for _, x := range ps {
		if x.New == nil {
			continue
		}
		e := x.New.Clone()
		if x.Old == nil {
			if n, err := one(q, "SELECT COUNT(*) AS n FROM entries WHERE workspace_id=? AND user_id=? AND gone=0", p.ws, p.uid); err != nil || n.I("n") >= maxEntries {
				return nil, platform.UserError(fmt.Sprintf("A calendar holds at most %d entries.", maxEntries))
			}
			e.ID = 0
		} else {
			cur, err := s.entry(q, p, x.Old.ID)
			if err == platform.ErrNotFound || err == nil && cur.Rev != x.Old.Rev {
				return nil, platform.UserError(fmt.Sprintf("“%s” was changed in the meantime. Nothing was saved. Please ask again.", x.Old.Title))
			}
			if err != nil {
				return nil, err
			}
			e.ID = x.Old.ID
		}
		n, err := s.put(q, p, e, newRev())
		if err != nil {
			return nil, err
		}
		out = append(out, cal.Pair{Old: x.Old, New: &n})
	}
	return out, nil
}

// confirm carries out one choice of a card.
func (s *service) confirm(p *person, id int64, n int) (Row, error) {
	var ch Row
	var done applied
	var pick choice
	var warn error
	err := s.write(func(q query) error {
		var err error
		if ch, err = s.change(q, p, id); err != nil {
			return err
		}
		cs := choices(ch)
		switch {
		case ch.S("state") == "done":
			return platform.UserError("This was already saved.")
		case ch.S("state") != "open":
			return platform.UserError("This card is closed. Please ask again.")
		case ch.I("created_at") < p.now.Unix()-86400 && ch.S("via") != "invite":
			return platform.UserError("This card is older than a day. Please ask again.")
		case n < 0 || n >= len(cs):
			return platform.UserError("Choose one of the possibilities.")
		}
		pick = cs[n]
		// a booking may have arrived since the card was made
		clash, keys, err := s.clashes(q, p, pick.Pairs, pick.Key)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(keys, func(k string) bool { return !slices.Contains(pick.Keys, k) }) {
			cs[n].Clash, cs[n].Keys = clash, keys
			b, _ := json.Marshal(cs)
			if _, err := q.Exec("UPDATE changes SET choices=? WHERE id=?", string(b), id); err != nil {
				return err
			}
			warn = platform.UserError("Something else was added at that time in the meantime. Look at the card again before you save it.")
			return nil
		}
		if done.Pairs, err = s.apply(q, p, pick.Pairs); err != nil {
			return err
		}
		if t := pick.Trip; t != nil {
			res, err := q.Exec("INSERT INTO trips(workspace_id,user_id,city,zone,first,last) VALUES(?,?,?,?,?,?)", p.ws, p.uid, t.City, t.Zone, t.First, t.Last)
			if err != nil {
				return err
			}
			done.Trip, _ = res.LastInsertId()
		}
		if len(pick.Prefs) > 0 {
			if err := s.savePrefs(q, p, pick.Prefs); err != nil {
				return err
			}
			done.Prefs, done.Was = pick.Prefs, pick.Was
		}
		b, _ := json.Marshal(done)
		_, err = q.Exec("UPDATE changes SET state='done',picked=?,applied=?,decided_at=? WHERE id=?", n, string(b), p.now.Unix(), id)
		if err == nil && len(done.Pairs) == 1 {
			err = s.remember(q, p, done.Pairs[0].New.ID, pick.Key)
		}
		return err
	})
	if err == nil {
		err = warn
	}
	if err != nil {
		return ch, err
	}
	s.after(p, done.Pairs)
	for _, uid := range pick.Invite {
		s.invite(p, uid, done.Pairs)
	}
	return s.change(s.a.DB, p, id)
}

func (s *service) savePrefs(q query, p *person, m map[string]string) error {
	for k, v := range m {
		if !slices.Contains(prefNames, k) {
			return platform.UserError("This setting is unknown.")
		}
		if _, err := q.Exec("UPDATE prefs SET "+k+"=? WHERE workspace_id=? AND user_id=?", v, p.ws, p.uid); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) remember(q query, p *person, id int64, key string) error {
	_, err := q.Exec("UPDATE prefs SET last_entry=?,last_key=? WHERE workspace_id=? AND user_id=?", id, key, p.ws, p.uid)
	return err
}

// undo takes a change back when nothing was built on it.
func (s *service) undo(p *person, id int64) (Row, error) {
	var ch Row
	var done applied
	err := s.write(func(q query) error {
		var err error
		if ch, err = s.change(q, p, id); err != nil {
			return err
		}
		if ch.S("state") != "done" {
			return platform.UserError("There is nothing to undo in this change.")
		}
		_ = json.Unmarshal([]byte(ch.S("applied")), &done)
		for i := len(done.Pairs) - 1; i >= 0; i-- {
			x := done.Pairs[i]
			cur, err := s.entry(q, p, x.New.ID)
			if err == platform.ErrNotFound || err == nil && cur.Rev != x.New.Rev {
				return platform.UserError(fmt.Sprintf("“%s” was changed again later. Undo that change first.", x.New.Title))
			}
			if err != nil {
				return err
			}
			back, rev := x.New.Clone(), newRev()
			if x.Old == nil {
				back.Gone = true
			} else {
				back, rev = x.Old.Clone(), x.Old.Rev
			}
			back.ID = x.New.ID
			if _, err := s.put(q, p, back, rev); err != nil {
				return err
			}
		}
		if done.Trip > 0 {
			if _, err := q.Exec("DELETE FROM trips WHERE id=? AND workspace_id=? AND user_id=?", done.Trip, p.ws, p.uid); err != nil {
				return err
			}
		}
		if len(done.Was) > 0 {
			for k, v := range done.Prefs {
				if p.prefs.S(k) != v {
					return platform.UserError("This setting was changed again later. Change it under Hours.")
				}
			}
			if err := s.savePrefs(q, p, done.Was); err != nil {
				return err
			}
		}
		_, err = q.Exec("UPDATE changes SET state='undone',decided_at=? WHERE id=?", p.now.Unix(), id)
		return err
	})
	if err != nil {
		return ch, err
	}
	s.after(p, done.Pairs)
	return s.change(s.a.DB, p, id)
}

func (s *service) drop(p *person, id int64) error {
	if _, err := s.change(s.a.DB, p, id); err != nil {
		return err
	}
	n, err := s.a.DB.Changed("UPDATE changes SET state='dropped',decided_at=? WHERE id=? AND state='open'", p.now.Unix(), id)
	if err == nil && n == 0 {
		err = platform.UserError("This card is already closed.")
	}
	if err == nil {
		s.refresh(p)
	}
	return err
}

// after tells open pages and the guests of booked entries about a change.
func (s *service) after(p *person, ps []cal.Pair) {
	for _, x := range ps {
		s.guest(p, x.New.ID)
	}
	s.refresh(p)
}

func (s *service) refresh(p *person) {
	s.a.Hub.Publish(fmt.Sprintf("user:%d", p.uid), "calendar", Row{"ws": p.ws})
}

// clashes names what already takes the time of the new entries.
func (s *service) clashes(q query, p *person, ps []cal.Pair, key string) (texts, keys []string, err error) {
	skip := map[int64]bool{}
	fresh := []cal.Occ{}
	if len(ps) > 40 {
		return nil, nil, nil // an import
	}
	for n, x := range ps {
		if x.Old != nil {
			skip[x.Old.ID] = true
		}
		if n+1 < len(ps) && ps[n+1].Old == nil {
			continue // the first part of a divided series stays where it was
		}
		if x.New == nil || x.New.Gone || x.New.Free {
			continue
		}
		if o, ok := x.New.Find(key, p.zones()); ok && x.Old != nil && x.New.Rule == x.Old.Rule && x.New.Start == x.Old.Start {
			fresh = append(fresh, o) // one start of a series
			continue
		}
		if x.New.Rule == "" {
			if o, ok := x.New.Find("", p.zones()); ok {
				fresh = append(fresh, o)
			}
			continue
		}
		fresh = append(fresh, x.New.Between(p.now, p.now.AddDate(0, 0, 60), p.zones(), 60)...)
	}
	if len(fresh) == 0 {
		return nil, nil, nil
	}
	cal.Sort(fresh)
	lo, hi := fresh[0].Taken().Start, fresh[0].Taken().End
	for _, o := range fresh {
		if e := o.Taken().End; e.After(hi) {
			hi = e
		}
	}
	os, err := s.occs(q, p, lo.Add(-12*time.Hour), hi.Add(12*time.Hour))
	if err != nil {
		return nil, nil, err
	}
	for _, o := range os {
		if skip[o.Event.ID] || o.Event.Free {
			continue
		}
		for _, f := range fresh {
			if f.Taken().Overlaps(o.Taken()) {
				if k := fmt.Sprintf("%d@%s", o.Event.ID, o.Key); !slices.Contains(keys, k) {
					keys = append(keys, k)
					texts = append(texts, fmt.Sprintf("Shares time with “%s”, %s.", o.Title, p.when(o)))
				}
				break
			}
		}
	}
	if len(texts) > 3 {
		texts = append(texts[:3], fmt.Sprintf("And %d more.", len(keys)-3))
	}
	return texts, keys, nil
}

// when writes the time of a start the way the person sees it.
func (p *person) when(o cal.Occ) string {
	day := func(t time.Time) string {
		if t.Year() != p.today().Year() {
			return t.Format("Mon 2 Jan 2006")
		}
		return t.Format("Mon 2 Jan")
	}
	if o.Days > 0 {
		w, _ := cal.Parse(o.Local)
		if o.Days == 1 {
			return day(w) + ", all day"
		}
		return day(w) + " – " + day(w.AddDate(0, 0, o.Days-1)) + ", all day"
	}
	a, b := p.local(o.Start), p.local(o.End)
	t := day(a) + ", " + a.Format("15:04")
	switch {
	case o.Minutes == 0:
	case a.Format("2006-01-02") == b.Format("2006-01-02"):
		t += "–" + b.Format("15:04")
	default:
		t += " – " + b.Format("Mon 15:04")
	}
	_, x := o.Start.In(cal.Zone(o.Zone)).Zone()
	if _, y := a.Zone(); x != y {
		t += fmt.Sprintf(" (%s in %s)", o.Start.In(cal.Zone(o.Zone)).Format("15:04"), city(o.Zone))
	}
	return t
}

// city writes a zone name for people.
func city(z string) string {
	return strings.ReplaceAll(z[strings.LastIndex(z, "/")+1:], "_", " ")
}

func (p *person) side(o cal.Occ, series bool) side {
	d := side{Title: o.Title, When: p.when(o), Place: o.Place}
	if r, err := cal.ParseRule(o.Event.Rule); o.Event.Rule != "" && err == nil && series {
		w, _ := cal.Parse(o.Event.Start)
		d.Rule = r.Words(w)
	}
	more := []string{}
	if o.Event.Travel > 0 {
		more = append(more, fmt.Sprintf("%d minutes of travel each way", o.Event.Travel))
	}
	if o.Event.Free {
		more = append(more, "does not block your time")
	}
	if o.Event.Private {
		more = append(more, "private")
	}
	if o.Event.Remind >= 0 {
		more = append(more, "reminder "+span(o.Event.Remind)+" before")
	}
	d.More = strings.Join(more, ", ")
	return d
}

// span writes a number of minutes for people.
func span(m int) string {
	plural := func(n int, w string) string {
		if n == 1 {
			return "1 " + w
		}
		return fmt.Sprintf("%d %ss", n, w)
	}
	switch {
	case m >= 1440 && m%1440 == 0:
		return plural(m/1440, "day")
	case m >= 60 && m%60 == 0:
		return plural(m/60, "hour")
	case m > 60:
		return fmt.Sprintf("%d h %02d", m/60, m%60)
	}
	return plural(m, "minute")
}
