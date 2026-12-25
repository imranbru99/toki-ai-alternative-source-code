package cal

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits for files from outside.
const (
	MaxFile   = 3 << 20
	maxLine   = 64 << 10
	maxEvents = 5000
)

// Import is the result of reading an iCalendar file.
type Import struct {
	Events  []Event
	Skipped []string // one reason per entry that was left out
	Notes   []string
}

type prop struct {
	name, value string
	params      map[string]string
}

func unfold(b []byte) ([]string, error) {
	if len(b) > MaxFile {
		return nil, errors.New("The file is larger than 3 MB.")
	}
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(b) {
		return nil, errors.New("The file is not UTF-8 text.")
	}
	out := []string{}
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, l := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n"), "\n") {
		if l != "" && (l[0] == ' ' || l[0] == '\t') {
			if cur.Len() < maxLine {
				cur.WriteString(l[1:])
			}
			continue
		}
		flush()
		if len(l) > maxLine {
			l = strings.ToValidUTF8(l[:maxLine], "")
		}
		cur.WriteString(l)
	}
	flush()
	return out, nil
}

func parseProp(l string) (prop, bool) {
	p := prop{params: map[string]string{}}
	quoted, colon := false, -1
	parts, last := []string{}, 0
	for i := 0; i < len(l); i++ {
		switch c := l[i]; {
		case c == '"':
			quoted = !quoted
		case c == ';' && !quoted:
			parts, last = append(parts, l[last:i]), i+1
		case c == ':' && !quoted:
			parts, colon = append(parts, l[last:i]), i
		}
		if colon >= 0 {
			break
		}
	}
	if colon < 0 || len(parts) == 0 || len(parts) > 40 {
		return p, false
	}
	p.name, p.value = strings.ToUpper(parts[0]), l[colon+1:]
	for _, x := range parts[1:] {
		k, v, _ := strings.Cut(x, "=")
		p.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
	}
	return p, true
}

func unescape(s string) string {
	return strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";").Replace(s)
}

// windows maps the zone names of Microsoft programs to the usual ones.
var windows = map[string]string{
	"W. Europe Standard Time": "Europe/Berlin", "Central Europe Standard Time": "Europe/Budapest", "Romance Standard Time": "Europe/Paris", "Central European Standard Time": "Europe/Warsaw", "GMT Standard Time": "Europe/London", "Greenwich Standard Time": "Atlantic/Reykjavik", "E. Europe Standard Time": "Europe/Chisinau", "FLE Standard Time": "Europe/Kyiv", "GTB Standard Time": "Europe/Bucharest", "Turkey Standard Time": "Europe/Istanbul", "Russian Standard Time": "Europe/Moscow", "Israel Standard Time": "Asia/Jerusalem", "Egypt Standard Time": "Africa/Cairo", "South Africa Standard Time": "Africa/Johannesburg", "W. Central Africa Standard Time": "Africa/Lagos", "E. Africa Standard Time": "Africa/Nairobi", "Arab Standard Time": "Asia/Riyadh", "Arabian Standard Time": "Asia/Dubai", "Iran Standard Time": "Asia/Tehran", "Pakistan Standard Time": "Asia/Karachi", "India Standard Time": "Asia/Kolkata", "Bangladesh Standard Time": "Asia/Dhaka", "Nepal Standard Time": "Asia/Kathmandu", "SE Asia Standard Time": "Asia/Bangkok", "China Standard Time": "Asia/Shanghai", "Singapore Standard Time": "Asia/Singapore", "Taipei Standard Time": "Asia/Taipei", "Tokyo Standard Time": "Asia/Tokyo", "Korea Standard Time": "Asia/Seoul", "AUS Eastern Standard Time": "Australia/Sydney", "E. Australia Standard Time": "Australia/Brisbane", "W. Australia Standard Time": "Australia/Perth", "New Zealand Standard Time": "Pacific/Auckland", "Hawaiian Standard Time": "Pacific/Honolulu", "Alaskan Standard Time": "America/Anchorage", "Pacific Standard Time": "America/Los_Angeles", "Mountain Standard Time": "America/Denver", "US Mountain Standard Time": "America/Phoenix", "Central Standard Time": "America/Chicago", "Eastern Standard Time": "America/New_York", "Atlantic Standard Time": "America/Halifax", "Newfoundland Standard Time": "America/St_Johns", "Central Standard Time (Mexico)": "America/Mexico_City", "SA Pacific Standard Time": "America/Bogota", "E. South America Standard Time": "America/Sao_Paulo", "Argentina Standard Time": "America/Argentina/Buenos_Aires", "Pacific SA Standard Time": "America/Santiago", "UTC": "UTC", "Coordinated Universal Time": "UTC",
}

func zoneName(id string) (string, bool) {
	id = strings.Trim(strings.TrimSpace(id), `"`)
	if len(id) > 200 {
		return "", false
	}
	if w := windows[id]; w != "" {
		return w, true
	}
	if ValidZone(id) {
		return id, true
	}
	// some programs write /vendor.example/2024a/Europe/Berlin
	ps := strings.Split(id, "/")
	for n := 3; n >= 2; n-- {
		if len(ps) > n {
			if s := strings.Join(ps[len(ps)-n:], "/"); ValidZone(s) {
				return s, true
			}
		}
	}
	return "", false
}

type stamp struct {
	local string // in zone
	zone  string
	day   bool
}

func parseStamp(p prop, home string) (stamp, error) {
	v := strings.TrimSpace(p.value)
	if p.params["VALUE"] == "DATE" || len(v) == 8 {
		t, err := time.Parse("20060102", v)
		if err != nil {
			return stamp{}, errors.New("a date cannot be read")
		}
		return stamp{t.Format(Local), home, true}, nil
	}
	s := stamp{zone: home}
	if strings.HasSuffix(v, "Z") {
		s.zone, v = "UTC", strings.TrimSuffix(v, "Z")
	} else if id := p.params["TZID"]; id != "" {
		z, ok := zoneName(id)
		if !ok {
			return s, fmt.Errorf("the time zone %q is unknown", cut(id))
		}
		s.zone = z
	}
	t, err := time.Parse("20060102T150405", v)
	if err != nil {
		return s, errors.New("a time cannot be read")
	}
	s.local = t.Truncate(time.Minute).Format(Local)
	if _, ok := Parse(s.local); !ok {
		return s, errors.New("the year is outside 1900 to 2200")
	}
	return s, nil
}

// in writes the stamp as local time of another zone.
func (s stamp) in(zone string) string {
	if s.zone == zone || s.day {
		return s.local
	}
	w, _ := Parse(s.local)
	t, _, _ := At(w, Zone(s.zone))
	return Wall(t.In(Zone(zone))).Format(Local)
}

var durRe = regexp.MustCompile(`^([+-]?)P(?:(\d{1,4})W)?(?:(\d{1,5})D)?(?:T(?:(\d{1,5})H)?(?:(\d{1,6})M)?(?:(\d{1,7})S)?)?$`)

func parseDuration(s string) (time.Duration, bool) {
	m := durRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil || m[1] == "-" {
		return 0, false
	}
	n := func(i int) time.Duration { x, _ := strconv.Atoi(m[i]); return time.Duration(x) }
	return n(2)*7*24*time.Hour + n(3)*24*time.Hour + n(4)*time.Hour + n(5)*time.Minute + n(6)*time.Second, true
}

// ReadICS reads the events of a file. home is used for times without a zone. Entries that
// cannot be followed exactly are left out with a reason instead of being changed silently.
func ReadICS(b []byte, home string) (Import, error) {
	var im Import
	ls, err := unfold(b)
	if err != nil {
		return im, err
	}
	if len(ls) == 0 || !strings.EqualFold(strings.TrimSpace(ls[0]), "BEGIN:VCALENDAR") {
		return im, errors.New("This is not a calendar file.")
	}
	raw := [][]prop{}
	var cur []prop
	in, depth, other := false, 0, map[string]int{}
	for _, l := range ls {
		p, ok := parseProp(l)
		if !ok {
			continue
		}
		v := strings.ToUpper(strings.TrimSpace(p.value))
		switch {
		case p.name == "BEGIN" && !in && v == "VEVENT":
			in, depth, cur = true, 0, []prop{}
		case p.name == "BEGIN" && in:
			depth++ // alarms inside an event
		case p.name == "BEGIN" && (v == "VTODO" || v == "VJOURNAL"):
			other[v]++
		case p.name == "END" && in && depth > 0:
			depth--
		case p.name == "END" && in && v == "VEVENT":
			in = false
			if raw = append(raw, cur); len(raw) > maxEvents {
				return im, fmt.Errorf("The file has more than %d events.", maxEvents)
			}
		case in && depth == 0 && len(cur) < 500:
			cur = append(cur, p)
		}
	}
	if n := other["VTODO"]; n > 0 {
		im.Notes = append(im.Notes, fmt.Sprintf("%d tasks were left out, because only events are read.", n))
	}
	at := map[string]int{}
	type single struct {
		uid, title string
		key        stamp
		c          Change
		zone       string
	}
	later := []single{}
	for i, ps := range raw {
		get := func(n string) (prop, bool) {
			for _, p := range ps {
				if p.name == n {
					return p, true
				}
			}
			return prop{}, false
		}
		text := func(n string) string { p, _ := get(n); return unescape(p.value) }
		title := Clean(text("SUMMARY"), 200)
		if title == "" {
			title = "Without a title"
		}
		skip := func(why string) { im.Skipped = append(im.Skipped, title+": "+why+".") }
		sp, ok := get("DTSTART")
		if !ok {
			skip("it has no start")
			continue
		}
		st, err := parseStamp(sp, home)
		if err != nil {
			skip(err.Error())
			continue
		}
		e := Event{UID: Clean(text("UID"), 250), Title: title, Place: Clean(text("LOCATION"), 200), Notes: strings.TrimSpace(cutTo(strings.ReplaceAll(text("DESCRIPTION"), "\r", ""), 5000)), Zone: st.zone, Start: st.local, Remind: -1, Source: "import", Ex: map[string]Change{}}
		if e.UID == "" {
			e.UID = fmt.Sprintf("import-%d-%s", i, st.local)
		}
		if st.zone == "UTC" && home != "" { // most programs write single events this way
			if _, rep := get("RRULE"); !rep {
				e.Zone, e.Start = home, st.in(home)
			}
		}
		e.Free = strings.EqualFold(text("TRANSP"), "TRANSPARENT")
		cl := strings.ToUpper(text("CLASS"))
		e.Private = cl == "PRIVATE" || cl == "CONFIDENTIAL"
		cancelled := strings.EqualFold(text("STATUS"), "CANCELLED")
		w, _ := Parse(st.local)
		if ep, ok := get("DTEND"); ok {
			en, err := parseStamp(ep, home)
			if err != nil || en.day != st.day {
				skip("its end cannot be read")
				continue
			}
			x, _ := Parse(en.local)
			if st.day {
				e.Days = max(1, daysBetween(w, x))
			} else {
				a, _, _ := At(w, Zone(st.zone))
				b, _, _ := At(x, Zone(en.zone))
				e.Minutes = int(b.Sub(a).Minutes())
			}
		} else if dp, ok := get("DURATION"); ok {
			d, ok := parseDuration(dp.value)
			if !ok {
				skip("its duration cannot be read")
				continue
			}
			e.Minutes = int(d.Minutes())
			if st.day {
				e.Days, e.Minutes = max(1, int(d.Hours()/24)), 0
			}
		} else if st.day {
			e.Days = 1
		}
		if e.Minutes < 0 || e.Minutes > 366*24*60 || e.Days > 3660 {
			skip("its length is not possible")
			continue
		}
		if rp, ok := get("RECURRENCE-ID"); ok {
			k, err := parseStamp(rp, home)
			if err != nil {
				skip(err.Error())
				continue
			}
			later = append(later, single{e.UID, title, k, Change{Cancel: cancelled, Start: e.Start, Zone: e.Zone, Minutes: e.Minutes, Days: e.Days, Title: e.Title, Place: e.Place, Notes: e.Notes}, st.zone})
			continue
		}
		if cancelled {
			skip("it was cancelled")
			continue
		}
		if rp, ok := get("RRULE"); ok {
			r, err := ParseRule(rp.value)
			if err != nil {
				skip(err.Error())
				continue
			}
			if strings.HasSuffix(r.Until, "Z") {
				t, _ := time.Parse("20060102T150405Z", r.Until)
				r.Until = Wall(t.In(Zone(e.Zone))).Format(Local)
				if st.day {
					r.Until = t.Format("2006-01-02") + "T23:59"
				}
			}
			e.Rule = r.String()
			for _, p := range ps {
				if p.name == "EXDATE" {
					for _, v := range strings.Split(p.value, ",") {
						q := p
						q.value = v
						if x, err := parseStamp(q, home); err == nil && len(e.Ex) < 5000 {
							k := x.in(e.Zone)
							if x.day && !st.day {
								k = x.local[:10] + st.local[10:]
							}
							e.Ex[k] = Change{Cancel: true}
						}
					}
				}
			}
			if r.Count > 0 && r.Count <= len(e.Ex) && e.Between(w.AddDate(0, 0, -2), w.AddDate(280, 0, 0), Fixed(Zone(home)), 1) == nil {
				skip("every date of it was cancelled")
				continue
			}
		}
		if _, ok := get("RDATE"); ok {
			im.Notes = append(im.Notes, title+": extra single dates were left out.")
		}
		if j, ok := at[e.UID]; ok {
			im.Events[j] = e // the later version of the same entry wins
			continue
		}
		at[e.UID] = len(im.Events)
		im.Events = append(im.Events, e)
	}
	for _, s := range later {
		j, ok := at[s.uid]
		if !ok || im.Events[j].Rule == "" {
			if s.c.Cancel {
				continue
			}
			e := Event{UID: Clean(s.uid+"-"+s.key.local, 280), Title: s.c.Title, Place: s.c.Place, Notes: s.c.Notes, Zone: s.c.Zone, Start: s.c.Start, Minutes: s.c.Minutes, Days: s.c.Days, Remind: -1, Source: "import", Ex: map[string]Change{}}
			if _, dup := at[e.UID]; !dup {
				at[e.UID] = len(im.Events)
				im.Events = append(im.Events, e)
			}
			continue
		}
		e := &im.Events[j]
		if len(e.Ex) < 5000 {
			e.Ex[s.key.in(e.Zone)] = s.c
		}
	}
	return im, nil
}

func cutTo(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\r", "", "\n", `\n`, ",", `\,`, ";", `\;`).Replace(s)
}

// fold writes one line in pieces of at most 75 bytes without cutting a character.
func fold(b *strings.Builder, l string) {
	n := 75
	for len(l) > n {
		k := n
		for k > 0 && !utf8.RuneStart(l[k]) {
			k--
		}
		b.WriteString(l[:k] + "\r\n ")
		l, n = l[k:], 74
	}
	b.WriteString(l + "\r\n")
}

// WriteICS writes events as an iCalendar file. With busyOnly, only the taken time is written.
func WriteICS(name string, es []Event, busyOnly bool, now time.Time) string {
	var b strings.Builder
	w := func(l string) { fold(&b, l) }
	w("BEGIN:VCALENDAR")
	w("VERSION:2.0")
	w("PRODID:-//Halfpast//Calendar//EN")
	w("CALSCALE:GREGORIAN")
	w("METHOD:PUBLISH")
	w("X-WR-CALNAME:" + escape(name))
	zones := map[string]int{}
	note := func(z, start string) {
		if t, ok := Parse(start); ok && z != "UTC" {
			if y, seen := zones[z]; !seen || t.Year() < y {
				zones[z] = t.Year()
			}
		}
	}
	list := []Event{}
	for _, e := range es {
		if e.Gone || busyOnly && e.Free {
			continue
		}
		list = append(list, e)
		if e.Days == 0 {
			note(e.Zone, e.Start)
		}
		for _, c := range e.Ex {
			if !c.Cancel && c.Days == 0 {
				note(c.Zone, c.Start)
			}
		}
	}
	ids := []string{}
	for z := range zones {
		ids = append(ids, z)
	}
	sort.Strings(ids)
	for _, z := range ids {
		writeZone(w, z, zones[z], now.Year()+5)
	}
	when := func(k, local, zone string, day bool) string {
		t, _ := Parse(local)
		switch {
		case day:
			return k + ";VALUE=DATE:" + t.Format("20060102")
		case zone == "UTC":
			return k + ":" + t.Format("20060102T150405Z")
		}
		return k + ";TZID=" + zone + ":" + t.Format("20060102T150405")
	}
	one := func(e Event, uid, start, zone string, minutes, days int, title, place, notes, extra string) {
		w("BEGIN:VEVENT")
		w("UID:" + escape(uid))
		w("DTSTAMP:" + now.UTC().Format("20060102T150405Z"))
		if extra != "" {
			w(extra)
		}
		w(when("DTSTART", start, zone, days > 0))
		t, _ := Parse(start)
		if days > 0 {
			w("DTEND;VALUE=DATE:" + t.AddDate(0, 0, days).Format("20060102"))
		} else {
			w(fmt.Sprintf("DURATION:PT%dM", minutes))
		}
		if busyOnly {
			title, place, notes = "Busy", "", ""
		}
		w("SUMMARY:" + escape(title))
		if place != "" {
			w("LOCATION:" + escape(place))
		}
		if notes != "" {
			w("DESCRIPTION:" + escape(notes))
		}
		if e.Free {
			w("TRANSP:TRANSPARENT")
		}
		if e.Private && !busyOnly {
			w("CLASS:PRIVATE")
		}
	}
	for _, e := range list {
		uid := e.UID
		if busyOnly {
			uid = fmt.Sprintf("busy-%d", e.ID)
		}
		one(e, uid, e.Start, e.Zone, e.Minutes, e.Days, e.Title, e.Place, e.Notes, "")
		if e.Rule != "" {
			r, err := ParseRule(e.Rule)
			if err == nil {
				if u, ok := Parse(r.Until); ok {
					if e.Days > 0 {
						r.Until = u.Format("20060102")
					} else {
						t, _, _ := At(u, Zone(e.Zone))
						r.Until = t.UTC().Format("20060102T150405Z")
					}
				}
				w("RRULE:" + r.String())
			}
			keys := []string{}
			for k := range e.Ex {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if e.Ex[k].Cancel {
					w(when("EXDATE", k, e.Zone, e.Days > 0))
				}
			}
			w("END:VEVENT")
			for _, k := range keys {
				if c := e.Ex[k]; !c.Cancel {
					one(e, uid, c.Start, c.Zone, c.Minutes, c.Days, c.Title, c.Place, c.Notes, when("RECURRENCE-ID", k, e.Zone, e.Days > 0))
					w("END:VEVENT")
				}
			}
			continue
		}
		w("END:VEVENT")
	}
	w("END:VCALENDAR")
	return b.String()
}

// writeZone writes the clock changes of a zone for some years.
func writeZone(w func(string), id string, from, to int) {
	loc := Zone(id)
	from = max(from, 1970)
	off := func(s int) string {
		sign := "+"
		if s < 0 {
			sign, s = "-", -s
		}
		return fmt.Sprintf("%s%02d%02d", sign, s/3600, s%3600/60)
	}
	w("BEGIN:VTIMEZONE")
	w("TZID:" + id)
	part := func(at time.Time, before, now int, name string, dst bool) {
		k := "STANDARD"
		if dst {
			k = "DAYLIGHT"
		}
		w("BEGIN:" + k)
		w("DTSTART:" + at.UTC().Add(time.Duration(before)*time.Second).Format("20060102T150405"))
		w("TZOFFSETFROM:" + off(before))
		w("TZOFFSETTO:" + off(now))
		w("TZNAME:" + name)
		w("END:" + k)
	}
	t := time.Date(from, 1, 1, 0, 0, 0, 0, time.UTC).In(loc)
	name, o := t.Zone()
	part(t, o, o, name, t.IsDST())
	for range 400 {
		_, end := t.ZoneBounds()
		if end.IsZero() || end.Year() > to {
			break
		}
		_, before := t.Zone()
		t = end.In(loc)
		name, o := t.Zone()
		part(end, before, o, name, t.IsDST())
	}
	w("END:VTIMEZONE")
}
