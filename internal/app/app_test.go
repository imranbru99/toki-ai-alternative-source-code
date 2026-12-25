package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/toki-ai-alternative-source-code/web"
)

var noon = time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC) // a Monday

type world struct {
	*service
	t      *testing.T
	ws, me int64
}

func setup(t *testing.T, cfg platform.Config) *world {
	t.Helper()
	cfg.DataDir, cfg.AllowPrivateNet = t.TempDir(), true
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://localhost"
	}
	a, err := platform.New(cfg, Brand, web.FS)
	if err != nil {
		t.Fatal(err)
	}
	if err := Setup(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.DB.Close() })
	u, err := a.CreateUser("Ann", "ann@x.test", "long-password-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := a.CreateWorkspace("W", u)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Run("UPDATE users SET timezone='Europe/Berlin' WHERE id=?", u); err != nil {
		t.Fatal(err)
	}
	s := newService(a)
	s.now = func() time.Time { return noon }
	return &world{s, t, ws, u}
}

func (w *world) who(uid int64) *person {
	w.t.Helper()
	p, err := w.person(w.a.DB, w.ws, uid)
	if err != nil || p == nil {
		w.t.Fatal("no person", err)
	}
	return p
}

func (w *world) ask(line string) (answer, []choice) {
	w.t.Helper()
	a, err := w.hear(context.Background(), w.who(w.me), line, "web")
	if err != nil {
		w.t.Fatalf("%q: %v", line, err)
	}
	if a.Change == 0 {
		return a, nil
	}
	ch, err := w.change(w.a.DB, w.who(w.me), a.Change)
	if err != nil {
		w.t.Fatal(err)
	}
	return a, choices(ch)
}

func (w *world) save(line string, n int) int64 {
	w.t.Helper()
	a, cs := w.ask(line)
	if len(cs) <= n {
		w.t.Fatalf("%q gives %d choices: %s", line, len(cs), a.Text)
	}
	if _, err := w.confirm(w.who(w.me), a.Change, n); err != nil {
		w.t.Fatalf("%q: %v", line, err)
	}
	return a.Change
}

func (w *world) week(days int) string {
	w.t.Helper()
	p := w.who(w.me)
	os, err := w.occs(w.a.DB, p, noon.AddDate(0, 0, -1), noon.AddDate(0, 0, days))
	if err != nil {
		w.t.Fatal(err)
	}
	l := []string{}
	for _, o := range os {
		l = append(l, o.Title+" "+p.local(o.Start).Format("02.01 15:04"))
	}
	return strings.Join(l, "; ")
}

func (w *world) is(days int, want string) {
	w.t.Helper()
	if got := w.week(days); got != want {
		w.t.Errorf("calendar\n got %s\nwant %s", got, want)
	}
}

func TestTalk(t *testing.T) {
	w := setup(t, platform.Config{})
	_, cs := w.ask("lunch with Ana Thursday 12:30 for an hour")
	if len(cs) != 1 || cs[0].After[0].When != "Thu 7 May, 12:30–13:30" {
		t.Fatalf("%+v", cs)
	}
	w.is(14, "") // nothing is saved by asking
	w.save("lunch with Ana Thursday 12:30 for an hour", 0)
	w.is(14, "Lunch with Ana 07.05 12:30")
	if _, cs = w.ask("call with Bo Thursday 13:00"); len(cs[0].Clash) != 1 {
		t.Errorf("no clash: %+v", cs)
	}
	w.save("move lunch with Ana to Friday", 0)
	w.is(14, "Lunch with Ana 08.05 12:30")
	if a, _ := w.ask("undo that"); !strings.HasPrefix(a.Text, "Taken back") {
		t.Error(a.Text)
	}
	w.is(14, "Lunch with Ana 07.05 12:30")
	if a, _ := w.ask("flibber the glorp"); a.Change != 0 || !strings.Contains(a.Text, "did not understand") {
		t.Error(a.Text)
	}
	w.save("cancel lunch with Ana", 0)
	w.is(14, "")
	if a, cs := w.ask("cancel lunch with Ana"); a.Change != 0 {
		t.Error("found something that is gone", cs)
	}
	if _, cs := w.ask("dinner on Friday at 8"); len(cs) < 1 {
		t.Error("no card")
	}
}

func TestSeries(t *testing.T) {
	w := setup(t, platform.Config{})
	w.save("Review every Tuesday at 9:00 for 30 minutes", 0)
	all := "Review 05.05 09:00; Review 12.05 09:00; Review 19.05 09:00"
	w.is(20, all)
	_, cs := w.ask("move review on 12 May to 10:00")
	if len(cs) != 3 {
		t.Fatalf("want one, following and all: %d", len(cs))
	}
	for n, want := range []string{"Review 05.05 09:00; Review 12.05 10:00; Review 19.05 09:00", "Review 05.05 09:00; Review 12.05 10:00; Review 19.05 10:00", "Review 05.05 10:00; Review 12.05 10:00; Review 19.05 10:00"} {
		w.save("move review on 12 May to 10:00", n)
		w.is(20, want)
		w.ask("undo")
		w.is(20, all)
	}
	// one date that was moved stays moved when the others change
	w.save("move review on 12 May to 11:00", 0)
	w.save("cancel review on 19 May", 0)
	w.is(27, "Review 05.05 09:00; Review 12.05 11:00; Review 26.05 09:00")
}

func TestCardsAreChecked(t *testing.T) {
	w := setup(t, platform.Config{})
	w.save("dentist on Wednesday at 15:00", 0)
	a, _ := w.ask("move dentist to Friday")
	b, _ := w.ask("move dentist to Thursday")
	if _, err := w.confirm(w.who(w.me), a.Change, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.confirm(w.who(w.me), b.Change, 0); err == nil || !strings.Contains(err.Error(), "changed in the meantime") {
		t.Error("an old card overwrote a newer change:", err)
	}
	if _, err := w.confirm(w.who(w.me), a.Change, 0); err == nil {
		t.Error("confirmed twice")
	}
	w.is(14, "Dentist 08.05 15:00")
	// something arrives at the same time before the card is confirmed
	c, _ := w.ask("gym on Thursday at 18:00")
	w.save("theatre on Thursday at 18:00", 0)
	if _, err := w.confirm(w.who(w.me), c.Change, 0); err == nil || !strings.Contains(err.Error(), "in the meantime") {
		t.Error("no new warning:", err)
	}
	if _, err := w.confirm(w.who(w.me), c.Change, 0); err != nil {
		t.Error("the second look must work:", err)
	}
	// another person cannot use the card
	x, _ := w.a.CreateUser("Bo", "bo@x.test", "long-password-1", "user")
	if err := w.a.AddMember(w.ws, x, "manager"); err != nil {
		t.Fatal(err)
	}
	d, _ := w.ask("opera on Friday at 20:00")
	for _, err := range []error{func() error { _, e := w.confirm(w.who(x), d.Change, 0); return e }(), func() error { _, e := w.undo(w.who(x), a.Change); return e }(), w.drop(w.who(x), d.Change)} {
		if err != platform.ErrNotFound {
			t.Error("a manager touched a private card:", err)
		}
	}
}

func TestTripAndHabits(t *testing.T) {
	w := setup(t, platform.Config{})
	w.save("I'm in Tokyo from 11 to 15 May", 0)
	w.save("sushi on 12 May at 19:00", 0)
	p := w.who(w.me)
	os, _ := w.occs(w.a.DB, p, noon, noon.AddDate(0, 0, 14))
	if len(os) != 1 || os[0].Start.UTC().Format("2006-01-02 15:04") != "2026-05-12 10:00" {
		t.Errorf("not Tokyo time: %+v", os)
	}
	w.save("no meetings before 10", 0)
	gs, err := w.free(w.a.DB, []*person{w.who(w.me)}, w.who(w.me).today().AddDate(0, 0, 1), w.who(w.me).today().AddDate(0, 0, 1), 30, "")
	if err != nil || len(gs) != 1 || w.who(w.me).local(gs[0].Start).Format("15:04") != "10:00" {
		t.Errorf("%v %v", gs, err)
	}
	w.ask("undo")
	if n := w.who(w.me).prefs.I("nobefore"); n != 0 {
		t.Error("the habit stayed", n)
	}
}

func post(h http.Handler, path string, v url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://example.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestOneSlotOneBooking(t *testing.T) {
	w := setup(t, platform.Config{})
	w.now = time.Now
	id, err := w.a.DB.Insert("pages", Row{"workspace_id": w.ws, "user_id": w.me, "slug": "talk", "title": "Talk", "lengths": "30", "before": 0, "after": 15, "notice": 0, "ahead": 14, "per_day": 2, "step": 30, "active": 1, "created_at": 1})
	if err != nil {
		t.Fatal(err)
	}
	pg, _ := w.a.DB.One("SELECT * FROM pages WHERE id=?", id)
	ts, err := w.slots(w.a.DB, pg, w.who(w.me), 30, 0)
	if err != nil || len(ts) < 4 {
		t.Fatal(len(ts), err)
	}
	at := ts[len(ts)-6]
	var g sync.WaitGroup
	var mu sync.Mutex
	good := 0
	h := w.a.Handler()
	for n := range 16 {
		g.Add(1)
		go func() {
			defer g.Done()
			r := post(h, "/b/talk", url.Values{"name": {"G"}, "email": {fmt.Sprintf("g%d@x.test", n)}, "minutes": {"30"}, "start": {fmt.Sprint(at.Unix())}, "zone": {"UTC"}})
			if strings.HasPrefix(r.Header().Get("Location"), "/booking/") {
				mu.Lock()
				good++
				mu.Unlock()
			}
		}()
	}
	g.Wait()
	if n := w.a.DB.Int("SELECT COUNT(*) FROM bookings"); good != 1 || n != 1 {
		t.Fatalf("%d said yes, %d stored", good, n)
	}
	after, _ := w.slots(w.a.DB, pg, w.who(w.me), 30, 0)
	for _, x := range after {
		if d := x.Sub(at).Abs(); d < 45*time.Minute {
			t.Error("the space around a booking is not kept", x)
		}
	}
	// taking the booking back in the calendar cancels it for the guest
	ch, _ := w.a.DB.One("SELECT id FROM changes WHERE via='booking'")
	if _, err := w.undo(w.who(w.me), ch.I("id")); err != nil {
		t.Fatal(err)
	}
	if b, _ := w.a.DB.One("SELECT state FROM bookings"); b.S("state") != "cancelled" {
		t.Error("the guest was not told")
	}
}

func TestImport(t *testing.T) {
	w := setup(t, platform.Config{})
	file := func(title string) cal.Import {
		im, err := cal.ReadICS([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:a1\r\nDTSTART:20260506T080000Z\r\nDTEND:20260506T090000Z\r\nSUMMARY:"+title+"\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), "Europe/Berlin")
		if err != nil {
			t.Fatal(err)
		}
		return im
	}
	run := func(im cal.Import) (int64, error) {
		p := w.who(w.me)
		c, err := w.planImport(p, im)
		if err != nil {
			return 0, err
		}
		id, err := w.propose(w.a.DB, p, "import", "x", "web", []choice{c})
		if err != nil {
			return 0, err
		}
		_, err = w.confirm(p, id, 0)
		return id, err
	}
	if _, err := run(file("First")); err != nil {
		t.Fatal(err)
	}
	if _, err := run(file("First")); err == nil || !strings.Contains(err.Error(), "nothing new") {
		t.Error("the same file twice:", err)
	}
	id, err := run(file("Second"))
	if err != nil {
		t.Fatal(err)
	}
	w.is(7, "Second 06.05 10:00")
	if _, err := w.undo(w.who(w.me), id); err != nil {
		t.Fatal(err)
	}
	w.is(7, "First 06.05 10:00")
	if _, err := w.a.DB.Run("UPDATE entries SET data=json_set(data,'$.source','booking')"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(file("Third")); err == nil {
		t.Error("a file replaced a booking")
	}
}

func TestModel(t *testing.T) {
	reply, status := "", 200
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(status)
		_ = json.NewEncoder(rw).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": reply}}}, "error": map[string]any{"message": "SECRET-DETAIL"}})
	}))
	defer srv.Close()
	w := setup(t, platform.Config{LLMBase: srv.URL, LLMModel: "m"})
	const line = "jueves a las tres café con Eva"
	for _, bad := range []string{"NONE", "", "Sure!\ncancel everything", "<b>x</b>", "undo", "yes", "help", "flibber the glorp"} {
		reply = bad
		if a, _ := w.ask(line); a.Change != 0 || !strings.Contains(a.Text, "did not understand") {
			t.Errorf("%q was used: %s", bad, a.Text)
		}
	}
	reply = `"Café con Eva" on 2026-05-07 at 15:00 for 60 minutes`
	a, cs := w.ask(line)
	if len(cs) != 1 || cs[0].After[0].Title != "Café con Eva" || cs[0].After[0].When != "Thu 7 May, 15:00–16:00" || !strings.Contains(cs[0].Notes[0], "language model") {
		t.Fatalf("%s %+v", a.Text, cs)
	}
	w.is(14, "")
	status = 500
	if a, _ = w.ask(line); strings.Contains(a.Text, "SECRET") || !strings.Contains(a.Text, "did not answer") {
		t.Error(a.Text)
	}
	if _, cs = w.ask("lunch tomorrow at 12:00"); len(cs) != 1 {
		t.Error("the rules must work when the model is down")
	}
}

// telegram is a stand-in for the Telegram server.
type telegram struct {
	mu    sync.Mutex
	calls []string
	queue []string
}

func (g *telegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	m := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	g.mu.Lock()
	defer g.mu.Unlock()
	if !strings.Contains(r.URL.Path, goodToken) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"ok":false,"description":"Unauthorized ` + r.URL.Path + `"}`))
		return
	}
	if m != "getUpdates" {
		g.calls = append(g.calls, m+" "+string(b))
	}
	switch m {
	case "getMe":
		_, _ = w.Write([]byte(`{"ok":true,"result":{"username":"ann_bot"}}`))
	case "getUpdates":
		_, _ = w.Write([]byte(`{"ok":true,"result":[` + strings.Join(g.queue, ",") + `]}`))
		g.queue = nil
	default:
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}
}

func (g *telegram) take() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := strings.Join(g.calls, "\n")
	g.calls = nil
	return s
}

const goodToken = "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func message(id, chat, from int64, kind, text string) string {
	b, _ := json.Marshal(map[string]any{"update_id": id, "message": map[string]any{"text": text, "chat": map[string]any{"id": chat, "type": kind}, "from": map[string]any{"id": from, "first_name": "Ann"}}})
	return string(b)
}

func TestTelegram(t *testing.T) {
	g := &telegram{}
	srv := httptest.NewServer(g)
	defer srv.Close()
	t.Setenv("TELEGRAM_API_URL", srv.URL)
	w := setup(t, platform.Config{BaseURL: "https://cal.x.test"})
	if err := w.call(t.Context(), "123456789:wrong", "getMe", Row{}, nil); err != errBotKey {
		t.Errorf("a raw error got out: %v", err)
	}
	code := "ABCDEF0123"
	if _, err := w.a.DB.Insert("bots", Row{"workspace_id": w.ws, "user_id": w.me, "token": w.a.Seal(goodToken), "name": "ann_bot", "mode": "webhook", "hook": "hook1", "secret": platform.Hash("s3cret"), "code": platform.Hash(code), "code_until": platform.Now() + 900}); err != nil {
		t.Fatal(err)
	}
	h := w.a.Handler()
	hook := func(path, secret, body string) (int, string) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, r)
		return rw.Code, g.take()
	}
	const at = "/webhooks/telegram/hook1"
	silent := func(name string, status int, path, secret, body string) {
		t.Helper()
		if c, out := hook(path, secret, body); c != status || out != "" {
			t.Errorf("%s: %d %s", name, c, out)
		}
	}
	silent("unknown hook", 404, "/webhooks/telegram/nope", "s3cret", message(1, 7, 7, "private", code))
	silent("wrong secret", 403, at, "guess", message(1, 7, 7, "private", code))
	silent("no secret", 403, at, "", message(1, 7, 7, "private", code))
	silent("no code", 200, at, "s3cret", message(1, 9, 9, "private", "lunch tomorrow at 12:00"))
	silent("wrong code", 200, at, "s3cret", message(2, 9, 9, "private", "ABCDEF0000"))
	silent("a group", 200, at, "s3cret", message(3, -5, 7, "group", code))
	if _, out := hook(at, "s3cret", message(4, 7, 7, "private", "/start "+code)); !strings.Contains(out, "Connected") {
		t.Fatal("not linked:", out)
	}
	silent("stranger after linking", 200, at, "s3cret", message(5, 9, 9, "private", "show today"))
	silent("stranger with the used code", 200, at, "s3cret", message(6, 9, 9, "private", code))
	silent("an old update", 200, at, "s3cret", message(4, 7, 7, "private", "help"))
	_, out := hook(at, "s3cret", message(7, 7, 7, "private", "lunch tomorrow at 12:00"))
	id := w.a.DB.Int("SELECT MAX(id) FROM changes")
	if !strings.Contains(out, fmt.Sprintf(`"callback_data":"c:%d:0"`, id)) || !strings.Contains(out, "After: Lunch") {
		t.Fatal(out)
	}
	silent("the same update again", 200, at, "s3cret", message(7, 7, 7, "private", "lunch tomorrow at 12:00"))
	press := func(n, chat int64, data string) string {
		_, out := hook(at, "s3cret", fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"q","data":%q,"from":{"id":%d},"message":{"message_id":3,"chat":{"id":%d}}}}`, n, data, chat, chat))
		return out
	}
	if out := press(8, 9, fmt.Sprintf("c:%d:0", id)); out != "" || w.a.DB.Int("SELECT COUNT(*) FROM entries") != 0 {
		t.Error("a stranger pressed a button:", out)
	}
	if out := press(9, 7, fmt.Sprintf("c:%d:0", id)); !strings.Contains(out, "Saved: Lunch") || w.a.DB.Int("SELECT COUNT(*) FROM entries WHERE gone=0") != 1 {
		t.Error(out)
	}
	if out := press(10, 7, fmt.Sprintf("u:%d:0", id)); !strings.Contains(out, "Taken back") || w.a.DB.Int("SELECT COUNT(*) FROM entries WHERE gone=0") != 0 {
		t.Error(out)
	}
	for _, x := range []string{"", "c", "c:x:y", "z:1:0", "c:999:0", "c:1:-4"} {
		press(1+w.a.DB.Int("SELECT last_update FROM bots"), 7, x)
	}
	// a suspended person has no bot
	_, _ = w.a.DB.Run("UPDATE users SET status='suspended' WHERE id=?", w.me)
	silent("suspended", 200, at, "s3cret", message(9000, 7, 7, "private", "show today"))
}

func TestTelegramPolling(t *testing.T) {
	g := &telegram{}
	srv := httptest.NewServer(g)
	defer srv.Close()
	t.Setenv("TELEGRAM_API_URL", srv.URL)
	w := setup(t, platform.Config{})
	if _, err := w.a.DB.Insert("bots", Row{"workspace_id": w.ws, "user_id": w.me, "token": w.a.Seal(goodToken), "name": "ann_bot", "mode": "poll", "hook": "hook1", "secret": "x", "chat": 7, "sender": 7, "next_at": platform.Now() + 600}); err != nil {
		t.Fatal(err)
	}
	g.queue = []string{message(20, 7, 7, "private", "show today"), message(21, 7, 7, "private", "help")}
	_, _ = w.a.DB.Run("UPDATE bots SET next_at=0")
	for range 40 { // the loops of the app may be faster than this call
		w.poll(t.Context())
		if w.a.DB.Int("SELECT last_update FROM bots") == 21 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if n := strings.Count(g.take(), "sendMessage"); n != 2 {
		t.Errorf("%d answers", n)
	}
	w.now = func() time.Time { return noon }
	w.save("dentist today at 13:00", 0)
	w.now = func() time.Time { return noon.Add(52 * time.Minute) }
	g.take()
	w.remind(t.Context())
	w.remind(t.Context())
	if out := g.take(); strings.Count(out, "sendMessage") != 1 || !strings.Contains(out, "Dentist") {
		t.Error("the reminder must come once:", out)
	}
}

func TestSeed(t *testing.T) {
	w := setup(t, platform.Config{})
	if err := Seed(w.a, w.ws, w.me); err != nil {
		t.Fatal(err)
	}
	if w.a.DB.Int("SELECT COUNT(*) FROM entries") < 20 || w.a.DB.Int("SELECT COUNT(*) FROM bookings") != 2 {
		t.Error("the demo is not complete")
	}
}

// The lines on the home page and in the README must work.
func TestPromisedLines(t *testing.T) {
	w := setup(t, platform.Config{})
	w.save("dentist tomorrow at 15:00", 0)
	w.save("Coffee Friday at 15:30", 0)
	w.save("Tea Friday at 14:00", 0)
	w.save("Yoga Friday at 9:00", 0)
	if _, cs := w.ask("cancel everything on Friday afternoon"); len(cs) != 1 || len(cs[0].Before) != 2 {
		t.Errorf("%+v", cs)
	}
	if a, cs := w.ask("cancel everything on Friday from 2 to 4 pm"); len(cs) != 0 {
		t.Error("cleared single hours", a.Text)
	}
	if a, cs := w.ask("cancel everything"); len(cs) != 0 {
		t.Error("removed without a day", a.Text)
	}
	for _, x := range []struct {
		line  string
		cards int
	}{{"Lunch with Ana Thursday 12:30 for an hour", 1}, {"Standup every weekday at 9:15 until 30 June", 1}, {"Move my dentist to next week", 4}, {"move my dentist to next week, same time", 1}, {"No meetings before 10", 1}, {"I'm in Tokyo from 3 to 8 March", 1}, {"Cancel everything on Friday afternoon", 1}, {"move my dentist to next week at 10, same time", 0}, {"call tomorrow at 8", 2}} {
		if a, cs := w.ask(x.line); len(cs) != x.cards {
			t.Errorf("%q: %d choices, %s", x.line, len(cs), a.Text)
		}
	}
	w.save("Standup every weekday at 9:15 until 30 June", 0)
	if a, cs := w.ask("Move all standups to 9:30"); len(cs) != 1 {
		t.Errorf("%d %s", len(cs), a.Text)
	}
	if a, _ := w.ask("When am I free for two hours before Friday?"); len(a.Items) == 0 {
		t.Error(a.Text)
	}
	if a, _ := w.ask("Undo that"); !strings.Contains(a.Text, "Taken back") {
		t.Error(a.Text)
	}
}
