// Package say understands one line of plain English about a calendar. It works with
// fixed rules. Where a line can mean two things, it returns both readings.
package say

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
)

//go:embed cities.txt
var cityList string

var cities = map[string]string{}

func init() {
	for _, l := range strings.Split(strings.TrimSpace(cityList), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "|")
		cities[k] = v
	}
}

// City returns the time zone of a well-known city, or of a zone name such as Europe/Berlin.
func City(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if z := cities[strings.ToLower(s)]; z != "" {
		return z, true
	}
	if strings.Contains(s, "/") && cal.ValidZone(s) {
		return s, true
	}
	return "", false
}

// Clock is a time of day in minutes. 1440 is the end of the day.
type Clock struct {
	Min  int
	Note string
}

// Range is a period of whole days.
type Range struct {
	From, To time.Time // both included
	Words    string
}

// When is everything a line says about time.
type When struct {
	Dates   []time.Time // readings of the date
	Said    string      // the word used, for notes
	Times   []Clock     // readings of the start
	Minutes int         // length, 0 when not said
	Days    int         // whole days
	Shift   string      // "week" or "month" for “next week” and “next month”
	Span    *Range
	Part    string // morning, afternoon or evening
	Rule    *cal.Rule
	RuleLen int // days that a series lasts
	Moment  *time.Time
	Zone    string
	Remind  int // -1 when not said
	Whole   bool
	Same    bool // a move that keeps the time of day
	Notes   []string
	Problem string
}

// HasDate and HasTime report what was said.
func (w *When) HasDate() bool { return len(w.Dates) > 0 || w.Moment != nil }

// HasTime reports whether a time of day was said.
func (w *When) HasTime() bool { return len(w.Times) > 0 || w.Moment != nil }

func (w *When) some() bool {
	return w.HasDate() || w.HasTime() || w.Rule != nil || w.Span != nil || w.Shift != "" || w.Minutes > 0 || w.Days > 0 || w.Part != ""
}

// line is the text that is still to be understood.
type line struct {
	s   string
	now time.Time // local time written in UTC
}

const gone = " ¦ "

func (l *line) take(re *regexp.Regexp) []string {
	m := re.FindStringSubmatchIndex(l.s)
	if m == nil {
		return nil
	}
	out := make([]string, len(m)/2)
	for i := range out {
		if m[2*i] >= 0 {
			out[i] = strings.ToLower(strings.TrimSpace(l.s[m[2*i]:m[2*i+1]]))
		}
	}
	l.s = l.s[:m[0]] + gone + l.s[m[1]:]
	return out
}

func re(s string) *regexp.Regexp {
	s = strings.NewReplacer("NUM", num, "MONTH", months, "DAY", days, "CLK", clk).Replace(s)
	return regexp.MustCompile(`(?i)` + s)
}

const (
	num    = `(\d+(?:[.,]\d+)?|an?|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|fifteen|twenty|thirty|forty-five|forty|sixty|ninety|couple of|a couple of)`
	months = `(january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|jun|jul|aug|sept|sep|oct|nov|dec)`
	days   = `(monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tues|tue|wed|thurs|thur|thu|fri|sat|sun)s?`
	clk    = `(\d{1,2})(?:[:.](\d{2}))?\s*(am|pm|a\.m\.|p\.m\.|h\b|o'clock)?`
)

var numbers = map[string]float64{"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "fifteen": 15, "twenty": 20, "thirty": 30, "forty": 40, "forty-five": 45, "sixty": 60, "ninety": 90, "couple of": 2, "a couple of": 2}

func number(s string) float64 {
	if n, ok := numbers[s]; ok {
		return n
	}
	n, _ := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	return n
}

func month(s string) time.Month {
	return time.Month(slices.Index([]string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}, s[:3]) + 1)
}

func weekday(s string) time.Weekday {
	return time.Weekday(slices.Index([]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}, strings.ToLower(s[:3])))
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func monday(t time.Time) time.Time {
	return midnight(t).AddDate(0, 0, -(int(t.Weekday())+6)%7)
}

// durations

var (
	reHalf     = re(`(?:\b(?:for|lasting|takes?)\s+)?\b(?:an?\s+)?half[\s-](?:an\s+)?hour\b`)
	reQuart    = re(`(?:\bfor\s+)?\b(?:a\s+)?(three\s+)?quarters?\s+of\s+an\s+hour\b`)
	reAndHalf  = re(`(?:\b(?:for|lasting)\s+)?\b(?:(an)\s+hour\s+and\s+a\s+half|NUM\s+and\s+a\s+half\s+hours?)\b`)
	reHM       = re(`(?:\bfor\s+)?\b(\d{1,2})\s*h\s*(\d{2})(?:\s*m(?:in)?)?\b`)
	reHours    = re(`(?:\b(?:for|lasting|takes?)\s+)?\bNUM[\s-]*(?:hours?|hrs?|h)\b(?:\s*(?:and\s+)?(\d{1,2})\s*(?:minutes?|mins?|m)\b)?`)
	reMins     = re(`(?:\b(?:for|lasting|takes?)\s+)?\bNUM[\s-]*(?:minutes?|mins?)\b`)
	reDays     = re(`\b(?:for|lasting)\s+NUM\s+(days?|weeks?|nights?)\b`)
	reWholeDay = re(`\b(?:all[\s-]day|whole\s+day|the\s+entire\s+day|all\s+of\s+the\s+day)(?:\s+long)?\b`)
)

// length takes a duration in minutes.
func (l *line) length() (int, bool) {
	if m := l.take(reAndHalf); m != nil {
		if m[1] != "" {
			return 90, true
		}
		return int(number(m[2])*60) + 30, true
	}
	if m := l.take(reQuart); m != nil {
		if m[1] != "" {
			return 45, true
		}
		return 15, true
	}
	if l.take(reHalf) != nil {
		return 30, true
	}
	if m := l.take(reHM); m != nil {
		return int(number(m[1])*60 + number(m[2])), true
	}
	if m := l.take(reHours); m != nil {
		return int(number(m[1])*60 + number(m[2])), true
	}
	if m := l.take(reMins); m != nil {
		return int(number(m[1])), true
	}
	return 0, false
}

// clock times

var (
	reNoon      = re(`(?:\b(?:at|from)\s+)?\b(noon|midday|midnight)\b`)
	reHalfPast  = re(`(?:\b(?:at|from)\s+)?\b(half|a\s+quarter|quarter|ten|twenty|five)\s+(past|to|after)\s+(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)\b(?:\s*(am|pm)\b)?`)
	reRange     = re(`(\b(?:from|between|at)\s+)?\bCLK\s*(-|–|—|\bto\b|\buntil\b|\btill\b|\band\b)\s*(?:CLK|(noon|midday|midnight)\b)`)
	reAt        = re(`(?:\b(?:at|from|around)|@)\s*CLK`)
	reClock     = re(`\b(\d{1,2})(?:[:.](\d{2})|h(\d{2})\b|\s*(am|pm|a\.m\.|p\.m\.|o'clock)|h\b)\s*(am|pm|a\.m\.|p\.m\.)?`)
	reAtWord    = re(`\bat\s+(one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)\b(?:\s+o'clock)?(?:\s*(am|pm)\b)?`)
	rePart      = re(`\b(?:in\s+the\s+|this\s+)?(morning|afternoon|evening)s?\b`)
	reOther     = re(`\d:\d|\d\s*[ap]m\b`)
	reUntilTime = re(`\b(?:until|till)\s+CLK`)
)

func evening(title string) bool {
	return regexp.MustCompile(`(?i)\b(dinner|supper|drinks|party|cinema|movie|concert|theat(?:er|re)|pub|bar)\b`).MatchString(title)
}

func ampm(s string) string {
	s = strings.ReplaceAll(s, ".", "")
	if s == "am" || s == "pm" {
		return s
	}
	return ""
}

// read turns an hour as people write it into its possible times.
func (w *When) read(h, m int, raw, half, all string) []Clock {
	switch {
	case m > 59 || h > 24 || h == 24 && m > 0:
		w.Problem = fmt.Sprintf("%s is not a time.", raw)
		return nil
	case half != "":
		if h < 1 || h > 12 {
			w.Problem = fmt.Sprintf("%s %s is not a time.", raw, half)
			return nil
		}
		h %= 12
		if half == "pm" {
			h += 12
		}
		return []Clock{{Min: h*60 + m}}
	case h >= 13 || h == 0 || strings.HasPrefix(raw, "0"):
		return []Clock{{Min: h*60 + m}}
	case h == 12:
		return []Clock{{Min: h*60 + m}}
	}
	early, late := Clock{Min: h*60 + m}, Clock{Min: h*60 + m + 720}
	switch {
	case w.Part == "morning" || regexp.MustCompile(`(?i)\bbreakfast\b`).MatchString(all):
		return []Clock{early}
	case w.Part != "" || evening(all) && h >= 5:
		return []Clock{late}
	case h <= 6:
		late.Note = fmt.Sprintf("%s is read as %s in the afternoon. Say %d am for the night.", raw, Hm(late.Min), h)
		return []Clock{late}
	case h <= 9 && !strings.ContainsAny(raw, ":."):
		return []Clock{early, late}
	}
	return []Clock{early}
}

func raw(h, m string) string {
	if m != "" {
		return h + ":" + m
	}
	return h
}

func (w *When) times(l *line) {
	all := l.s
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	if m := l.take(rePart); m != nil {
		w.Part = m[1]
	}
	// a range such as 9:00-10:30 or from 3 to 5
	src := l.s
	for _, i := range reRange.FindAllStringSubmatchIndex(src, -1) {
		g := func(n int) string {
			if i[2*n] < 0 {
				return ""
			}
			return strings.ToLower(src[i[2*n]:i[2*n+1]])
		}
		// two bare numbers are a range of times only after a word that says so
		lead := strings.TrimSpace(src[:i[0]])
		bare := g(5) != "and" && (g(5) != "to" || lead == "" || strings.HasSuffix(lead, "¦")) && (w.HasDate() || w.Rule != nil) && !reOther.MatchString(l.s)
		if !bare && g(1) == "" && g(3) == "" && g(4) == "" && g(7) == "" && g(8) == "" && g(9) == "" || g(5) == "and" && !strings.HasPrefix(g(1), "between") {
			continue
		}
		a, b := ampm(g(4)), ampm(g(8))
		from := w.read(atoi(g(2)), atoi(g(3)), raw(g(2), g(3)), a, all)
		var to []Clock
		switch {
		case g(9) == "midnight":
			to = []Clock{{Min: 1440}}
		case g(9) != "":
			to = []Clock{{Min: 720}}
		case b != "" || atoi(g(6)) > 12 || strings.HasPrefix(g(6), "0"):
			to = (&When{}).read(atoi(g(6)), atoi(g(7)), raw(g(6), g(7)), b, "")
		default:
			if h := atoi(g(6))*60 + atoi(g(7)); atoi(g(7)) < 60 {
				to = []Clock{{Min: h}, {Min: h + 720}}
			}
		}
		if w.Problem != "" || len(from) == 0 || len(to) == 0 {
			if w.Problem == "" {
				w.Problem = fmt.Sprintf("%s is not a time.", raw(g(6), g(7)))
			}
			return
		}
		l.s = l.s[:i[0]] + gone + l.s[i[1]:]
		if a == "" && b != "" && atoi(g(2)) <= 12 && !strings.HasPrefix(g(2), "0") {
			// 3-5pm and 10-2pm: the start that is closest before the end
			h := atoi(g(2))%12*60 + atoi(g(3))
			if h+720 < to[0].Min || to[0].Min < 720 && h > to[0].Min {
				h += 720
			}
			from = []Clock{{Min: h}}
		}
		if len(to) == 2 && len(from) == 2 && w.Part == "" {
			from = from[:1] // 9 to 11 is a morning
		}
		best := 0
		for _, t := range to {
			d := t.Min - from[0].Min
			if len(to) == 1 && d <= 0 {
				d += 1440
			}
			if d > 0 && (best == 0 || d < best) {
				best = d
			}
		}
		if best == 0 {
			best = to[0].Min + 1440 - from[0].Min
		}
		if from[0].Min == best+from[0].Min || best > 1440 {
			w.Problem = "The start and the end are the same."
			return
		}
		from[0].Note = ""
		w.Times, w.Minutes = from[:1], best
		return
	}
	if m := l.take(reHalfPast); m != nil {
		h := int(number(m[3]))
		d := map[string]int{"half": 30, "a quarter": 15, "quarter": 15, "ten": 10, "twenty": 20, "five": 5}[strings.Join(strings.Fields(m[1]), " ")]
		if h < 1 || h > 12 {
			w.Problem = "That is not a time."
			return
		}
		if m[2] == "to" {
			h, d = h-1, 60-d
			if h == 0 {
				h = 12
			}
		}
		w.Times = w.read(h, d, fmt.Sprintf("%d:%02d", h, d), m[4], all)
		return
	}
	if m := l.take(reNoon); m != nil {
		if m[1] == "midnight" {
			w.Times = []Clock{{Min: 1440}, {Min: 0}}
		} else {
			w.Times = []Clock{{Min: 720}}
		}
		return
	}
	if m := l.take(reAtWord); m != nil {
		h := int(number(m[1]))
		w.Times = w.read(h, 0, strconv.Itoa(h), m[2], all)
	} else if m := l.take(reClock); m != nil {
		h := m[4] + m[5]
		w.Times = w.read(atoi(m[1]), atoi(m[2]+m[3]), raw(m[1], m[2]+m[3]), ampm(h), all)
	} else if m := l.take(reAt); m != nil {
		w.Times = w.read(atoi(m[1]), atoi(m[2]), raw(m[1], m[2]), ampm(m[3]), all)
	}
	if len(w.Times) == 1 {
		if m := l.take(reUntilTime); m != nil {
			to := w.read(atoi(m[1]), atoi(m[2]), raw(m[1], m[2]), ampm(m[3]), all)
			for _, t := range to {
				if d := t.Min - w.Times[0].Min; d > 0 {
					w.Minutes = d
					break
				}
			}
		}
	}
}

// Hm writes minutes of a day as 09:30.
func Hm(m int) string { return fmt.Sprintf("%02d:%02d", m/60%24, m%60) }

// dates

var (
	reISO       = re(`(?:\bon\s+)?\b(\d{4})-(\d{2})-(\d{2})\b`)
	reDayMonth  = re(`(?:\b(?:on|the|starting|from|beginning)\s+)*\b(\d{1,2})(?:st|nd|rd|th)?\.?\s+(?:of\s+)?MONTH\b\.?(?:,?\s+(20\d\d|19\d\d|21\d\d)\b)?`)
	reMonthDay  = re(`(?:\b(?:on|starting|from|beginning)\s+)*\bMONTH\.?\s+(?:the\s+)?(\d{1,2})(st|nd|rd|th)?\b(?:,?\s+(20\d\d|19\d\d|21\d\d)\b)?`)
	reSlash     = re(`(?:\bon\s+)?\b(\d{1,2})/(\d{1,2})(?:/(\d{4}|\d{2}))?\b`)
	reDots      = re(`(?:\bon\s+)?(?:\bthe\s+)?\b(\d{1,2})\.(\d{1,2})\.(\d{4}|\d{2}\b)?`)
	reTheNth    = re(`(?:\bon\s+)?(?:\bthe\s+)?\b(\d{1,2})(?:st|nd|rd|th)\b`)
	reNear      = re(`(?:\bon\s+)?\b(the\s+day\s+after\s+tomorrow|day\s+after\s+tomorrow|tomorrow|today|tonight|yesterday|tmrw|tmr)\b`)
	reInDays    = re(`\b(?:in\s+NUM\s+(days?|weeks?|months?|years?)(?:'\s*time)?|NUM\s+(days?|weeks?|months?)\s+from\s+(?:now|today))\b`)
	reInTime    = re(`\bin\s+(?:(half\s+an\s+hour)|(an\s+hour\s+and\s+a\s+half)|NUM\s+(hours?|minutes?|mins?|hrs?|h))\b`)
	reDayWeek   = re(`(?:\bon\s+)?\bDAY\s+(next|this)\s+week\b`)
	reWeekDay   = re(`\b(next|this)\s+week\s+(?:on\s+)?DAY\b`)
	reLongDay   = re(`\b(?:(on|next|this|last|coming|the)\s+)?(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	reShortDay  = re(`\b(?:(on|next|this|last|coming)\s+)?(mon|tues|tue|wed|thurs|thur|thu|fri|sat|sun)\b\.?`)
	reNextShift = re(`\b(?:in\s+|to\s+|until\s+)?(next|the\s+following)\s+(week|month|year)\b`)
	reYearOf    = re(`\b(?:in|of)?\s*(20\d\d)\b`)
)

func valid(y int, m time.Month, d int) (time.Time, bool) {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return t, t.Day() == d && t.Month() == m && d > 0
}

// dated finds the next year in which a day and month exist and are not over.
func (w *When) dated(l *line, d int, m time.Month, year string) (time.Time, bool) {
	if d < 1 || d > 31 || m < 1 || m > 12 {
		w.Problem = "That date does not exist."
		return time.Time{}, false
	}
	if year != "" {
		y, _ := strconv.Atoi(year)
		if len(year) == 2 {
			y += 2000
		}
		t, ok := valid(y, m, d)
		if !ok {
			w.Problem = fmt.Sprintf("%d %s %d does not exist.", d, m, y)
		}
		return t, ok
	}
	today := midnight(l.now)
	for y := l.now.Year(); y < l.now.Year()+9; y++ {
		if t, ok := valid(y, m, d); ok && !t.Before(today) {
			if y > l.now.Year() {
				w.Notes = append(w.Notes, "This is in "+strconv.Itoa(y)+".")
			}
			return t, true
		}
	}
	w.Problem = fmt.Sprintf("%d %s does not exist.", d, m)
	return time.Time{}, false
}

// upcoming returns the readings of a weekday.
func upcoming(now time.Time, d time.Weekday, word string) []time.Time {
	t := midnight(now)
	n := (int(d) - int(t.Weekday()) + 7) % 7
	switch word {
	case "last":
		return []time.Time{t.AddDate(0, 0, n-7)}
	case "next":
		if n == 0 {
			return []time.Time{t.AddDate(0, 0, 7)}
		}
		near := t.AddDate(0, 0, n)
		if monday(near).Equal(monday(t)) {
			return []time.Time{near.AddDate(0, 0, 7), near}
		}
		return []time.Time{near}
	case "this":
		return []time.Time{t.AddDate(0, 0, n)}
	}
	if n == 0 {
		return []time.Time{t, t.AddDate(0, 0, 7)}
	}
	return []time.Time{t.AddDate(0, 0, n)}
}

// date takes one date.
func (w *When) date(l *line) bool {
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	set := func(ts ...time.Time) bool { w.Dates = ts; return true }
	if m := l.take(reISO); m != nil {
		t, ok := valid(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]))
		if !ok {
			w.Problem = "That date does not exist."
			return false
		}
		return set(t)
	}
	if m := l.take(reDayMonth); m != nil {
		t, ok := w.dated(l, atoi(m[1]), month(m[2]), m[3])
		return ok && set(t)
	}
	// May 3, but not “March 3pm”
	if i := reMonthDay.FindStringSubmatchIndex(l.s); i != nil {
		if rest := strings.TrimSpace(strings.ToLower(l.s[i[1]:])); !strings.HasPrefix(rest, ":") && !strings.HasPrefix(rest, "am") && !strings.HasPrefix(rest, "pm") {
			m := l.take(reMonthDay)
			t, ok := w.dated(l, atoi(m[2]), month(m[1]), m[4])
			return ok && set(t)
		}
	}
	if m := l.take(reSlash); m != nil {
		a, b := atoi(m[1]), atoi(m[2])
		if a > 12 || a == b {
			t, ok := w.dated(l, a, time.Month(b), m[3])
			return ok && set(t)
		}
		if b > 12 {
			t, ok := w.dated(l, b, time.Month(a), m[3])
			return ok && set(t)
		}
		n := len(w.Notes)
		x, ok1 := w.dated(l, a, time.Month(b), m[3])
		y, ok2 := w.dated(l, b, time.Month(a), m[3])
		w.Notes, w.Problem = w.Notes[:n], ""
		switch {
		case ok1 && ok2:
			return set(x, y)
		case ok1:
			return set(x)
		case ok2:
			return set(y)
		}
		w.Problem = "That date does not exist."
		return false
	}
	if m := l.take(reDots); m != nil {
		t, ok := w.dated(l, atoi(m[1]), time.Month(atoi(m[2])), m[3])
		return ok && set(t)
	}
	if m := l.take(reNear); m != nil {
		t := midnight(l.now)
		switch strings.Join(strings.Fields(m[1]), " ") {
		case "today":
			return set(t)
		case "tonight":
			w.Part = "evening"
			w.Said = "tonight"
			return set(t)
		case "yesterday":
			return set(t.AddDate(0, 0, -1))
		case "tomorrow", "tmrw", "tmr":
			if l.now.Hour() < 4 {
				return set(t.AddDate(0, 0, 1), t) // before sleep, tomorrow often means the day that has just begun
			}
			return set(t.AddDate(0, 0, 1))
		}
		return set(t.AddDate(0, 0, 2))
	}
	if m := l.take(reInDays); m != nil {
		n, u := int(number(m[1])), m[2]
		if u == "" {
			n, u = int(number(m[3])), m[4]
		}
		t := midnight(l.now)
		switch u[0] {
		case 'd':
			t = t.AddDate(0, 0, n)
		case 'w':
			t = t.AddDate(0, 0, 7*n)
		case 'm':
			t = addMonths(t, n)
		default:
			t = addMonths(t, 12*n)
		}
		return set(t)
	}
	if m := l.take(reDayWeek); m != nil {
		n := 0
		if m[2] == "next" {
			n = 7
		}
		return set(monday(l.now).AddDate(0, 0, n+(int(weekday(m[1]))+6)%7))
	}
	if m := l.take(reWeekDay); m != nil {
		n := 0
		if m[1] == "next" {
			n = 7
		}
		return set(monday(l.now).AddDate(0, 0, n+(int(weekday(m[2]))+6)%7))
	}
	if m := l.take(reLongDay); m != nil {
		return set(upcoming(l.now, weekday(m[2]), m[1])...)
	}
	for _, i := range reShortDay.FindAllStringSubmatchIndex(l.s, -1) {
		rest := strings.ToLower(strings.TrimSpace(l.s[i[1]:]))
		word := ""
		if i[2] >= 0 {
			word = strings.ToLower(l.s[i[2]:i[3]])
		}
		// “sat” and “sun” are also ordinary words
		if word != "" || rest == "" || strings.HasPrefix(rest, "¦") || strings.HasPrefix(rest, "at ") || strings.HasPrefix(rest, "from ") || strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, "for ") || rest[0] >= '0' && rest[0] <= '9' {
			d := weekday(l.s[i[4]:i[5]])
			l.s = l.s[:i[0]] + gone + l.s[i[1]:]
			return set(upcoming(l.now, d, word)...)
		}
	}
	if m := l.take(reTheNth); m != nil {
		d := atoi(m[1])
		if d < 1 || d > 31 {
			w.Problem = "That date does not exist."
			return false
		}
		t := time.Date(l.now.Year(), l.now.Month(), 1, 0, 0, 0, 0, time.UTC)
		for range 12 {
			if x, ok := valid(t.Year(), t.Month(), d); ok && !x.Before(midnight(l.now)) {
				return set(x)
			}
			t = t.AddDate(0, 1, 0)
		}
	}
	return false
}

// addMonths keeps the day, or takes the last day of a shorter month.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

// periods

var (
	reThis       = re(`(?:\b(?:in|during|for|within)\s+)?\b(?:the\s+)?(rest\s+of\s+the\s+week|this\s+week|next\s+week|this\s+weekend|next\s+weekend|the\s+weekend|weekend|this\s+month|next\s+month|week|month)\b`)
	reNextDays   = re(`\b(?:in|within|over|for)?\s*(?:the\s+)?(?:next|coming)\s+NUM\s+(days?|weeks?)\b`)
	reInMonth    = re(`\bin\s+MONTH\b(?:\s+(20\d\d))?`)
	reEdge       = re(`\b(before|by|until|till|after|from|since|starting)\s+(.+)$`)
	reSpanDays   = re(`(?:\b(?:from|between)\s+)?(?:the\s+)?\b(\d{1,2})(?:st|nd|rd|th)?\s*(?:-|–|to|until|till|and)\s*(?:the\s+)?(\d{1,2})(?:st|nd|rd|th)?\s+(?:of\s+)?MONTH\b(?:\s+(20\d\d))?`)
	reSpanMonths = re(`(?:\b(?:from|between)\s+)?\bMONTH\s+(\d{1,2})(?:st|nd|rd|th)?\s*(?:-|–|to|until|till|and)\s*(\d{1,2})(?:st|nd|rd|th)?\b(?:,?\s+(20\d\d))?`)
	reSpanTwo    = re(`\b(from|between)\s+(.+?)\s+(?:to|until|till|and)\s+(.+)$`)
)

// span takes a period of days, such as “this week” or “from 3 to 8 March”.
func (w *When) span(l *line) bool {
	today := midnight(l.now)
	put := func(a, b time.Time, words string) bool { w.Span = &Range{a, b, words}; return true }
	two := func(d1, d2, mon, year string) bool {
		n := len(w.Notes)
		b, ok := w.dated(l, int(number(d2)), month(mon), year)
		if !ok {
			return false
		}
		a, ok := valid(b.Year(), b.Month(), int(number(d1)))
		if !ok || a.After(b) {
			w.Problem, w.Notes = "Those dates do not fit together.", w.Notes[:n]
			return false
		}
		return put(a, b, "")
	}
	if m := l.take(reSpanDays); m != nil {
		return two(m[1], m[2], m[3], m[4])
	}
	if m := l.take(reSpanMonths); m != nil {
		return two(m[2], m[3], m[1], m[4])
	}
	if m := reSpanTwo.FindStringSubmatchIndex(l.s); m != nil {
		a, b := &line{l.s[m[4]:m[5]], l.now}, &line{l.s[m[6]:m[7]], l.now}
		x, y := &When{}, &When{}
		if x.date(a) && y.date(b) && blank(a.s) {
			from, to := x.Dates[0], y.Dates[0]
			if to.Before(from) && len(y.Notes) == 0 {
				to = to.AddDate(0, 0, 7)
			}
			if to.Before(from) {
				w.Problem = "Those dates do not fit together."
				return false
			}
			l.s = l.s[:m[0]] + gone + b.s
			return put(from, to, "")
		}
	}
	if m := l.take(reNextDays); m != nil {
		n := int(number(m[1]))
		if m[2][0] == 'w' {
			n *= 7
		}
		return put(today, today.AddDate(0, 0, max(1, min(n, 366))-1), "in the next "+m[1]+" "+m[2])
	}
	if m := l.take(reThis); m != nil {
		mo := monday(l.now)
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		switch s := strings.Join(strings.Fields(m[1]), " "); s {
		case "this week", "week", "rest of the week":
			return put(today, mo.AddDate(0, 0, 6), "this week")
		case "next week":
			return put(mo.AddDate(0, 0, 7), mo.AddDate(0, 0, 13), s)
		case "next weekend":
			return put(mo.AddDate(0, 0, 12), mo.AddDate(0, 0, 13), s)
		case "this month", "month":
			return put(today, first.AddDate(0, 1, -1), "this month")
		case "next month":
			return put(first.AddDate(0, 1, 0), first.AddDate(0, 2, -1), s)
		}
		sat := mo.AddDate(0, 0, 5)
		if today.After(sat) {
			sat = today
		}
		return put(sat, mo.AddDate(0, 0, 6), "this weekend")
	}
	if m := l.take(reInMonth); m != nil {
		mon := month(m[1])
		y := l.now.Year()
		if m[2] != "" {
			y = int(number(m[2]))
		} else if mon < l.now.Month() {
			y++
		}
		a := time.Date(y, mon, 1, 0, 0, 0, 0, time.UTC)
		b := a.AddDate(0, 1, -1)
		if a.Before(today) && !b.Before(today) {
			a = today
		}
		return put(a, b, "in "+mon.String())
	}
	if m := reEdge.FindStringSubmatchIndex(l.s); m != nil {
		word := strings.ToLower(l.s[m[2]:m[3]])
		x := &line{l.s[m[4]:m[5]], l.now}
		y := &When{}
		if y.date(x) {
			d := y.Dates[0]
			w.Notes = append(w.Notes, y.Notes...)
			l.s = l.s[:m[0]] + gone + x.s
			switch word {
			case "before":
				if d.After(today) {
					d = d.AddDate(0, 0, -1)
				}
				return put(today, d, "before "+dayName(d.AddDate(0, 0, 1), l.now))
			case "by", "until", "till":
				return put(today, d, "until "+dayName(d, l.now))
			case "after":
				return put(d.AddDate(0, 0, 1), d.AddDate(0, 0, 14), "after "+dayName(d, l.now))
			}
			return put(d, d.AddDate(0, 0, 13), "from "+dayName(d, l.now))
		}
	}
	return false
}

func dayName(t, now time.Time) string {
	if t.Year() != now.Year() {
		return t.Format("Monday 2 January 2006")
	}
	return t.Format("Monday 2 January")
}

// repeating

var (
	reEveryNth  = re(`\b(?:on\s+)?(?:every|each|the)\s+(first|second|third|fourth|last|1st|2nd|3rd|4th)\s+DAY\s+(?:of\s+(?:the|every|each)\s+month|every\s+month|monthly)\b`)
	reEveryNth2 = re(`\b(?:every|each)\s+(first|third|fourth|last|1st|3rd|4th)\s+DAY\b`)
	reEveryDays = re(`\b(?:every|each)\s+(?:(other|second|2nd)\s+)?((?:DAY)(?:(?:\s*,\s*|\s+and\s+|\s*,\s*and\s+)(?:DAY))*)\b`)
	reEvery     = re(`\b(?:every|each)\s+(?:(other|second|\d{1,2}|two|three|four|six)\s+)?(day|weekday|working\s+day|week|month|year|weekend)s?\b(?:\s+on\s+((?:DAY)(?:(?:\s*,\s*|\s+and\s+)(?:DAY))*|the\s+(\d{1,2})(?:st|nd|rd|th)|the\s+last\s+day))?`)
	reAdverb    = re(`\b(daily|weekly|monthly|yearly|annually|biweekly|fortnightly)\b`)
	reWeekdays  = re(`\bon\s+(weekdays|weekends|((?:mondays|tuesdays|wednesdays|thursdays|fridays|saturdays|sundays)(?:(?:\s*,\s*|\s+and\s+)(?:mondays|tuesdays|wednesdays|thursdays|fridays|saturdays|sundays))*))\b`)
	reTimes     = re(`(?:,\s*)?\b(\d{1,3}|two|three|four|five|six|seven|eight|nine|ten|twelve)\s+times\b`)
	reUntilDate = re(`(?:,\s*)?\b(?:until|till|through)\s+(.+)$`)
	reDayWord   = regexp.MustCompile(`(?i)` + days)
	reForLong   = re(`\bfor\s+NUM\s+(weeks?|months?|days?|years?)\b`)
)

func dayList(s string, n int) []cal.Nth {
	out := []cal.Nth{}
	for _, m := range reDayWord.FindAllString(s, -1) {
		if d := (cal.Nth{N: n, Day: weekday(m)}); !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b cal.Nth) int { return (int(a.Day)+6)%7 - (int(b.Day)+6)%7 })
	return out
}

func (w *When) repeat(l *line) {
	five := []cal.Nth{{Day: 1}, {Day: 2}, {Day: 3}, {Day: 4}, {Day: 5}}
	two := []cal.Nth{{Day: 6}, {Day: 0}}
	r := cal.Rule{Interval: 1}
	pos := map[string]int{"first": 1, "1st": 1, "second": 2, "2nd": 2, "third": 3, "3rd": 3, "fourth": 4, "4th": 4, "last": -1}
	if m := l.take(reEveryNth); m != nil {
		r.Freq, r.Days = "MONTHLY", dayList(m[2], pos[m[1]])
	} else if m := l.take(reEveryNth2); m != nil {
		r.Freq, r.Days = "MONTHLY", dayList(m[2], pos[m[1]])
	} else if m := l.take(reEveryDays); m != nil {
		r.Freq, r.Days = "WEEKLY", dayList(m[2], 0)
		if m[1] != "" {
			r.Interval = 2
		}
	} else if m := l.take(reEvery); m != nil {
		switch {
		case m[1] == "other" || m[1] == "second":
			r.Interval = 2
		case m[1] != "":
			r.Interval = max(1, int(number(m[1])))
		}
		switch u := strings.Join(strings.Fields(m[2]), " "); u {
		case "day":
			r.Freq = "DAILY"
		case "weekday", "working day":
			r.Freq, r.Days = "WEEKLY", five
		case "weekend":
			r.Freq, r.Days = "WEEKLY", two
		case "week":
			r.Freq = "WEEKLY"
			r.Days = dayList(m[3], 0)
		case "month":
			r.Freq = "MONTHLY"
			if strings.Contains(m[3], "last day") {
				r.Dates = []int{-1}
			} else if m[6] != "" {
				r.Dates = []int{int(number(m[6]))}
			}
			if len(r.Dates) > 0 && r.Dates[0] > 31 {
				w.Problem = "No month has that day."
				return
			}
		case "year":
			r.Freq = "YEARLY"
		}
	} else if m := l.take(reWeekdays); m != nil {
		r.Freq = "WEEKLY"
		switch m[1] {
		case "weekdays":
			r.Days = five
		case "weekends":
			r.Days = two
		default:
			r.Days = dayList(m[1], 0)
		}
	} else if m := l.take(reAdverb); m != nil {
		r.Freq = map[string]string{"daily": "DAILY", "weekly": "WEEKLY", "monthly": "MONTHLY", "yearly": "YEARLY", "annually": "YEARLY", "biweekly": "WEEKLY", "fortnightly": "WEEKLY"}[m[1]]
		if m[1] == "biweekly" || m[1] == "fortnightly" {
			r.Interval = 2
		}
	} else {
		return
	}
	if m := l.take(reTimes); m != nil {
		r.Count = max(1, int(number(m[1])))
	} else if m := l.take(reForLong); m != nil {
		w.RuleLen = int(number(m[1])) * map[byte]int{'d': 1, 'w': 7, 'm': 30, 'y': 365}[m[2][0]]
	} else if m := reUntilDate.FindStringSubmatchIndex(l.s); m != nil {
		x, y := &line{l.s[m[2]:m[3]], l.now}, &When{}
		if y.date(x) {
			r.Until = y.Dates[0].Format("2006-01-02") + "T23:59"
			l.s = l.s[:m[0]] + gone + x.s
		} else if y.Problem != "" {
			w.Problem = y.Problem
		}
	}
	w.Rule = &r
}

var (
	reZone    = re(`\b([a-z][a-z.' -]*?)\s+time\b`)
	reUTC     = re(`\b(utc|gmt)\b`)
	reRemind  = re(`(?:,\s*|\band\s+|\bwith\s+)?\b(?:a\s+)?remind(?:er)?(?:\s+me)?\s+(.+?)\s+(?:before(?:hand)?|earlier|in\s+advance)\b`)
	reNoAlarm = re(`\b(?:without|no)\s+(?:a\s+)?reminder\b`)
)

var reAbbr = regexp.MustCompile(`(\d|[ap]m|[AP]M)\s*\(?\b(EST|EDT|ET|CST|CDT|CT|MST|MDT|PST|PDT|PT|CET|CEST|BST|EET|EEST|IST|JST|KST|SGT|HKT|AEST|AEDT|NZST|NZDT)\b`)

var abbr = map[string]string{"EST": "America/New_York", "EDT": "America/New_York", "ET": "America/New_York", "CST": "America/Chicago", "CDT": "America/Chicago", "CT": "America/Chicago", "MST": "America/Denver", "MDT": "America/Denver", "PST": "America/Los_Angeles", "PDT": "America/Los_Angeles", "PT": "America/Los_Angeles", "CET": "Europe/Berlin", "CEST": "Europe/Berlin", "BST": "Europe/London", "EET": "Europe/Helsinki", "EEST": "Europe/Helsinki", "IST": "Asia/Kolkata", "JST": "Asia/Tokyo", "KST": "Asia/Seoul", "SGT": "Asia/Singapore", "HKT": "Asia/Hong_Kong", "AEST": "Australia/Sydney", "AEDT": "Australia/Sydney", "NZST": "Pacific/Auckland", "NZDT": "Pacific/Auckland"}

func (w *When) zone(l *line) {
	if i := reZone.FindStringSubmatchIndex(l.s); i != nil {
		ws := strings.Fields(l.s[i[2]:i[3]])
		for n := min(4, len(ws)); n > 0; n-- {
			if z, ok := City(strings.Join(ws[len(ws)-n:], " ")); ok {
				w.Zone = z
				keep := ws[:len(ws)-n]
				if k := len(keep); k > 0 && strings.EqualFold(keep[k-1], "in") {
					keep = keep[:k-1]
				}
				l.s = l.s[:i[2]] + strings.Join(keep, " ") + gone + l.s[i[1]:]
				return
			}
		}
	}
	if l.take(reUTC) != nil {
		w.Zone = "UTC"
	} else if i := reAbbr.FindStringSubmatchIndex(l.s); i != nil {
		w.Zone = abbr[l.s[i[4]:i[5]]]
		l.s = l.s[:i[4]] + gone + l.s[i[5]:]
	}
}

// parse understands everything about time in a line and leaves the rest.
func (l *line) parse(periods bool) When {
	w := When{Remind: -1}
	w.zone(l)
	if m := reRemind.FindStringSubmatchIndex(l.s); m != nil {
		x := &line{l.s[m[2]:m[3]], l.now}
		if n, ok := x.length(); ok && blank(x.s) {
			w.Remind = n
			l.s = l.s[:m[0]] + gone + l.s[m[1]:]
		}
	} else if l.take(reNoAlarm) != nil {
		w.Remind = -2
	}
	w.repeat(l)
	if m := l.take(reInTime); m != nil {
		d := 30
		switch {
		case m[2] != "":
			d = 90
		case m[3] != "":
			d = int(number(m[3]))
			if m[4][0] == 'h' {
				d = int(number(m[3]) * 60)
			}
		}
		t := l.now.Add(time.Duration(d) * time.Minute)
		w.Moment = &t
	}
	if l.take(reWholeDay) != nil {
		w.Whole = true
	}
	if m := l.take(reDays); m != nil {
		w.Days = int(number(m[1]))
		if m[2][0] == 'w' {
			w.Days *= 7
		} else if m[2][0] == 'n' {
			w.Days++
		}
	}
	if w.Moment == nil && w.Problem == "" {
		// days and periods first: “from 3 to 8 March” is not a time
		x := *l
		if !periods || !w.span(l) {
			*l = x
			if w.Problem == "" && !w.date(l) && w.Problem == "" {
				if m := l.take(reNextShift); m != nil {
					w.Shift = m[2]
				}
			}
		}
	}
	if n, ok := l.length(); ok {
		w.Minutes = n
	}
	if w.Moment == nil && w.Problem == "" {
		n := w.Minutes
		w.times(l)
		if n > 0 {
			w.Minutes = n
		}
	}
	return w
}

var fill = map[string]bool{}

func init() {
	for _, w := range strings.Fields("on at in for from to the a an my and this by of me it please i calendar event then") {
		fill[w] = true
	}
}

// blank reports whether only small words are left.
func blank(s string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" ¦,.-–?!:;", r) }) {
		if !fill[w] {
			return false
		}
	}
	return true
}

// Start is one reading of when something starts.
type Start struct {
	Local   string
	Zone    string
	Minutes int
	Days    int
	Notes   []string
}

// Starts lists the readings of a When. usual is the length when none was said.
func (w When) Starts(now time.Time, zones cal.Zones, usual int, whole bool) []Start {
	loc := func(d time.Time) string {
		if w.Zone != "" {
			return w.Zone
		}
		return zones(d).String()
	}
	mins := w.Minutes
	if mins == 0 {
		mins = usual
	}
	if w.Moment != nil {
		t := now.Add(w.Moment.Sub(cal.Wall(now))).Add(150 * time.Second).Truncate(5 * time.Minute)
		z := zones(cal.Wall(t))
		return []Start{{cal.Wall(t.In(z)).Format(cal.Local), z.String(), mins, 0, w.Notes}}
	}
	today := midnight(cal.Wall(now))
	dates := w.Dates
	if w.Span != nil {
		n := int(w.Span.To.Sub(w.Span.From).Hours()/24) + 1
		return []Start{{w.Span.From.Format("2006-01-02") + "T00:00", loc(w.Span.From), 0, n, w.Notes}}
	}
	if w.Rule != nil {
		from := today
		if len(dates) > 0 {
			from = dates[0]
		}
		dates = nil
		for i := range 3000 {
			d := from.AddDate(0, 0, i)
			if !w.Rule.Fits(d, from) {
				continue
			}
			if len(w.Times) > 0 && d.Equal(today) {
				if t, _, _ := cal.At(d.Add(time.Duration(w.Times[0].Min)*time.Minute), cal.Zone(loc(d))); !t.After(now) && len(w.Dates) == 0 {
					continue
				}
			}
			dates = append(dates, d)
			break
		}
	}
	guessed := false
	if len(dates) == 0 {
		dates, guessed = []time.Time{today, today.AddDate(0, 0, 1)}, true
	}
	if whole || len(w.Times) == 0 {
		return []Start{{dates[0].Format("2006-01-02") + "T00:00", loc(dates[0]), 0, max(1, w.Days), w.Notes}}
	}
	out, past := []Start{}, []Start{}
	for _, d := range dates {
		for _, c := range w.Times {
			s := Start{Zone: loc(d), Minutes: mins, Notes: slices.Clone(w.Notes)}
			at := d.Add(time.Duration(c.Min) * time.Minute)
			if c.Note != "" {
				s.Notes = append(s.Notes, c.Note)
			}
			if w.Said == "tonight" && c.Min == 0 {
				continue
			}
			if w.Said == "tonight" && c.Min < 5*60 {
				at = at.AddDate(0, 0, 1)
			}
			t, missing, twice := cal.At(at, cal.Zone(s.Zone))
			if missing {
				s.Notes = append(s.Notes, fmt.Sprintf("%s does not exist on that day, because the clocks go forward. This uses %s.", at.Format("15:04"), t.Format("15:04")))
				at = cal.Wall(t)
			}
			if twice {
				s.Notes = append(s.Notes, at.Format("15:04")+" happens twice on that day, because the clocks go back. This uses the first one.")
			}
			s.Local = at.Format(cal.Local)
			if slices.ContainsFunc(out, func(x Start) bool { return x.Local == s.Local }) {
				continue
			}
			if !t.After(now) {
				past = append(past, s)
				continue
			}
			out = append(out, s)
			if guessed && len(w.Times) == 1 {
				return out
			}
		}
		if guessed && len(out) > 0 {
			return out
		}
	}
	if len(out) == 0 {
		for i := range past {
			past[i].Notes = append(past[i].Notes, "This is in the past.")
		}
		return past
	}
	return out
}
