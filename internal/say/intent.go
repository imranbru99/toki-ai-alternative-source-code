package say

import (
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
)

// Kinds of wishes.
const (
	Add     = "add"
	Move    = "move"    // to a new start
	Shift   = "shift"   // earlier or later by some minutes
	Length  = "length"  // a new length
	Rename  = "rename"  // a new title
	Place   = "place"   // a new place
	Cancel  = "cancel"  // remove
	Free    = "free"    // look for free time
	Show    = "show"    // list a period
	Find    = "find"    // when is something
	Trip    = "trip"    // time spent in another time zone
	Setting = "setting" // a preference
	Undo    = "undo"
	Yes     = "yes"
	No      = "no"
	Help    = "help"
	Unknown = "unknown"
)

// Intent is what a line asks for.
type Intent struct {
	Kind    string
	Title   string // of a new entry, or the new title
	Place   string
	Target  string // words that name an existing entry
	When    When   // when it is, or the period to look at
	To      When   // the new time
	Minutes int    // change in minutes, or a new length
	Longer  bool   // Minutes is added to the length
	Travel  int    // minutes of travel before and after
	Scope   string // this, following or all, when said
	Private bool
	City    string // zone of a trip
	CityWas string // the word that was used
	Pref    string // before, after, buffer, lunch, day
	Value   int
	Value2  int
	Days    []time.Weekday
	Why     string // what was not understood
}

var (
	reUndo    = regexp.MustCompile(`(?i)^(?:please\s+)?(?:undo|take\s+(?:that|it)\s+back|revert)(?:\s+(?:that|it|this|the\s+last\s+(?:change|one)|last\s+change))?[.!]?$`)
	reYes     = regexp.MustCompile(`(?i)^(?:yes|yep|yeah|ok|okay|sure|confirm|do\s+it|go\s+ahead|yes\s+please|sounds\s+good|save(?:\s+it)?)[.!]?$`)
	reNo      = regexp.MustCompile(`(?i)^(?:no|nope|never\s*mind|forget\s+it|don'?t|discard|no\s+thanks?|stop)[.!]?$`)
	reHelp    = regexp.MustCompile(`(?i)^(?:/?help|/start|what\s+can\s+(?:you|i)\s+(?:do|say)|how\s+does\s+this\s+work|hi|hello|hey)[.!?]*$`)
	rePolite  = regexp.MustCompile(`(?i)^(?:(?:please|hey|hi|ok|okay|so|and|also|then|could\s+you|can\s+you|would\s+you|i\s+want\s+to|i\s+need\s+to|i'd\s+like\s+to|let'?s)[,\s]+)+`)
	reThanks  = regexp.MustCompile(`(?i)[,\s]+(?:please|thanks|thank\s+you)[.!]*$`)
	reFreeQ   = regexp.MustCompile(`(?i)\b(?:when\s+(?:am\s+i|can\s+i|do\s+i\s+have|could\s+i|would\s+i)|find\s+(?:me\s+)?(?:an?\s+|some\s+)?(?:time|slot|gap|free|\d+|half|one|two|three|hour)|(?:am|are)\s+(?:i|we)\s+(?:free|available|busy)|free\s+(?:time|slots?|hours?)|open\s+slots?|i'?m\s+free|when\s+is\s+there\s+(?:time|room)|do\s+i\s+have\s+(?:any\s+|some\s+)?(?:time|room|free))\b`)
	reFreeOut = regexp.MustCompile(`(?i)\b(?:when|am|are|is|can|could|would|i|we|do|have|has|find|me|a|an|some|any|free|available|busy|time|slots?|gaps?|open|there|room|to|meet|for|of|my|please|get|fit|in|squeeze|book|schedule|hours?|be)\b|[?.!,]`)
	reShow    = regexp.MustCompile(`(?i)^(?:(?:show|list|tell|give)(?:\s+me)?\s+(?:what(?:'s|\s+is)\s+(?:on\s+)?)?(?:my\s+)?|what(?:'s|\s+is|\s+do\s+i\s+have|\s+does)?\s+(?:on\s+)?(?:my\s+)?|what\s+have\s+i\s+got\s+|do\s+i\s+have\s+(?:anything|something)\s*|how\s+does\s+(?:my\s+)?|anything\s+|agenda\s*|my\s+(?:agenda|day|week|schedule|calendar)\s*)`)
	reShowOut = regexp.MustCompile(`(?i)\b(?:agenda|schedule|calendar|plans?|planned|events?|appointments?|meetings?|look(?:s|ing)?(?:\s+like)?|happening|coming\s+up|going\s+on|on|for|do|i|have|got|my|the|is|day|up|next|like)\b|[?.!,]`)
	reFind    = regexp.MustCompile(`(?i)^(?:when(?:'s|\s+is|\s+are|\s+do\s+i\s+have)|what\s+time\s+is|where(?:'s|\s+is)|find)\s+(?:my\s+|the\s+)?(.+?)[?.!]*$`)
	reCancel  = regexp.MustCompile(`(?i)^(?:cancel|delete|remove|drop|scrap|skip|clear|call\s+off)\s+(.+)$`)
	reMove    = regexp.MustCompile(`(?i)^(?:move|reschedule|shift|push|bring|put|change|postpone|delay|switch|make)\s+(.+)$`)
	reBy      = regexp.MustCompile(`(?i)^(.*?)\s*\b(back|later|forward|earlier|up|out)?\s*\bby\s+(.+?)(?:\s+(later|earlier|forward|back))?$`)
	reLater   = regexp.MustCompile(`(?i)^(.*?)\s+((?:half\s+an|an?|\d+)\s*-?\s*(?:hours?|minutes?|mins?|days?|weeks?|h))\s+(later|earlier)$`)
	reExtend  = regexp.MustCompile(`(?i)^(extend|lengthen|shorten|cut)\s+(.+?)\s+(by|to)\s+(.+)$`)
	reLong    = regexp.MustCompile(`(?i)^(?:make|change|set)\s+(.+?)\s+(?:last\s+|take\s+|to\s+)?(\S.*?)(?:\s+long)?$`)
	reRename  = regexp.MustCompile(`(?i)^(?:rename|call|retitle)\s+(.+?)\s+(?:to|as|into)\s+(.+)$`)
	rePlaceIs = regexp.MustCompile(`(?i)^(?:set|change)\s+(?:the\s+)?(?:place|location|room)\s+(?:of|for)\s+(.+?)\s+to\s+(.+)$`)
	reTrip    = regexp.MustCompile(`(?i)^(?:i\s+am|i'?m|i\s+will\s+be|i'll\s+be|we\s+are|travel(?:l?ing)?|flying|trip)\s+(?:(?:travel(?:l?ing)|flying|going)\s+)?(?:in|to)\s+(.+)$`)
	reAdd     = regexp.MustCompile(`(?i)^(?:add|create|schedule|book|plan|set\s+up|put\s+in|new\s+(?:event|entry|appointment|meeting)|enter|i\s+have|i've\s+got|there\s+is|there's|remind\s+me\s+(?:to|of|about))\s+(?:an?\s+(?:new\s+)?(?:event|entry|appointment)\s*(?::|called|named|for)\s*|an?\s+|the\s+|my\s+)?`)
	reTravel  = regexp.MustCompile(`(?i)(?:,?\s*(?:and|with|plus)\s+)?\b(.{1,30}?)\s*(?:of\s+)?(?:travel(?:ling)?(?:\s+time)?|drive|commute|on\s+the\s+road)(?:\s+(?:each\s+way|before\s+and\s+after|there\s+and\s+back|both\s+ways|there))?\b`)
	reAtPlace = regexp.MustCompile(`(?i)(?:^|\s)(?:at|in)\s+((?:the\s+|room\s+)?[\p{L}\d'&.][\p{L}\d'’&. -]*?)\s*(¦|,|$)`)
	reMark    = regexp.MustCompile(`@\s*([^¦,]+)`)
	rePrivate = regexp.MustCompile(`(?i)(?:^|[\s,(]+)(?:private|privately|confidential)\b\)?`)
	reScope   = regexp.MustCompile(`(?i)(?:^(all\s+of|all\s+the|all|every|each)\b|\b(the\s+whole\s+series(?:\s+of)?|the\s+series|whole\s+series)\b|\b(this\s+and\s+(?:all\s+)?(?:the\s+)?(?:following|later|future)|from\s+then\s+on|from\s+now\s+on|and\s+(?:all\s+)?(?:following|later|future)(?:\s+ones?)?)\b|\b(only\s+this(?:\s+(?:one|time))?|just\s+this(?:\s+(?:one|time))?|this\s+(?:one|time)\s+only|only\s+once|just\s+once)\b)`)
	reHour    = regexp.MustCompile(`^\d{1,2}[\s¦]*$`)
	reIt      = regexp.MustCompile(`(?i)^(?:it|this|that)\s+(?:should\s+(?:start|be)|starts|must\s+be|is)\s+(.+)$`)
	reOwned   = regexp.MustCompile(`(?i)\b(today|tonight|tomorrow|monday|tuesday|wednesday|thursday|friday|saturday|sunday|week)'s\b`)
	reBlock   = regexp.MustCompile(`(?i)^(?:block|reserve)(?:\s+out|\s+off)?\s+((?:an?\s+(?:hour|half)|half|\d|one|two|three|four|today|tonight|tomorrow|this|next|on|from|mon|tue|wed|thu|fri|sat|sun).*)$`)
	reLeft    = regexp.MustCompile(`(?i)\b(\d{1,2}[:.]\d{2}|\d{1,2}\s*(?:am|pm)|mondays?|tuesdays?|wednesdays?|thursdays?|fridays?|saturdays?|sundays?|mon|tue|wed|thu|fri|tomorrow|today|yesterday|every\s+\S+(?:\s+day)?|each\s+(?:day|week|month)|(?:next|last|this)\s+(?:week|month|year|morning|evening|afternoon)|january|february|april|june|july|august|september|october|november|december|(?:until|till)\s+\S+)\b|\b(march)\s*¦`)
	reFirst   = regexp.MustCompile(`(?i)^(?:my|the|our|an?|this|that|of)\s+`)
	reSpaces  = regexp.MustCompile(`[\s¦]+`)
)

func tidy(s string) string {
	s = strings.Trim(reSpaces.ReplaceAllString(s, " "), " ,;:-–?!.")
	return s
}

// name makes a title out of what is left, without joining words at its ends.
func name(s string) string {
	parts := []string{}
	for _, p := range strings.Split(s, "¦") {
		if p = trimEnds(p); p != "" {
			parts = append(parts, p)
		}
	}
	return trimEnds(strings.Join(parts, " "))
}

var reEnds = regexp.MustCompile(`(?i)(?:\s+|^)(?:on|at|in|for|from|to|the|a|an|and|this|by|starting|between|until|till|before|after|with|of)$`)
var reStarts = regexp.MustCompile(`(?i)^(?:on|at|for|from|to|and|of|:|,)\s+`)

func trimEnds(s string) string {
	s = tidy(s)
	for {
		t := tidy(reStarts.ReplaceAllString(reEnds.ReplaceAllString(s, ""), ""))
		if t == s {
			return s
		}
		s = t
	}
}

// lower changes only A to Z, so positions stay valid. Some other letters change their length.
func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func (i *Intent) scope(s string) string {
	m := reScope.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	switch {
	case m[1]+m[2] != "":
		i.Scope = cal.Whole
	case m[3] != "":
		i.Scope = cal.Following
	default:
		i.Scope = cal.This
	}
	return strings.Replace(s, m[0], gone, 1)
}

// target names an existing entry: words and perhaps its day or time.
func (i *Intent) target(s string, now time.Time) {
	l := &line{i.scope(s), now}
	i.When = l.parse(false)
	t := name(l.s)
	for reFirst.MatchString(t + " ") {
		n := strings.TrimSpace(reFirst.ReplaceAllString(t+" ", ""))
		if n == t {
			break
		}
		t = n
	}
	switch strings.ToLower(t) {
	case "it", "that", "this", "one", "meeting", "event", "appointment", "entry", "thing", "everything":
		if strings.EqualFold(t, "everything") {
			i.Scope = cal.Whole
			if len(i.When.Dates) == 0 {
				i.Why = "Say on which day, for example “cancel everything on Friday”."
			}
		}
		t = strings.ToLower(t)
	}
	i.Target = t
}

var reSame = re(`,?\s+(?:and\s+|but\s+)?(?:at\s+|keep\s+)?(?:the\s+)?same\s+(?:time|hour)[.!]?$`)

func onlyTime(s string, now time.Time, periods bool) (When, bool) {
	l := &line{s, now}
	w := l.parse(periods)
	return w, w.Problem != "" || w.some() && blank(l.s)
}

// Read understands one line. now is local time written in UTC.
func Read(text string, now time.Time) Intent {
	s := strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "\u00a0", " ", "¦", " ").Replace(strings.ToValidUTF8(text, " "))
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > 500 {
		return Intent{Kind: Unknown, Why: "That is too long. Write one thing at a time."}
	}
	switch {
	case s == "":
		return Intent{Kind: Unknown, Why: "There was nothing to read."}
	case reUndo.MatchString(s):
		return Intent{Kind: Undo}
	case reYes.MatchString(s):
		return Intent{Kind: Yes}
	case reNo.MatchString(s):
		return Intent{Kind: No}
	case reHelp.MatchString(s):
		return Intent{Kind: Help}
	}
	if m := reSame.FindStringIndex(s); m != nil {
		if i := Read(s[:m[0]], now); i.Kind == Move && i.Why == "" && len(i.To.Times) == 0 {
			i.To.Same = true
			return i
		}
	}
	s = rePolite.ReplaceAllString(reThanks.ReplaceAllString(s, ""), "")
	s = reOwned.ReplaceAllString(strings.TrimRight(s, ". !"), "$1")
	if i, ok := setting(s); ok {
		return i
	}
	if m := reRename.FindStringSubmatch(s); m != nil {
		i := Intent{Kind: Rename, Title: capital(strings.Trim(tidy(m[2]), `"`))}
		i.target(m[1], now)
		return i
	}
	if m := reIt.FindStringSubmatch(s); m != nil {
		if w, ok := onlyTime(m[1], now, false); ok && (w.HasDate() || w.HasTime()) && w.Rule == nil {
			return Intent{Kind: Move, Target: "it", When: When{Remind: -1}, To: w, Why: w.Problem}
		}
	}
	if m := rePlaceIs.FindStringSubmatch(s); m != nil {
		i := Intent{Kind: Place, Place: tidy(m[2])}
		i.target(m[1], now)
		return i
	}
	if m := reCancel.FindStringSubmatch(s); m != nil {
		i := Intent{Kind: Cancel}
		i.target(m[1], now)
		return i
	}
	if m := reExtend.FindStringSubmatch(s); m != nil {
		l := &line{m[4], now}
		if n, ok := l.length(); ok && blank(l.s) {
			i := Intent{Kind: Length, Minutes: n, Longer: m[3] == "by"}
			if v := strings.ToLower(m[1]); i.Longer && (v == "shorten" || v == "cut") {
				i.Minutes = -n
			}
			i.target(m[2], now)
			return i
		}
	}
	if i, ok := move(s, now); ok {
		return i
	}
	if m := reTrip.FindStringSubmatch(s); m != nil {
		if i, ok := trip(m[1], now); ok {
			return i
		}
	}
	if reFreeQ.MatchString(s) {
		l := &line{s, now}
		i := Intent{Kind: Free, When: l.parse(true)}
		rest := tidy(reFreeOut.ReplaceAllString(l.s, " "))
		if rest == "" || i.When.some() && !strings.HasPrefix(strings.ToLower(s), "when is ") {
			i.Title = name(regexp.MustCompile(`(?i)^.*\b(?:for|to)\s+`).ReplaceAllString(rest, ""))
			i.Why = i.When.Problem
			return i
		}
	}
	if m := reShow.FindString(s); m != "" {
		l := &line{s[len(m):], now}
		w := l.parse(true)
		if tidy(reShowOut.ReplaceAllString(l.s, " ")) == "" && w.Problem == "" {
			return Intent{Kind: Show, When: w}
		}
	}
	if w, ok := onlyTime(s, now, true); ok && w.Problem == "" && !w.HasTime() && (w.HasDate() || w.Span != nil) && w.Rule == nil && w.Minutes == 0 {
		return Intent{Kind: Show, When: w}
	}
	if m := reFind.FindStringSubmatch(s); m != nil {
		i := Intent{Kind: Find}
		i.target(m[1], now)
		if i.Target != "" {
			return i
		}
	}
	return add(s, now)
}

func add(s string, now time.Time) Intent {
	i := Intent{Kind: Add}
	quoted := ""
	if m := regexp.MustCompile(`"([^"]{1,200})"`).FindStringSubmatchIndex(s); m != nil {
		quoted = s[m[2]:m[3]]
		s = s[:m[0]] + gone + s[m[1]:]
	}
	said := reAdd.FindString(s)
	s = s[len(said):]
	if m := reBlock.FindStringSubmatch(s); said == "" && m != nil {
		said, s = "block", m[1]
	}
	if m := rePrivate.FindStringIndex(s); m != nil {
		i.Private = true
		s = s[:m[0]] + gone + s[m[1]:]
	}
	if m := reTravel.FindStringSubmatchIndex(s); m != nil {
		// the length stands right before the word
		for k := m[2]; k < m[3]; k++ {
			if k > 0 && s[k-1] != ' ' {
				continue
			}
			x := &line{s[k:m[3]], now}
			if n, ok := x.length(); ok && blank(x.s) {
				i.Travel = n
				head := regexp.MustCompile(`(?i)[,\s]*\b(?:and|with|plus)\s*$`).ReplaceAllString(s[:k], "")
				s = head + gone + s[m[1]:]
				break
			}
		}
	}
	if m := reMark.FindStringSubmatchIndex(s); m != nil {
		if p := s[m[2]:m[3]]; p[0] < '0' || p[0] > '9' {
			x := &line{p, now}
			w := x.parse(false)
			if !w.some() {
				i.Place = tidy(p)
				s = s[:m[0]] + gone + s[m[1]:]
			}
		}
	}
	l := &line{s, now}
	i.When = l.parse(false)
	// a period of days, such as a holiday from 3 to 8 March
	x := &line{s, now}
	if w := x.parse(true); w.Span != nil && w.Span.Words == "" && w.Problem == "" && w.Rule == nil {
		if l, i.When = x, w; w.HasTime() {
			i.When.Problem = "Several days and one time do not fit together. Write “every day at 10:00 until Friday”, or leave the time out."
		}
	}
	rest := l.s
	if i.Place == "" {
		if m := reAtPlace.FindStringSubmatchIndex(rest); m != nil {
			p := tidy(rest[m[2]:m[3]])
			if before := name(rest[:m[0]]); (before != "" || quoted != "" || name(rest[m[3]:]) != "") && !strings.EqualFold(p, "home") || before != "" {
				i.Place = p
				rest = rest[:m[0]] + gone + rest[m[3]:]
			}
		}
	}
	i.Title = capital(name(rest))
	if strings.HasPrefix(i.Title, "With ") {
		i.Title = "Meeting w" + i.Title[1:]
	}
	i.Why = i.When.Problem
	if quoted != "" {
		i.Title = quoted
	} else if m := reLeft.FindString(rest); m != "" && i.Why == "" && i.When.some() {
		i.Why = "I did not understand the part “" + tidy(m) + "”. If it belongs to the title, put the title in quotation marks."
	}
	switch {
	case i.Why != "":
		return i
	case !i.When.some() && said == "":
		i.Kind, i.Why = Unknown, "I did not find a day, a time or a wish that I know in that."
	case i.Title == "" && !i.When.some():
		i.Kind, i.Why = Unknown, "I did not find what this is about."
	default:
		return i
	}
	i.Title = ""
	return i
}

func trip(s string, now time.Time) (Intent, bool) {
	l := &line{s, now}
	w := l.parse(true)
	words := strings.Fields(name(l.s))
	for n := min(4, len(words)); n > 0; n-- {
		c := strings.Join(words[:n], " ")
		if z, ok := City(c); ok && len(words) == n {
			return Intent{Kind: Trip, City: z, CityWas: capital(c), When: w, Why: w.Problem}, true
		}
	}
	if w.Span != nil && len(words) > 0 && len(words) <= 4 {
		return Intent{Kind: Trip, CityWas: strings.Join(words, " "), When: w, Why: "I do not know the time zone of “" + strings.Join(words, " ") + "”. Name a larger city nearby, or a zone such as Europe/Berlin."}, true
	}
	return Intent{}, false
}

func move(s string, now time.Time) (Intent, bool) {
	i, ok := change(s, now)
	if m := reMove.FindStringSubmatch(s); ok && m != nil {
		i.scope(m[1])
	}
	return i, ok
}

func change(s string, now time.Time) (Intent, bool) {
	m := reMove.FindStringSubmatch(s)
	if m == nil {
		return Intent{}, false
	}
	var said Intent
	verb, rest := strings.ToLower(strings.Fields(s)[0]), strings.TrimSpace(said.scope(m[1]))
	early := func(w string) bool {
		w = strings.ToLower(w)
		return w == "earlier" || w == "forward" || w == "up" || w == "" && verb == "bring"
	}
	amount := func(x string) (int, bool) {
		l := &line{x, now}
		if n, ok := l.length(); ok && blank(l.s) {
			return n, true
		}
		if d := regexp.MustCompile(`(?i)^(a|an|one|two|three|four|five|six|\d+)\s+(day|week)s?$`).FindStringSubmatch(strings.TrimSpace(x)); d != nil {
			n := int(number(strings.ToLower(d[1]))) * 1440
			if strings.EqualFold(d[2], "week") {
				n *= 7
			}
			return n, true
		}
		return 0, false
	}
	shift := func(target, by, way string) (Intent, bool) {
		n, ok := amount(by)
		if !ok || strings.TrimSpace(target) == "" {
			return Intent{}, false
		}
		if early(way) {
			n = -n
		}
		i := Intent{Kind: Shift, Minutes: n}
		i.target(target, now)
		return i, true
	}
	if b := reBy.FindStringSubmatch(rest); b != nil {
		if i, ok := shift(b[1], b[3], b[2]+b[4]); ok {
			return i, true
		}
	}
	if b := reLater.FindStringSubmatch(rest); b != nil {
		if i, ok := shift(b[1], b[2], b[3]); ok {
			return i, true
		}
	}
	// the last “to” whose right side is only about time
	low := lower(rest)
	for k := strings.Index(low, " to "); k > 0; {
		right := rest[k+4:]
		if reHour.MatchString(right) {
			right = "at " + right
		}
		if w, ok := onlyTime(right, now, false); ok && (w.HasDate() || w.HasTime() || w.Shift != "" || w.Problem != "") && w.Rule == nil {
			i := Intent{Kind: Move, To: w, Why: w.Problem}
			i.target(rest[:k], now)
			return i, true
		} else if ok && w.Minutes > 0 {
			i := Intent{Kind: Length, Minutes: w.Minutes}
			i.target(rest[:k], now)
			return i, true
		}
		n := strings.Index(low[k+4:], " to ")
		if n < 0 {
			break
		}
		k += 4 + n
	}
	if verb == "make" || verb == "change" {
		if b := reLong.FindStringSubmatch(s); b != nil {
			ws := strings.Fields(rest)
			for k := 1; k < len(ws); k++ {
				if n, ok := amount(strings.TrimSuffix(strings.Join(ws[k:], " "), " long")); ok && n < 1440 {
					i := Intent{Kind: Length, Minutes: n}
					i.target(strings.Join(ws[:k], " "), now)
					return i, true
				}
			}
		}
	}
	if verb == "postpone" || verb == "delay" || verb == "reschedule" || verb == "move" {
		i := Intent{Kind: Move, Why: "Say where it should go, for example “to Friday at 3 pm” or “by 30 minutes”."}
		i.target(rest, now)
		return i, true
	}
	return Intent{}, false
}

var (
	reNoBefore = regexp.MustCompile(`(?i)^(?:no|never\s+(?:any\s+)?|don'?t\s+(?:book|plan|schedule)\s+(?:any\s+)?)\s*(?:meetings?|calls?|appointments?|bookings?|anything)\s+(before|after|earlier\s+than|later\s+than)\s+(.+)$`)
	reNoDays   = regexp.MustCompile(`(?i)^(?:no|never)\s+(?:meetings?|calls?|appointments?|bookings?)\s+on\s+(.+)$`)
	reBuffer   = regexp.MustCompile(`(?i)^(?:leave|keep|always\s+leave|i\s+need)\s+(.+?)\s+(?:between|around|before\s+and\s+after)\s+(?:my\s+)?(?:meetings?|appointments?|calls?|events?|entries)$`)
	reWork     = regexp.MustCompile(`(?i)^(?:i\s+work|my\s+(?:working\s+)?hours\s+are|working\s+hours\s*:?)\s+(.+)$`)
	reLunch    = regexp.MustCompile(`(?i)^(?:keep|protect|no\s+meetings?)\s+(?:my\s+)?(?:lunch(?:\s+(?:break|free))?|(?:during|over)\s+lunch|a\s+break)\s*(?:free\s*)?(?:from\s+|between\s+|,\s*)?(.+)$`)
)

func setting(s string) (Intent, bool) {
	noon := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := func(x string) (int, bool) {
		w, ok := onlyTime("at "+strings.TrimPrefix(strings.ToLower(x), "at "), noon, false)
		if ok && w.Problem == "" && len(w.Times) > 0 && w.Minutes == 0 {
			return w.Times[0].Min, true
		}
		return 0, false
	}
	if m := reNoBefore.FindStringSubmatch(s); m != nil {
		k := strings.ToLower(m[1])
		before := strings.HasPrefix(k, "before") || strings.HasPrefix(k, "earlier")
		if n, ok := clock(m[2]); ok {
			if before {
				if n >= 13*60 && n <= 18*60 && !strings.Contains(strings.ToLower(m[2]), "pm") && !strings.HasPrefix(m[2], "1") {
					n -= 720 // no meetings before 6 means the morning
				}
				return Intent{Kind: Setting, Pref: "before", Value: n}, true
			}
			if n < 12*60 && !strings.Contains(strings.ToLower(m[2]), "am") {
				n += 720
			}
			return Intent{Kind: Setting, Pref: "after", Value: n}, true
		}
		return Intent{Kind: Setting, Why: "I did not understand “" + m[2] + "” as a time of day."}, true
	}
	if m := reNoDays.FindStringSubmatch(s); m != nil {
		if ds := dayList(m[1], 0); len(ds) > 0 && blank(reDayWord.ReplaceAllString(m[1], "")) {
			i := Intent{Kind: Setting, Pref: "day"}
			for _, d := range ds {
				i.Days = append(i.Days, d.Day)
			}
			return i, true
		}
	}
	if m := reBuffer.FindStringSubmatch(s); m != nil {
		l := &line{m[1], noon}
		if n, ok := l.length(); ok && blank(l.s) {
			return Intent{Kind: Setting, Pref: "buffer", Value: n}, true
		}
	}
	for k, r := range map[string]*regexp.Regexp{"work": reWork, "lunch": reLunch} {
		if m := r.FindStringSubmatch(s); m != nil {
			w, ok := onlyTime("from "+strings.TrimPrefix(strings.ToLower(m[1]), "from "), noon, false)
			if ok && w.Problem == "" && len(w.Times) == 1 && w.Minutes > 0 && w.Times[0].Min+w.Minutes <= 1440 {
				return Intent{Kind: Setting, Pref: k, Value: w.Times[0].Min, Value2: w.Times[0].Min + w.Minutes}, true
			}
		}
	}
	return Intent{}, false
}
