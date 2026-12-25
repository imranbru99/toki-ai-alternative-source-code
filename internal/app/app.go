package app

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/toki-ai-alternative-source-code/internal/agent"
	"github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

// A rev names one version of an entry. It is random, so undoing a change can bring back the
// old number, and a card that was made for another version never fits by accident.
const schema = `
CREATE TABLE IF NOT EXISTS entries(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, uid TEXT NOT NULL, rev INTEGER NOT NULL, data TEXT NOT NULL, title TEXT NOT NULL, lo INTEGER NOT NULL, hi INTEGER NOT NULL, gone INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS ix_entries_uid ON entries(workspace_id,user_id,uid);
CREATE INDEX IF NOT EXISTS ix_entries_time ON entries(workspace_id,user_id,gone,hi);
CREATE TABLE IF NOT EXISTS changes(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, kind TEXT NOT NULL, words TEXT NOT NULL, via TEXT NOT NULL, state TEXT NOT NULL, choices TEXT NOT NULL, picked INTEGER NOT NULL DEFAULT 0, applied TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, decided_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_changes ON changes(workspace_id,user_id,id);
CREATE TABLE IF NOT EXISTS talk(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, mine INTEGER NOT NULL, text TEXT NOT NULL, items TEXT NOT NULL DEFAULT '', change_id INTEGER NOT NULL DEFAULT 0, via TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_talk ON talk(workspace_id,user_id,id);
CREATE TABLE IF NOT EXISTS prefs(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, hours TEXT NOT NULL DEFAULT '[[0,0],[540,1020],[540,1020],[540,1020],[540,1020],[540,1020],[0,0]]', nobefore INTEGER NOT NULL DEFAULT 0, noafter INTEGER NOT NULL DEFAULT 1440, lunch_from INTEGER NOT NULL DEFAULT 0, lunch_to INTEGER NOT NULL DEFAULT 0, buffer INTEGER NOT NULL DEFAULT 0, usual INTEGER NOT NULL DEFAULT 60, remind INTEGER NOT NULL DEFAULT 10, share TEXT NOT NULL DEFAULT 'busy', brief TEXT NOT NULL DEFAULT '', feed_hash TEXT NOT NULL DEFAULT '', feed_mode TEXT NOT NULL DEFAULT 'full', feed_at INTEGER NOT NULL DEFAULT 0, last_entry INTEGER NOT NULL DEFAULT 0, last_key TEXT NOT NULL DEFAULT '', PRIMARY KEY(workspace_id,user_id));
CREATE INDEX IF NOT EXISTS ix_prefs_feed ON prefs(feed_hash);
CREATE TABLE IF NOT EXISTS trips(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, city TEXT NOT NULL, zone TEXT NOT NULL, first TEXT NOT NULL, last TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS ix_trips ON trips(workspace_id,user_id);
CREATE TABLE IF NOT EXISTS sent(workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL, what TEXT NOT NULL, at INTEGER NOT NULL, PRIMARY KEY(workspace_id,user_id,what));
CREATE TABLE IF NOT EXISTS pages(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, slug TEXT NOT NULL UNIQUE, title TEXT NOT NULL, about TEXT NOT NULL DEFAULT '', place TEXT NOT NULL DEFAULT '', lengths TEXT NOT NULL, before INTEGER NOT NULL DEFAULT 0, after INTEGER NOT NULL DEFAULT 0, notice INTEGER NOT NULL DEFAULT 4, ahead INTEGER NOT NULL DEFAULT 30, per_day INTEGER NOT NULL DEFAULT 0, step INTEGER NOT NULL DEFAULT 30, active INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_pages ON pages(workspace_id,user_id);
CREATE TABLE IF NOT EXISTS bookings(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, page_id INTEGER NOT NULL, entry_id INTEGER NOT NULL, title TEXT NOT NULL, start INTEGER NOT NULL, minutes INTEGER NOT NULL, name TEXT NOT NULL, email TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', zone TEXT NOT NULL, token TEXT NOT NULL UNIQUE, state TEXT NOT NULL DEFAULT 'booked', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_bookings ON bookings(workspace_id,user_id,start);
CREATE INDEX IF NOT EXISTS ix_bookings_entry ON bookings(entry_id);
CREATE TABLE IF NOT EXISTS polls(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, token TEXT NOT NULL UNIQUE, title TEXT NOT NULL, about TEXT NOT NULL DEFAULT '', place TEXT NOT NULL DEFAULT '', minutes INTEGER NOT NULL, hide INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', chosen INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_polls ON polls(workspace_id,user_id);
CREATE TABLE IF NOT EXISTS poll_times(id INTEGER PRIMARY KEY AUTOINCREMENT, poll_id INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE, start INTEGER NOT NULL, UNIQUE(poll_id,start));
CREATE TABLE IF NOT EXISTS poll_people(id INTEGER PRIMARY KEY AUTOINCREMENT, poll_id INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE, name TEXT NOT NULL, token TEXT NOT NULL UNIQUE, votes TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_poll_people ON poll_people(poll_id);
CREATE TABLE IF NOT EXISTS mykeys(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, name TEXT NOT NULL, prefix TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, scope TEXT NOT NULL, last_seen INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS bots(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, token TEXT NOT NULL, name TEXT NOT NULL, mode TEXT NOT NULL, hook TEXT NOT NULL UNIQUE, secret TEXT NOT NULL, chat INTEGER NOT NULL DEFAULT 0, sender INTEGER NOT NULL DEFAULT 0, chat_name TEXT NOT NULL DEFAULT '', code TEXT NOT NULL DEFAULT '', code_until INTEGER NOT NULL DEFAULT 0, tries INTEGER NOT NULL DEFAULT 0, last_update INTEGER NOT NULL DEFAULT 0, next_at INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '', PRIMARY KEY(workspace_id,user_id));
`

type service struct {
	a        *platform.App
	mu       sync.Mutex // one writer of calendars at a time
	telegram string
	http     *http.Client
	now      func() time.Time
}

func newService(a *platform.App) *service {
	s := &service{a: a, telegram: strings.TrimRight(os.Getenv("TELEGRAM_API_URL"), "/"), http: telegramClient(), now: time.Now}
	if s.telegram == "" {
		s.telegram = "https://api.telegram.org"
	}
	return s
}

// Setup registers modules, pages and background work.
func Setup(bg context.Context, a *platform.App) error {
	s := newService(a)
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	s.talkRoutes()
	s.calendarRoutes()
	s.peopleRoutes()
	s.pageRoutes()
	s.pollRoutes()
	s.settingRoutes()
	s.botRoutes()
	s.apiRoutes()
	a.Dashboard = s.today
	a.Starter = s.starter
	a.Every(bg, 20*time.Second, s.remind)
	for range 3 {
		a.Every(bg, 2*time.Second, s.poll)
	}
	a.Every(bg, time.Hour, func(context.Context) {
		n := platform.Now()
		_, _ = a.DB.Run("DELETE FROM entries WHERE gone=1 AND updated_at<?", n-90*86400)
		_, _ = a.DB.Run("DELETE FROM changes WHERE created_at<?", n-90*86400)
		_, _ = a.DB.Run("DELETE FROM talk WHERE created_at<?", n-90*86400)
		_, _ = a.DB.Run("DELETE FROM sent WHERE at<?", n-30*86400)
	})
	return nil
}

func (s *service) modules() []*platform.Resource {
	day := func(v string) bool { _, err := time.Parse("2006-01-02", v); return err == nil }
	return []*platform.Resource{
		{Key: "kinds", Title: "Usual meetings", Singular: "usual meeting", Order: "word", Desc: "What a word means here. When somebody writes “standup tomorrow at 9:15”, the length, place and travel come from this list.", Fields: []platform.Field{
			{Name: "word", Label: "Word in the title", Type: "text", Required: true, List: true, Help: "For example standup or dentist."},
			{Name: "minutes", Label: "Length in minutes", Type: "number", Required: true, Default: "30", List: true},
			{Name: "place", Label: "Usual place", Type: "text", List: true},
			{Name: "travel", Label: "Travel each way, in minutes", Type: "number", Default: "0", List: true},
		}, Check: func(_ *ctx, r Row) error {
			if n := r.I("minutes"); n < 1 || n > 1440 {
				return platform.UserError("The length must be between 1 and 1440 minutes.")
			}
			if n := r.I("travel"); n < 0 || n > 600 {
				return platform.UserError("Travel must be between 0 and 600 minutes.")
			}
			return nil
		}},
		{Key: "holidays", Title: "Days off", Singular: "day off", Order: "day", Desc: "Days on which nobody works. Free time and booking pages leave them out for everyone in the workspace.", Write: "manager", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "day", Label: "First day", Type: "date", Required: true, List: true},
			{Name: "until", Label: "Last day", Type: "date", List: true, Help: "Leave empty for one day."},
		}, Check: func(_ *ctx, r Row) error {
			if !day(r.S("day")) || r.S("until") != "" && (!day(r.S("until")) || r.S("until") < r.S("day")) {
				return platform.UserError("The last day must not be before the first one.")
			}
			return nil
		}},
	}
}

func (s *service) model(ws Row) agent.Model {
	t := 0.0
	if ws.S("llm_base") != "" && ws.S("llm_model") != "" {
		return agent.Model{Base: ws.S("llm_base"), Name: ws.S("llm_model"), Key: s.a.Open(ws.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet, Temperature: &t, MaxTokens: 300}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true, Temperature: &t, MaxTokens: 300}
}

type query interface {
	Query(string, ...any) (*sql.Rows, error)
	Exec(string, ...any) (sql.Result, error)
}

// rows runs a query inside or outside of a transaction.
func rows(q query, text string, args ...any) ([]Row, error) {
	rs, err := q.Query(text, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rs.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				r[c] = string(b)
			} else {
				r[c] = vals[i]
			}
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

func one(q query, text string, args ...any) (Row, error) {
	rs, err := rows(q, text, args...)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

// write runs fn in a transaction that no other writer of calendars shares.
func (s *service) write(fn func(q query) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.a.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *service) starter(ws, owner int64) error {
	for _, r := range [][2]any{{"standup", 15}, {"1:1", 30}, {"lunch", 60}, {"interview", 45}, {"dentist", 45}} {
		if _, err := s.a.DB.Insert("kinds", Row{"workspace_id": ws, "word": r[0], "minutes": r[1], "place": "", "travel": 0, "created_at": platform.Now(), "updated_at": platform.Now()}); err != nil {
			return err
		}
	}
	_ = owner
	return nil
}
