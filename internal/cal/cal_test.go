package cal

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

var utc = Fixed(time.UTC)

func day(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func keys(e Event, from, to string) string {
	out := []string{}
	for _, o := range e.Between(day(from), day(to), Fixed(Zone(e.Zone)), 500) {
		out = append(out, o.Local[2:])
	}
	return strings.Join(out, " ")
}

func TestRules(t *testing.T) {
	for _, x := range [][5]string{
		{"2026-01-05T09:00", "FREQ=WEEKLY", "2026-01-01", "2026-01-20", "26-01-05T09:00 26-01-12T09:00 26-01-19T09:00"},
		{"2026-01-06T09:00", "FREQ=WEEKLY;BYDAY=TU,TH;COUNT=3", "2026-01-01", "2026-03-01", "26-01-06T09:00 26-01-08T09:00 26-01-13T09:00"},
		{"2026-01-06T09:00", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TU", "2026-01-01", "2026-02-03", "26-01-06T09:00 26-01-19T09:00 26-01-20T09:00 26-02-02T09:00"},
		{"2026-01-31T09:00", "FREQ=MONTHLY", "2026-01-01", "2026-06-01", "26-01-31T09:00 26-03-31T09:00 26-05-31T09:00"},
		{"2026-01-31T09:00", "FREQ=MONTHLY;BYMONTHDAY=-1", "2026-01-01", "2026-04-01", "26-01-31T09:00 26-02-28T09:00 26-03-31T09:00"},
		{"2026-01-30T09:00", "FREQ=MONTHLY;BYDAY=-1FR", "2026-01-01", "2026-04-01", "26-01-30T09:00 26-02-27T09:00 26-03-27T09:00"},
		{"2026-01-30T17:00", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", "2026-01-01", "2026-04-01", "26-01-30T17:00 26-02-27T17:00 26-03-31T17:00"},
		{"2024-02-29T09:00", "FREQ=YEARLY", "2024-01-01", "2033-01-01", "24-02-29T09:00 28-02-29T09:00 32-02-29T09:00"},
		{"2026-03-29T09:00", "FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU", "2026-01-01", "2028-01-01", "26-03-29T09:00 27-03-28T09:00"},
		{"2025-12-30T23:30", "FREQ=DAILY;UNTIL=20260101T235900", "2025-12-01", "2026-02-01", "25-12-30T23:30 25-12-31T23:30 26-01-01T23:30"},
		{"1990-01-01T08:00", "FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR", "2026-01-02", "2026-01-07", "26-01-02T08:00 26-01-05T08:00 26-01-06T08:00"},
	} {
		e := Event{Start: x[0], Rule: x[1], Zone: "Europe/Berlin", Minutes: 30}
		if got := keys(e, x[2], x[3]); got != x[4] {
			t.Errorf("%s\n got %s\nwant %s", x[1], got, x[4])
		}
		r, err := ParseRule(x[1])
		if err != nil {
			t.Fatal(err)
		}
		if again, err := ParseRule(r.String()); err != nil || again.String() != r.String() {
			t.Error("the rule does not survive writing", r, err)
		}
	}
	for _, bad := range []string{"", "FREQ=SECONDLY", "FREQ=DAILY;INTERVAL=0", "FREQ=DAILY;INTERVAL=99999", "FREQ=WEEKLY;BYDAY=XX", "FREQ=DAILY;BYHOUR=1,2", "FREQ=YEARLY;BYWEEKNO=3", "FREQ=DAILY;COUNT=2;UNTIL=20260101", "FREQ=DAILY;FREQ=DAILY", "FREQ=MONTHLY;BYDAY=9MO", "INTERVAL=2", "FREQ=DAILY;UNTIL=soon"} {
		if _, err := ParseRule(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestEndlessRulesAreCheap(t *testing.T) {
	at := time.Now()
	for _, r := range []string{"FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30", "FREQ=DAILY;BYMONTH=2;BYMONTHDAY=31", "FREQ=MONTHLY;INTERVAL=12;BYMONTHDAY=31", "FREQ=DAILY;COUNT=100000", "FREQ=DAILY"} {
		e := Event{Start: "1900-02-01T00:00", Rule: r, Zone: "UTC", Minutes: 1}
		e.Between(day("2190-01-01"), day("2200-01-01"), utc, 2000)
	}
	if d := time.Since(at); d > 3*time.Second {
		t.Error("too slow:", d)
	}
}

func TestClockChanges(t *testing.T) {
	b := Zone("Europe/Berlin")
	w, _ := Parse("2026-03-29T02:30")
	if x, missing, _ := At(w, b); !missing || x.Format("15:04 -0700") != "03:30 +0200" {
		t.Error("spring", x, missing)
	}
	w, _ = Parse("2026-10-25T02:30")
	if x, _, twice := At(w, b); !twice || x.Format("15:04 -0700") != "02:30 +0200" {
		t.Error("autumn", x, twice)
	}
	// the clock time of a series stays, the moment moves
	e := Event{Start: "2026-03-23T09:00", Rule: "FREQ=WEEKLY", Zone: "Europe/Berlin", Minutes: 60}
	os := e.Between(day("2026-03-20"), day("2026-04-02"), utc, 9)
	if len(os) != 2 || os[0].Start.UTC().Hour() != 8 || os[1].Start.UTC().Hour() != 7 {
		t.Error(os)
	}
	// Lord Howe moves by half an hour, Samoa skipped a day
	w, _ = Parse("2026-10-04T02:15")
	if x, missing, _ := At(w, Zone("Australia/Lord_Howe")); !missing || x.Format("15:04") != "02:45" {
		t.Error(x, missing)
	}
	if m := Midnight(day("2026-03-08"), Fixed(Zone("America/Havana"))); m.Format("15:04") != "01:00" {
		t.Error("a day may start at one:", m)
	}
}

func series() Event {
	return Event{ID: 7, Rev: 3, UID: "u", Title: "Yoga", Zone: "Europe/Berlin", Start: "2026-01-05T18:00", Minutes: 60, Rule: "FREQ=WEEKLY", Ex: map[string]Change{"2026-01-12T18:00": {Cancel: true}, "2026-01-26T18:00": {Start: "2026-01-27T19:00", Zone: "Europe/Berlin", Minutes: 60, Title: "Yoga"}}}
}

func TestSeriesEdits(t *testing.T) {
	view := Fixed(Zone("Europe/Berlin"))
	o, ok := series().Find("2026-01-19T18:00", view)
	if !ok {
		t.Fatal("not found")
	}
	d := o.Same()
	d.Start = "2026-01-21T07:30"
	all := func(ps []Pair) string {
		s := []string{}
		for _, p := range ps {
			s = append(s, keys(*p.New, "2026-01-01", "2026-02-12"))
		}
		return strings.Join(s, " | ")
	}
	for _, x := range [][2]string{
		{This, "26-01-05T18:00 26-01-21T07:30 26-01-27T19:00 26-02-02T18:00 26-02-09T18:00"},
		{Following, "26-01-05T18:00 | 26-01-21T07:30 26-01-27T19:00 26-02-04T07:30 26-02-11T07:30"},
		{Whole, "26-01-07T07:30 26-01-21T07:30 26-01-27T19:00 26-02-04T07:30 26-02-11T07:30"},
	} {
		if got := all(o.Apply(d, x[0], "new")); got != x[1] {
			t.Errorf("%s\n got %s\nwant %s", x[0], got, x[1])
		}
	}
	for _, x := range [][2]string{{This, "26-01-05T18:00 26-01-27T19:00 26-02-02T18:00 26-02-09T18:00"}, {Following, "26-01-05T18:00"}, {Whole, ""}} {
		if got := all(o.Drop(x[0])); got != x[1] {
			t.Errorf("drop %s: %s", x[0], got)
		}
	}
	if _, ok := series().Find("2026-01-12T18:00", view); ok {
		t.Error("a cancelled start was found")
	}
	if _, ok := series().Find("2026-01-13T18:00", view); ok {
		t.Error("a start outside the rule was found")
	}
	if e := series(); len(e.Ex) != 2 || e.Start != "2026-01-05T18:00" {
		t.Error("the original changed")
	}
	// a count is shared between the parts
	c := Event{Zone: "UTC", Start: "2026-01-05T10:00", Rule: "FREQ=DAILY;COUNT=5", Minutes: 10}
	o, _ = c.Find("2026-01-07T10:00", utc)
	d = o.Same()
	d.Start = "2026-01-07T11:00"
	if got := all(o.Apply(d, Following, "x")); got != "26-01-05T10:00 26-01-06T10:00 | 26-01-07T11:00 26-01-08T11:00 26-01-09T11:00" {
		t.Error(got)
	}
	// one of two weekdays moves, the other stays
	c = Event{Zone: "UTC", Start: "2026-01-06T10:00", Rule: "FREQ=WEEKLY;BYDAY=TU,TH", Minutes: 10}
	o, _ = c.Find("2026-01-15T10:00", utc)
	d = o.Same()
	d.Start = "2026-01-16T10:00"
	if got := all(o.Apply(d, Whole, "x")); !strings.HasPrefix(got, "26-01-06T10:00 26-01-09T10:00 26-01-13T10:00 26-01-16T10:00") {
		t.Error(got)
	}
}

func TestEndedPartStaysEnded(t *testing.T) {
	view := Fixed(Zone("Europe/Berlin"))
	o, _ := series().Find("2026-01-19T18:00", view)
	ps := o.Drop(Following)
	first, ok := ps[0].New.Find("2026-01-05T18:00", view)
	if !ok {
		t.Fatal("lost")
	}
	d := first.Same()
	d.Start = "2026-01-05T21:00"
	if got := keys(*first.Apply(d, Whole, "x")[0].New, "2026-01-01", "2026-04-01"); got != "26-01-05T21:00" {
		t.Error(got)
	}
}

// Random edits must keep every other start of a series where it was.
func TestRandomThisEdits(t *testing.T) {
	rnd := rand.New(rand.NewSource(4))
	for range 300 {
		e := Event{Zone: "America/New_York", Start: "2026-02-25T01:30", Minutes: 45, Rule: []string{"FREQ=DAILY", "FREQ=WEEKLY;BYDAY=MO,WE,FR", "FREQ=DAILY;INTERVAL=3"}[rnd.Intn(3)]}
		view := Fixed(Zone(e.Zone))
		os := e.Between(day("2026-02-01"), day("2026-04-01"), view, 500)
		o := os[rnd.Intn(len(os))]
		d := o.Same()
		d.Start = fmt.Sprintf("2026-03-%02dT%02d:15", 1+rnd.Intn(28), rnd.Intn(24))
		n := *o.Apply(d, This, "")[0].New
		after := n.Between(day("2026-01-01"), day("2026-04-01"), view, 500)
		if len(after) != len(os) {
			t.Fatal("a start was lost or added", d.Start, len(os), len(after))
		}
		moved := 0
		for _, a := range after {
			if a.Moved {
				moved++
				if a.Local != d.Start {
					t.Fatal("moved to the wrong place")
				}
			}
		}
		if moved != 1 {
			t.Fatal("moved", moved)
		}
	}
}

func TestGaps(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 1, 5, h, m, 0, 0, time.UTC) }
	open := []Span{{at(9, 0), at(17, 0)}}
	taken := []Span{{at(12, 0), at(13, 0)}, {at(8, 0), at(9, 30)}, {at(12, 30), at(14, 0)}, {at(16, 45), at(18, 0)}}
	show := func(ss []Span) string {
		s := ""
		for _, x := range ss {
			s += x.Start.Format("15:04-") + x.End.Format("15:04 ")
		}
		return s
	}
	if s := show(Gaps(open, taken, time.Hour, 0)); s != "09:30-12:00 14:00-16:45 " {
		t.Error(s)
	}
	if s := show(Gaps(open, taken, time.Hour, 15*time.Minute)); s != "09:45-11:45 14:15-16:30 " {
		t.Error(s)
	}
	if s := show(Gaps(open, nil, 9*time.Hour, 0)); s != "" {
		t.Error(s)
	}
}

const sample = "BEGIN:VCALENDAR\r\nBEGIN:VTIMEZONE\r\nTZID:W. Europe Standard Time\r\nBEGIN:STANDARD\r\nDTSTART:16010101T030000\r\nRRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:a\r\nSUMMARY:Team\\, weekly\\nmeeting\r\nDTSTART;TZID=\"W. Europe Standard Time\":20260105T090000\r\nDTEND;TZID=\"W. Europe Standard Time\":20260105T100000\r\nRRULE:FREQ=WEEKLY;UNTIL=20260202T080000Z\r\nEXDATE;TZID=W. Europe Standard Time:20260112T090000\r\nBEGIN:VALARM\r\nSUMMARY:no\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a\r\nRECURRENCE-ID:20260119T080000Z\r\nSUMMARY:Team moved\r\nDTSTART:20260120T100000Z\r\nDURATION:PT1H30M\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:b\r\nSUMMARY:Holi\r\n day\r\nDTSTART;VALUE=DATE:20260110\r\nDTEND;VALUE=DATE:20260113\r\nTRANSP:TRANSPARENT\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:c\r\nSUMMARY:Odd zone\r\nDTSTART;TZID=Mars/Base:20260110T100000\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:d\r\nSUMMARY:Too often\r\nDTSTART:20260110T100000Z\r\nRRULE:FREQ=MINUTELY\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestReadAndWrite(t *testing.T) {
	im, err := ReadICS([]byte(sample), "Europe/Berlin")
	if err != nil || len(im.Events) != 2 || len(im.Skipped) != 2 {
		t.Fatal(err, len(im.Events), im.Skipped)
	}
	check := func(name string, es []Event) {
		t.Helper()
		a, b := es[0], es[1]
		if got := keys(a, "2026-01-01", "2026-03-01"); got != "26-01-05T09:00 26-01-20T11:00 26-01-26T09:00 26-02-02T09:00" {
			t.Error(name, got)
		}
		if a.Title != "Team, weekly meeting" || a.Minutes != 60 || b.Title != "Holiday" || b.Days != 3 || !b.Free {
			t.Errorf("%s %+v %+v", name, a, b)
		}
	}
	check("read", im.Events)
	im.Events[0].ID, im.Events[1].ID = 1, 2
	out := WriteICS("Mine", im.Events, false, day("2026-01-05"))
	again, err := ReadICS([]byte(out), "Asia/Tokyo")
	if err != nil || len(again.Skipped) > 0 {
		t.Fatal(err, again.Skipped)
	}
	check("written", again.Events)
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Error("long line", l)
		}
	}
	busy := WriteICS("Mine", im.Events, true, day("2026-01-05"))
	for _, s := range []string{"Team", "Holiday", "UID:a"} {
		if strings.Contains(busy, s) {
			t.Error("busy times show", s)
		}
	}
}

func TestHostileFiles(t *testing.T) {
	head := "BEGIN:VCALENDAR\n"
	many := head + strings.Repeat("BEGIN:VEVENT\nDTSTART:20260101T100000Z\nEND:VEVENT\n", maxEvents+1)
	for n, s := range map[string]string{"empty": "", "page": "<html>", "large": head + strings.Repeat("x", MaxFile), "many": many, "binary": head + "\xff\xfe"} {
		if _, err := ReadICS([]byte(s), "UTC"); err == nil {
			t.Error("accepted", n)
		}
	}
	at := time.Now()
	for _, s := range []string{
		"DTSTART:99990101T000000Z", "DTSTART:00000000T000000Z", "DTSTART;TZID=../../etc/passwd:20260101T100000", "DTSTART;TZID=Local:20260101T100000", "DTSTART:20260101T100000Z\nDURATION:P99999W", "DTSTART:20260101T100000Z\nDTEND:20250101T100000Z", "DTSTART:20260101T100000Z\nDURATION:-PT1H",
		"DTSTART:20260101T100000Z\nRRULE:FREQ=DAILY;INTERVAL=0", "RRULE:FREQ=DAILY",
	} {
		im, err := ReadICS([]byte(head+"BEGIN:VEVENT\nSUMMARY:x\n"+s+"\nEND:VEVENT\n"), "UTC")
		if err != nil || len(im.Events) != 0 || len(im.Skipped) != 1 {
			t.Error(s, err, im)
		}
	}
	im, err := ReadICS([]byte(head+"BEGIN:VEVENT\nSUMMARY:"+strings.Repeat("a", 90000)+"\nDTSTART:20260101T100000Z\nRRULE:FREQ=DAILY;COUNT=99999\nEXDATE:"+strings.Repeat("20260101T100000Z,", 60000)+"\nEND:VEVENT\nBEGIN:VEVENT\nBEGIN:VEVENT\nBEGIN:VALARM"), "UTC")
	if err != nil || len(im.Events) != 1 || len(im.Events[0].Title) > 200 {
		t.Error(err, len(im.Events))
	}
	if d := time.Since(at); d > 3*time.Second {
		t.Error("too slow", d)
	}
}

func FuzzReadICS(f *testing.F) {
	f.Add([]byte(sample))
	f.Fuzz(func(t *testing.T, b []byte) {
		im, err := ReadICS(b, "Europe/Berlin")
		if err != nil {
			return
		}
		for i := range im.Events {
			im.Events[i].ID = int64(i + 1)
			im.Events[i].Between(day("2026-01-01"), day("2026-03-01"), utc, 100)
		}
		again, err := ReadICS([]byte(WriteICS("x", im.Events, false, day("2026-01-01"))), "Europe/Berlin")
		if err != nil {
			t.Fatal("own output is not readable:", err)
		}
		_ = again
	})
}
