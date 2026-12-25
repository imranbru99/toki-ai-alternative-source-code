package say

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
)

// Wednesday 14 January 2026, 10:20 in Berlin
var now = time.Date(2026, 1, 14, 10, 20, 0, 0, cal.Zone("Europe/Berlin"))

func at(s string) time.Time {
	t, _ := time.Parse(cal.Local, s)
	x, _, _ := cal.At(t, cal.Zone("Europe/Berlin"))
	return x
}

func show(i Intent, now time.Time) string {
	out := i.Kind
	add := func(k string, v any) {
		if s := fmt.Sprint(v); s != "" && s != "0" && s != "false" {
			out += " " + k + "=" + s
		}
	}
	when := func(k string, w When) {
		if w.Shift != "" {
			add(k+"shift", w.Shift)
		}
		if w.Span != nil && i.Kind != Add {
			add(k, w.Span.From.Format("0102")+"-"+w.Span.To.Format("0102"))
		} else if w.HasDate() || w.HasTime() || w.Rule != nil || w.Span != nil {
			ss := []string{}
			for _, s := range w.Starts(now, cal.Fixed(cal.Zone("Europe/Berlin")), 0, w.Whole) {
				x := s.Local[2:]
				if s.Days > 0 {
					x = fmt.Sprintf("%s+%dd", s.Local[2:10], s.Days)
				} else if s.Minutes > 0 {
					x += fmt.Sprintf("+%d", s.Minutes)
				}
				if s.Zone != "Europe/Berlin" {
					x += "[" + s.Zone + "]"
				}
				ss = append(ss, x)
			}
			add(k, strings.Join(ss, "|"))
		} else if w.Minutes > 0 {
			add(k+"min", w.Minutes)
		}
		if w.Rule != nil {
			add("rule", w.Rule)
		}
		if w.RuleLen > 0 {
			add("rulelen", w.RuleLen)
		}
		if w.Part != "" {
			add(k+"part", w.Part)
		}
		if w.Remind != -1 && i.Kind == Add {
			add("remind", w.Remind)
		}
	}
	add("title", i.Title)
	add("target", i.Target)
	add("place", i.Place)
	when("when", i.When)
	when("to", i.To)
	add("minutes", i.Minutes)
	add("longer", i.Longer)
	add("travel", i.Travel)
	add("scope", i.Scope)
	add("private", i.Private)
	add("city", i.City)
	add("pref", i.Pref)
	add("value", i.Value)
	add("value2", i.Value2)
	if i.Why != "" {
		out += " why"
	}
	return out
}

func TestLines(t *testing.T) {
	for _, x := range [][2]string{
		// adding
		{"lunch with Ana Thursday 12:30 for an hour", "add title=Lunch with Ana when=26-01-15T12:30+60"},
		{"Lunch with Ana on Thursday at 12:30 at Café Mira", "add title=Lunch with Ana place=Café Mira when=26-01-15T12:30"},
		{"dentist tomorrow 3pm", "add title=Dentist when=26-01-15T15:00"},
		{"add dentist tomorrow at 15:15 for 45 minutes", "add title=Dentist when=26-01-15T15:15+45"},
		{"call mum at 7pm", "add title=Call mum when=26-01-14T19:00"},
		{"call mum at 9", "add title=Call mum when=26-01-14T21:00"},
		{"breakfast at 9", "add title=Breakfast when=26-01-15T09:00"},
		{"meeting tomorrow at 8", "add title=Meeting when=26-01-15T08:00|26-01-15T20:00"},
		{"dinner with Sam tomorrow at 8", "add title=Dinner with Sam when=26-01-15T20:00"},
		{"coffee tomorrow at 3", "add title=Coffee when=26-01-15T15:00"},
		{"workshop Friday 9-12", "add title=Workshop when=26-01-16T09:00+180"},
		{"workshop Friday from 10 to 2", "add title=Workshop when=26-01-16T10:00+240"},
		{"standup every weekday at 9:15 for 15 minutes", "add title=Standup when=26-01-15T09:15+15 rule=FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"},
		{"yoga every Tuesday and Thursday 18:00-19:00", "add title=Yoga when=26-01-15T18:00+60 rule=FREQ=WEEKLY;BYDAY=TU,TH"},
		{"rent on the 1st of every month", "add title=Rent when=26-02-01+1d rule=FREQ=MONTHLY"},
		{"pay rent every month on the 1st", "add title=Pay rent when=26-02-01+1d rule=FREQ=MONTHLY;BYMONTHDAY=1"},
		{"board meeting every first Monday of the month at 10:00", "add title=Board meeting when=26-02-02T10:00 rule=FREQ=MONTHLY;BYDAY=1MO"},
		{"retro every other Friday 16:00 until 30 June", "add title=Retro when=26-01-16T16:00 rule=FREQ=WEEKLY;INTERVAL=2;BYDAY=FR;UNTIL=2026-06-30T23:59"},
		{"physio every Monday 17:30, 6 times", "add title=Physio when=26-01-19T17:30 rule=FREQ=WEEKLY;BYDAY=MO;COUNT=6"},
		{"Ana's birthday every year on 3 March", "add title=Ana's birthday when=26-03-03+1d rule=FREQ=YEARLY"},
		{"holiday from 3 to 8 March", "add title=Holiday when=26-03-03+6d"},
		{"conference 2 February for 3 days", "add title=Conference when=26-02-02+3d"},
		{"call with Yuki tomorrow 9:00 Tokyo time", "add title=Call with Yuki when=26-01-15T09:00[Asia/Tokyo]"},
		{"call in half an hour", "add title=Call when=26-01-14T10:50"},
		{"stretch in 90 minutes", "add title=Stretch when=26-01-14T11:50"},
		{"visit to the plant on Friday 10:00 with 40 minutes travel", "add title=Visit to the plant when=26-01-16T10:00 travel=40"},
		{"therapy tomorrow 17:00, private", "add title=Therapy when=26-01-15T17:00 private=true"},
		{"train to Prague Saturday 07:40, remind me an hour before", "add title=Train to Prague when=26-01-17T07:40 remind=60"},
		{"\"at 5 in the morning\" screening Friday 20:00", "add title=at 5 in the morning when=26-01-16T20:00"},
		{"review half past two tomorrow", "add title=Review when=26-01-15T14:30"},
		{"review tomorrow quarter to four", "add title=Review when=26-01-15T15:45"},
		{"review tomorrow quarter to 4", "add title=Review when=26-01-15T15:45"},
		// moving
		{"move my dentist to next week", "move target=dentist toshift=week"},
		{"move dentist to Friday at 3pm", "move target=dentist to=26-01-16T15:00"},
		{"move the call to Berlin on Tuesday to Thursday 10:00", "move target=call to Berlin when=26-01-20+1d to=26-01-15T10:00"},
		{"move lunch with Ana on Thursday to 13:00", "move target=lunch with Ana when=26-01-15+1d to=26-01-14T13:00"},
		{"push standup by 30 minutes", "shift target=standup minutes=30"},
		{"bring the review forward by an hour", "shift target=review minutes=-60"},
		{"move yoga two days", "move target=yoga two days why"},
		{"move yoga by two days", "shift target=yoga minutes=2880"},
		{"move all yoga to 19:00", "move target=yoga to=26-01-14T19:00 scope=all"},
		{"extend workshop by 30 minutes", "length target=workshop minutes=30 longer=true"},
		{"make lunch with Ana 90 minutes", "length target=lunch with Ana minutes=90"},
		{"rename workshop to Go training", "rename title=Go training target=workshop"},
		{"postpone dentist", "move target=dentist why"},
		// removing
		{"cancel lunch with Ana on Thursday", "cancel target=lunch with Ana when=26-01-15+1d"},
		{"cancel every yoga", "cancel target=yoga scope=all"},
		{"delete it", "cancel target=it"},
		// looking
		{"when am I free for two hours before Friday?", "free when=0114-0115"},
		{"when am I free next week for 45 minutes in the morning", "free when=0119-0125 whenpart=morning"},
		{"am I free tomorrow at 15:00?", "free when=26-01-15T15:00"},
		{"find 90 minutes this week", "free when=0114-0118"},
		{"what's on tomorrow?", "show when=26-01-15+1d"},
		{"show me next week", "show when=0119-0125"},
		{"what do I have on Friday", "show when=26-01-16+1d"},
		{"friday", "show when=26-01-16+1d"},
		{"when is my dentist?", "find target=dentist"},
		// travel and preferences
		{"I'm in Tokyo from 3 to 8 March", "trip when=0303-0308 city=Asia/Tokyo"},
		{"no meetings before 10", "setting pref=before value=600"},
		{"no meetings after 5", "setting pref=after value=1020"},
		{"no meetings on Friday", "setting pref=day"},
		{"leave 15 minutes between meetings", "setting pref=buffer value=15"},
		{"keep lunch free from 12:00 to 13:00", "setting pref=lunch value=720 value2=780"},
		// short words
		{"undo", "undo"}, {"yes", "yes"}, {"never mind", "no"}, {"help", "help"},
		// parts that are not understood are named, not dropped
		{"gym mon wed fri 7am", "add title=Gym mon wed when=26-01-16T07:00 why"},
		{"Mum's visit Saturday and Sunday", "add title=Mum's visit Sunday when=26-01-17+1d why"},
		{"pick up kids at 3:15 every school day", "add title=Pick up kids every school day when=26-01-14T15:15 why"},
		{"meeting march 3pm", "add title=Meeting march when=26-01-14T15:00 why"},
		{"workshop from Monday to Wednesday 10:00", "add title=Workshop when=26-01-19+3d why"},
		// more ways to say it
		{"Flight BA123 to London Friday 6:45am", "add title=Flight BA123 to London when=26-01-16T06:45"},
		{"focus time tomorrow 9 to 11", "add title=Focus time when=26-01-15T09:00+120"},
		{"read chapter 3 to 5 tomorrow at 20:00", "add title=Read chapter 3 to 5 when=26-01-15T20:00"},
		{"call w/ Dana 4pm-5pm EST", "add title=Call w/ Dana when=26-01-14T16:00+60[America/New_York]"},
		{"book 45 minutes with Ana on Friday", "add title=Meeting with Ana when=26-01-16+1d"},
		{"block two hours on Friday for writing", "add title=Writing when=26-01-16+1d"},
		{"cancel tomorrow's lunch", "cancel target=lunch when=26-01-15+1d"},
		{"move standup to 9:30 from now on", "move target=standup to=26-01-15T09:30 scope=following"},
		{"move yoga on Thursday to Friday, only this one", "move target=yoga when=26-01-15+1d to=26-01-16+1d scope=this"},
		{"move lunch to 13", "move target=lunch to=26-01-14T13:00"},
		{"move lunch, the whole series, to 13:00", "move target=lunch to=26-01-14T13:00 scope=all"},
		{"it should start at 5", "move target=it to=26-01-14T17:00"},
		{"make it an hour long", "length target=it minutes=60"},
		{"New Year's Eve party 31 December 21:00 until 1am", "add title=New Year's Eve party when=26-12-31T21:00+240"},
		{"how does my week look?", "show when=0114-0118"},
		// not understood
		{"the weather is nice", "unknown why"},
		{"xyzzy", "unknown why"},
		{"what is the meaning of life", "unknown why"},
		{"dentist on 31 February", "add title=Dentist why"},
		{"dentist 30/2/2026", "add title=Dentist why"},
		{"dentist at 25:00", "add title=Dentist why"},
	} {
		if got := show(Read(x[0], cal.Wall(now)), now); got != x[1] {
			t.Errorf("%s\n got %s\nwant %s", x[0], got, x[1])
		}
	}
}

func TestDates(t *testing.T) {
	for _, x := range [][3]string{
		// midnight
		{"2026-01-14T23:50", "call at 00:30", "26-01-15T00:30"},
		{"2026-01-14T23:50", "call tomorrow at midnight", "26-01-16T00:00|26-01-15T00:00"},
		{"2026-01-14T22:00", "party tonight at midnight", "26-01-15T00:00"},
		{"2026-01-14T22:00", "drinks tonight 23:00-01:30", "26-01-14T23:00+150"},
		{"2026-01-15T00:40", "call tomorrow at 10:00", "26-01-16T10:00|26-01-15T10:00"},
		{"2026-01-14T22:00", "flight tonight at 1am", "26-01-15T01:00"},
		{"2026-01-14T23:58", "call in 5 minutes", "26-01-15T00:05"},
		// New Year
		{"2026-12-31T20:00", "brunch tomorrow at 11:00", "27-01-01T11:00"},
		{"2026-12-30T12:00", "review 5 January 10:00", "27-01-05T10:00"},
		{"2026-12-31T23:30", "call in an hour", "27-01-01T00:30"},
		{"2026-12-28T12:00", "party Thursday 22:00 until 02:00", "26-12-31T22:00+240"},
		{"2026-12-28T12:00", "yoga every Friday 18:00", "27-01-01T18:00"},
		// clocks
		{"2026-03-28T12:00", "call tomorrow at 02:30", "26-03-29T03:30"},
		{"2026-10-24T12:00", "call tomorrow at 02:30", "26-10-25T02:30"},
		{"2026-03-29T01:30", "tea in an hour", "26-03-29T03:30"},
		{"2026-10-25T01:30", "tea in two hours", "26-10-25T02:30"},
		// two readings
		{"2026-01-14T10:20", "call next Friday 10:00", "26-01-23T10:00|26-01-16T10:00"},
		{"2026-01-16T10:20", "call next Tuesday 10:00", "26-01-20T10:00"},
		{"2026-01-14T10:20", "call Wednesday 09:00", "26-01-21T09:00"},
		{"2026-01-14T10:20", "call Wednesday 11:00", "26-01-14T11:00|26-01-21T11:00"},
		{"2026-01-14T10:20", "trip 3/4 10:00", "26-04-03T10:00|26-03-04T10:00"},
		{"2026-01-14T10:20", "trip 13/4 10:00", "26-04-13T10:00"},
		{"2026-01-14T10:20", "trip 4/13 10:00", "26-04-13T10:00"},
		{"2026-01-14T10:20", "trip 3.4. 10:00", "26-04-03T10:00"},
		{"2026-01-14T10:20", "exam 29 February 10:00", "28-02-29T10:00"},
		{"2026-01-31T10:20", "exam in a month at 10:00", "26-02-28T10:00"},
		{"2026-01-14T10:20", "exam May 3 at 3pm", "26-05-03T15:00"},
		{"2026-01-14T10:20", "exam on the 31st at 10:00", "26-01-31T10:00"},
		{"2026-02-10T10:20", "exam on the 31st at 10:00", "26-03-31T10:00"},
		{"2026-01-14T10:20", "exam yesterday at 10:00", "26-01-13T10:00"},
	} {
		n := at(x[0])
		i := Read(x[1], cal.Wall(n))
		got := ""
		for k, s := range i.When.Starts(n, cal.Fixed(cal.Zone("Europe/Berlin")), 0, false) {
			if k > 0 {
				got += "|"
			}
			got += s.Local[2:]
			if s.Minutes > 0 {
				got += fmt.Sprintf("+%d", s.Minutes)
			}
		}
		if got != x[2] || i.Kind != Add {
			t.Errorf("%s: %s\n got %s (%s, %s)\nwant %s", x[0], x[1], got, i.Kind, i.Why, x[2])
		}
	}
}

func TestNotes(t *testing.T) {
	note := func(when, s string) string {
		n := at(when)
		i := Read(s, cal.Wall(n))
		return strings.Join(i.When.Starts(n, cal.Fixed(cal.Zone("Europe/Berlin")), 60, false)[0].Notes, " ")
	}
	for _, x := range [][3]string{
		{"2026-03-28T12:00", "call tomorrow at 02:30", "clocks go forward"},
		{"2026-10-24T12:00", "call tomorrow at 02:30", "twice"},
		{"2026-12-30T12:00", "call 5 January 10:00", "2027"},
		{"2026-01-14T12:00", "call yesterday 10:00", "past"},
		{"2026-01-14T12:00", "coffee tomorrow at 3", "afternoon"},
	} {
		if got := note(x[0], x[1]); !strings.Contains(got, x[2]) {
			t.Errorf("%s: %q", x[1], got)
		}
	}
}

func TestCities(t *testing.T) {
	for c, z := range cities {
		if !cal.ValidZone(z) {
			t.Error(c, z)
		}
	}
	for _, bad := range []string{"", "Local", "../etc/passwd", "nowhere"} {
		if _, ok := City(bad); ok {
			t.Error("accepted", bad)
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, s := range []string{"lunch with Ana Thursday 12:30 for an hour", "move x to 3/4 at 25", "from 3 to 3", "every 0 days", "in 999999999 weeks", "1.1.1", "@@,, ¦", "move \x87 to 0", "move ȺȺȺ İİ to friday"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		began := time.Now()
		i := Read(s, cal.Wall(now))
		defer func() {
			if d := time.Since(began); d > 2*time.Second {
				t.Errorf("%v for %q", d, s)
			}
		}()
		if i.Kind == "" || i.Kind == Unknown && i.Why == "" {
			t.Error("no answer for", s)
		}
		for _, w := range []When{i.When, i.To} {
			w.Starts(now, cal.Fixed(time.UTC), 60, false)
			if w.Rule != nil {
				if _, err := cal.ParseRule(w.Rule.String()); err != nil {
					t.Error(s, err)
				}
			}
		}
	})
}
