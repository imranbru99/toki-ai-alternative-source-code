package app

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/agent"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/cal"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

func readJSON(c *ctx, v any) error {
	if err := json.NewDecoder(io.LimitReader(c.R.Body, 64<<10)).Decode(v); err != nil {
		return errJSON
	}
	return nil
}

// keyed checks a personal key before it calls a handler.
func (s *service) keyed(scope string, h func(c *ctx, p *person) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := &ctx{W: w, R: r, App: s.a}
		w.Header().Set("Cache-Control", "no-store")
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		var k Row
		if ok && strings.HasPrefix(key, "pk_") {
			k, _ = s.a.DB.One("SELECT * FROM mykeys WHERE hash=?", platform.Hash(key))
		}
		var p *person
		if k != nil {
			p, _ = s.person(s.a.DB, k.I("workspace_id"), k.I("user_id"))
		}
		if p == nil {
			_ = c.JSON(401, Row{"error": "missing or invalid personal key"})
			return
		}
		if !s.a.Allow("mykey:"+k.S("id"), 120, time.Minute) {
			w.Header().Set("Retry-After", "60")
			_ = c.JSON(429, Row{"error": "rate limit reached: 120 requests per minute"})
			return
		}
		if scope == "write" && k.S("scope") != "write" {
			_ = c.JSON(403, Row{"error": "this key can only read"})
			return
		}
		c.WS, _ = s.a.DB.One("SELECT * FROM workspaces WHERE id=?", p.ws)
		c.User, _ = s.a.DB.One("SELECT * FROM users WHERE id=?", p.uid)
		c.Role = p.Role
		if k.I("last_seen") < platform.Now()-30 {
			_, _ = s.a.DB.Run("UPDATE mykeys SET last_seen=? WHERE id=?", platform.Now(), k.I("id"))
		}
		fail(c, h(c, p))
	}
}

var tokenRe = regexp.MustCompile(`^\d{5,15}:[A-Za-z0-9_-]{30,60}$`)

// The address of a request contains the token, so the cause of a failure stays inside.
var (
	errBot     = platform.UserError("Telegram did not accept the request.")
	errBotAway = platform.UserError("Telegram could not be reached.")
	errBotKey  = platform.UserError("Telegram does not know this bot token.")
)

// call asks the Telegram server for something.
func (s *service) call(c context.Context, token, method string, in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	c, stop := context.WithTimeout(c, 15*time.Second)
	defer stop()
	q, err := http.NewRequestWithContext(c, "POST", s.telegram+"/bot"+token+"/"+method, bytes.NewReader(b))
	if err != nil {
		return errBot
	}
	q.Header.Set("Content-Type", "application/json")
	r, err := s.http.Do(q)
	if err != nil {
		return errBotAway
	}
	defer r.Body.Close()
	var a struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&a); err != nil || !a.OK {
		if r.StatusCode == 401 || r.StatusCode == 404 {
			return errBotKey
		}
		return errBot
	}
	if out != nil && json.Unmarshal(a.Result, out) != nil {
		return errBot
	}
	return nil
}

type update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		From struct {
			ID    int64  `json:"id"`
			Bot   bool   `json:"is_bot"`
			First string `json:"first_name"`
		} `json:"from"`
	} `json:"message"`
	Press *struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		From struct {
			ID int64 `json:"id"`
		} `json:"from"`
		Message *struct {
			ID   int64 `json:"message_id"`
			Chat struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	} `json:"callback_query"`
}

func (s *service) botRoutes() {
	a := s.a
	a.Member("POST /app/bot", "viewer", func(c *ctx) error {
		p, err := s.me(c)
		if err != nil {
			return err
		}
		if !a.Allow(fmt.Sprintf("bot:%d", p.uid), 20, time.Hour) {
			return platform.UserError("Too many attempts. Please try again later.")
		}
		t := c.F("token")
		if !tokenRe.MatchString(t) {
			return platform.UserError("That does not look like a bot token. BotFather sends it in the form 123456789:AbC….")
		}
		var me struct {
			Username string `json:"username"`
		}
		if err := s.call(c.R.Context(), t, "getMe", Row{}, &me); err != nil {
			return err
		}
		hook, secret := platform.Token(16), platform.Token(24)
		mode := "poll"
		if strings.HasPrefix(a.Cfg.BaseURL, "https://") {
			mode = "webhook"
			err = s.call(c.R.Context(), t, "setWebhook", Row{"url": a.Cfg.BaseURL + "/webhooks/telegram/" + hook, "secret_token": secret, "allowed_updates": []string{"message", "callback_query"}, "drop_pending_updates": true}, nil)
		} else {
			err = s.call(c.R.Context(), t, "deleteWebhook", Row{"drop_pending_updates": true}, nil)
		}
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("INSERT OR REPLACE INTO bots(workspace_id,user_id,token,name,mode,hook,secret) VALUES(?,?,?,?,?,?,?)", p.ws, p.uid, a.Seal(t), cal.Clean(me.Username, 64), mode, hook, platform.Hash(secret)); err != nil {
			return err
		}
		return s.linkCode(c)
	})
	a.Member("POST /app/bot/link", "viewer", s.linkCode)
	a.Member("POST /app/bot/remove", "viewer", func(c *ctx) error {
		b, err := a.DB.One("SELECT * FROM bots WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID())
		if err != nil {
			return err
		} else if b == nil {
			return platform.ErrNotFound
		}
		_ = s.call(c.R.Context(), a.Open(b.S("token")), "deleteWebhook", Row{}, nil)
		if _, err := a.DB.Run("DELETE FROM bots WHERE workspace_id=? AND user_id=?", c.WSID(), c.UID()); err != nil {
			return err
		}
		return c.Go("/app/connect", "The bot was disconnected and its token was deleted.")
	})
	a.Mux.HandleFunc("POST /webhooks/telegram/{hook}", func(w http.ResponseWriter, r *http.Request) {
		b, err := a.DB.One("SELECT * FROM bots WHERE hook=? AND mode='webhook'", r.PathValue("hook"))
		if err != nil || b == nil {
			w.WriteHeader(404)
			return
		}
		if subtle.ConstantTimeCompare([]byte(platform.Hash(r.Header.Get("X-Telegram-Bot-Api-Secret-Token"))), []byte(b.S("secret"))) != 1 {
			w.WriteHeader(403)
			return
		}
		var u update
		if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&u); err != nil {
			w.WriteHeader(400)
			return
		}
		s.handle(r.Context(), b, u)
		w.WriteHeader(200)
	})
}

// linkCode shows a code that connects one chat.
func (s *service) linkCode(c *ctx) error {
	code := strings.ToUpper(platform.Token(5))
	n, err := s.a.DB.Changed("UPDATE bots SET code=?,code_until=?,tries=0 WHERE workspace_id=? AND user_id=?", platform.Hash(code), platform.Now()+900, c.WSID(), c.UID())
	if err != nil {
		return err
	} else if n == 0 {
		return platform.ErrNotFound
	}
	return s.connectPage(c, Row{"Code": code})
}

// poll fetches messages for one bot whose server has no public address.
func (s *service) poll(c context.Context) {
	now := platform.Now()
	b, err := s.a.DB.One("SELECT * FROM bots WHERE mode='poll' AND next_at<=? ORDER BY next_at LIMIT 1", now)
	if err != nil || b == nil {
		return
	}
	if n, err := s.a.DB.Changed("UPDATE bots SET next_at=? WHERE hook=? AND next_at=?", now+60, b.S("hook"), b.I("next_at")); err != nil || n == 0 {
		return // another loop has it
	}
	var us []update
	err = s.call(c, s.a.Open(b.S("token")), "getUpdates", Row{"offset": b.I("last_update") + 1, "timeout": 0, "limit": 50, "allowed_updates": []string{"message", "callback_query"}}, &us)
	next, text := now+2, ""
	if err != nil {
		next, text = now+60, err.Error()
	}
	for _, u := range us {
		s.handle(c, b, u)
	}
	_, _ = s.a.DB.Run("UPDATE bots SET next_at=?,error=? WHERE hook=?", next, text, b.S("hook"))
}

// handle answers one update. Everything that does not come from the linked chat is ignored.
func (s *service) handle(c context.Context, b Row, u update) {
	// each update counts once, also when Telegram sends it again
	if n, err := s.a.DB.Changed("UPDATE bots SET last_update=? WHERE hook=? AND last_update<?", u.ID, b.S("hook"), u.ID); err != nil || n == 0 {
		return
	}
	b, err := s.a.DB.One("SELECT * FROM bots WHERE hook=?", b.S("hook"))
	if err != nil || b == nil {
		return
	}
	p, err := s.person(s.a.DB, b.I("workspace_id"), b.I("user_id"))
	if err != nil || p == nil {
		return
	}
	token := s.a.Open(b.S("token"))
	if m := u.Message; m != nil {
		text := strings.TrimSpace(m.Text)
		if m.Chat.Type != "private" || m.From.Bot || text == "" {
			return
		}
		if b.I("chat") == 0 || m.Chat.ID != b.I("chat") || m.From.ID != b.I("sender") {
			s.link(c, p, b, token, text, m.Chat.ID, m.From.ID, m.From.First)
			return
		}
		a, err := s.hear(c, p, strings.TrimPrefix(text, "/"), "telegram")
		if err != nil {
			a = answer{Text: "That did not work. Please try again."}
			var ue platform.UserError
			if errors.As(err, &ue) {
				a.Text = ue.Error()
			}
		}
		s.send(p, a)
		return
	}
	if q := u.Press; q != nil && q.Message != nil && b.I("chat") != 0 && q.Message.Chat.ID == b.I("chat") && q.From.ID == b.I("sender") {
		out := s.press(p, q.Data)
		_ = s.call(c, token, "answerCallbackQuery", Row{"callback_query_id": q.ID, "text": platform.Trunc(180, out.Text)}, nil)
		_ = s.call(c, token, "editMessageReplyMarkup", Row{"chat_id": b.I("chat"), "message_id": q.Message.ID, "reply_markup": Row{"inline_keyboard": [][]Row{}}}, nil)
		_ = s.tell(p, out, "telegram")
		s.send(p, out)
	}
}

func (s *service) link(c context.Context, p *person, b Row, token, text string, chat, sender int64, name string) {
	code := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(text, "/start")))
	if len(code) != 10 || b.S("code") == "" || b.I("code_until") < platform.Now() || b.I("tries") >= 8 {
		return
	}
	n, err := s.a.DB.Changed("UPDATE bots SET chat=?,sender=?,chat_name=?,code='',code_until=0 WHERE hook=? AND code=? AND tries<8", chat, sender, cal.Clean(name, 60), b.S("hook"), platform.Hash(code))
	if err != nil {
		return
	}
	if n == 0 {
		_, _ = s.a.DB.Run("UPDATE bots SET tries=tries+1 WHERE hook=?", b.S("hook"))
		return
	}
	s.a.Notify(p.uid, "Telegram is connected to your calendar", "/app/connect")
	_ = s.call(c, token, "sendMessage", Row{"chat_id": chat, "text": "Connected. " + helpText + "\n\nTry: Lunch with Ana Thursday 12:30 for an hour"}, nil)
}

// press carries out a button of the chat.
func (s *service) press(p *person, data string) answer {
	f := strings.Split(data, ":")
	if len(f) != 3 {
		return answer{Text: "This button is unknown."}
	}
	id, _ := strconv.ParseInt(f[1], 10, 64)
	n, _ := strconv.Atoi(f[2])
	var ch Row
	var err error
	text := ""
	switch f[0] {
	case "c":
		if ch, err = s.confirm(p, id, n); err == nil {
			return answer{Text: "Saved: " + s.headline(ch) + ".", Change: id}
		}
	case "u":
		if ch, err = s.undo(p, id); err == nil {
			text = "Taken back: " + s.headline(ch) + "."
		}
	case "x":
		if err = s.drop(p, id); err == nil {
			text = "Nothing was changed."
		}
	default:
		return answer{Text: "This button is unknown."}
	}
	if err != nil {
		text = "That did not work. Please try again."
		var ue platform.UserError
		if errors.As(err, &ue) {
			text = ue.Error()
		} else if !errors.Is(err, platform.ErrNotFound) {
			slog.Warn("a button of the chat failed", "change", id)
		}
	}
	return answer{Text: text}
}

func (x side) text() string {
	out := x.Title
	for _, v := range []string{x.When, x.Place, x.Rule, x.More} {
		if v != "" {
			out += "\n  " + v
		}
	}
	return out
}

// send writes an answer into the linked chat, with buttons for a card.
func (s *service) send(p *person, a answer) {
	b, err := s.a.DB.One("SELECT * FROM bots WHERE workspace_id=? AND user_id=? AND chat<>0", p.ws, p.uid)
	if err != nil || b == nil {
		return
	}
	t := []string{a.Text}
	for _, i := range a.Items {
		l := "• " + i.A
		if i.B != "" {
			l += " – " + i.B
		}
		t = append(t, l)
	}
	keys := [][]Row{}
	button := func(text, data string) {
		keys = append(keys, []Row{{"text": platform.Trunc(60, text), "callback_data": data}})
	}
	if a.Change > 0 {
		if ch, err := s.change(s.a.DB, p, a.Change); err == nil {
			cs := choices(ch)
			for n, x := range cs {
				if ch.S("state") != "open" {
					break
				}
				t = append(t, "")
				if len(cs) > 1 {
					t = append(t, fmt.Sprintf("%d. %s", n+1, x.Label))
				}
				for _, v := range x.Before {
					t = append(t, "Before: "+v.text())
				}
				for _, v := range x.After {
					t = append(t, "After: "+v.text())
				}
				if len(x.After) == 0 {
					t = append(t, "After: removed")
				}
				for _, v := range append(x.Notes, x.Clash...) {
					t = append(t, "! "+v)
				}
				l := "Save"
				if len(cs) > 1 {
					l = fmt.Sprintf("%d. %s", n+1, x.Label)
				}
				button(l, fmt.Sprintf("c:%d:%d", a.Change, n))
			}
			switch ch.S("state") {
			case "open":
				button("No, leave it", fmt.Sprintf("x:%d:0", a.Change))
			case "done":
				button("Undo", fmt.Sprintf("u:%d:0", a.Change))
			}
		}
	}
	m := Row{"chat_id": b.I("chat"), "text": platform.Trunc(4000, strings.Join(t, "\n")), "disable_web_page_preview": true}
	if len(keys) > 0 {
		m["reply_markup"] = Row{"inline_keyboard": keys}
	}
	text := ""
	if err := s.call(context.Background(), s.a.Open(b.S("token")), "sendMessage", m, nil); err != nil {
		text = err.Error()
	}
	if text != b.S("error") {
		_, _ = s.a.DB.Run("UPDATE bots SET error=? WHERE hook=?", text, b.S("hook"))
	}
}

// remind sends due reminders and the plan of the day.
func (s *service) remind(c context.Context) {
	ws, err := s.a.DB.All("SELECT workspace_id,user_id FROM prefs")
	if err != nil {
		return
	}
	for _, w := range ws {
		if c.Err() != nil {
			return
		}
		if p, err := s.person(s.a.DB, w.I("workspace_id"), w.I("user_id")); err == nil && p != nil {
			s.remindOne(p)
		}
	}
}

func (s *service) once(p *person, what string) bool {
	n, err := s.a.DB.Changed("INSERT OR IGNORE INTO sent(workspace_id,user_id,what,at) VALUES(?,?,?,?)", p.ws, p.uid, what, p.now.Unix())
	return err == nil && n > 0
}

func (s *service) remindOne(p *person) {
	os, err := s.occs(s.a.DB, p, p.now, p.now.AddDate(0, 0, 8))
	if err != nil {
		return
	}
	for _, o := range os {
		m := o.Event.Remind
		if m == -1 && o.Days == 0 {
			m = int(p.prefs.I("remind"))
		}
		if m < 0 || !o.Start.After(p.now) {
			continue
		}
		due := o.Start.Add(-time.Duration(m+o.Event.Travel) * time.Minute)
		if due.After(p.now) || !s.once(p, fmt.Sprintf("r:%d:%d", o.Event.ID, o.Start.Unix())) {
			continue
		}
		t := o.Title + ", " + p.when(o)
		if o.Place != "" {
			t += ", " + o.Place
		}
		if o.Event.Travel > 0 {
			t = "Leave by " + p.local(o.Start.Add(-time.Duration(o.Event.Travel)*time.Minute)).Format("15:04") + ": " + t
		}
		s.a.Notify(p.uid, t, fmt.Sprintf("/app/entries/%d?at=%s", o.Event.ID, o.Key))
		s.send(p, answer{Text: t})
	}
	b, err := clockValue(p.prefs.S("brief"), -1)
	if err != nil || b < 0 {
		return
	}
	d, l := p.today(), p.local(p.now)
	if m := l.Hour()*60 + l.Minute(); m < b || m > b+180 || !s.once(p, "b:"+d.Format("2006-01-02")) {
		return
	}
	list, err := s.occs(s.a.DB, p, cal.Midnight(d, p.zones()), cal.Midnight(d.AddDate(0, 0, 1), p.zones()))
	if err != nil {
		return
	}
	a := answer{Text: "Your " + d.Format("Monday, 2 January") + ": nothing is planned."}
	if len(list) > 0 {
		a.Text = "Your " + d.Format("Monday, 2 January") + ":"
	}
	lines := []string{a.Text}
	for _, o := range list {
		a.Items = append(a.Items, p.item(o))
		lines = append(lines, "- "+o.Title+", "+p.when(o))
	}
	if s.a.DB.Int("SELECT chat FROM bots WHERE workspace_id=? AND user_id=?", p.ws, p.uid) != 0 {
		s.send(p, a)
		return
	}
	s.a.MailPrivate(p.Email, "Your "+d.Format("Monday, 2 January"), strings.Join(lines, "\n")+"\n")
}

// outside calls go to the address in the server configuration, never to one from a user
func telegramClient() *http.Client { return agent.Client(true, 15*time.Second) }
