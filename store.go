package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS messages (
	n       INTEGER PRIMARY KEY,
	chat    TEXT NOT NULL,
	id      TEXT NOT NULL,
	sender  TEXT NOT NULL,
	name    TEXT NOT NULL,
	from_me INTEGER NOT NULL,
	ts      INTEGER NOT NULL,
	text    TEXT NOT NULL,
	UNIQUE (chat, id)
);
CREATE INDEX IF NOT EXISTS messages_chat_ts ON messages (chat, ts, from_me);
CREATE VIRTUAL TABLE IF NOT EXISTS messages_fts USING fts5(
	text, content='messages', content_rowid='n', tokenize='unicode61 remove_diacritics 2'
);
CREATE TRIGGER IF NOT EXISTS messages_ai AFTER INSERT ON messages BEGIN
	INSERT INTO messages_fts (rowid, text) VALUES (new.n, new.text);
END;
CREATE TRIGGER IF NOT EXISTS messages_au AFTER UPDATE OF text ON messages BEGIN
	INSERT INTO messages_fts (messages_fts, rowid, text) VALUES ('delete', old.n, old.text);
	INSERT INTO messages_fts (rowid, text) VALUES (new.n, new.text);
END;
CREATE TABLE IF NOT EXISTS files (
	n       INTEGER PRIMARY KEY AUTOINCREMENT,
	chat    TEXT NOT NULL,
	id      TEXT NOT NULL,
	kind    TEXT NOT NULL,
	name    TEXT NOT NULL,
	from_me INTEGER NOT NULL,
	ts      INTEGER NOT NULL,
	ref     BLOB NOT NULL,
	saved   INTEGER NOT NULL DEFAULT 0,
	size    INTEGER NOT NULL DEFAULT 0,
	tries   INTEGER NOT NULL DEFAULT 0,
	seen    INTEGER NOT NULL DEFAULT 0,
	text    TEXT NOT NULL DEFAULT '',
	UNIQUE (chat, id)
);
CREATE TABLE IF NOT EXISTS groups (chat TEXT PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS drafts (
	id      TEXT PRIMARY KEY,
	chat    TEXT NOT NULL,
	text    TEXT NOT NULL,
	state   TEXT NOT NULL DEFAULT 'pending',
	created INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
	hash      TEXT PRIMARY KEY,
	kind      TEXT NOT NULL,
	client    TEXT NOT NULL,
	redirect  TEXT NOT NULL,
	challenge TEXT NOT NULL,
	expires   INTEGER NOT NULL
);`

type messageStore struct {
	db  *sql.DB
	dir string
}

type message struct {
	Chat, ID, Sender, Name, Text string
	FromMe                       bool
	ts, file                     int64
}

func openDB(dir, file string) (*sql.DB, error) {
	return sql.Open(sqliteDriver, "file:"+filepath.Join(dir, file)+"?"+sqliteOptions)
}

func openStore(dir string) (*messageStore, error) {
	db, err := openDB(dir, "messages.db")
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(schema)
	return &messageStore{db, dir}, err
}

func (s *messageStore) addMessage(ctx context.Context, m message) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO messages (chat, id, sender, name, from_me, ts, text)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, m.Chat, m.ID, m.Sender, m.Name, m.FromMe, m.ts, m.Text)
	return err
}

// editMessage only touches a message written by sender: any group member can
// emit an edit event that names somebody else's message.
func (s *messageStore) editMessage(ctx context.Context, chat, id, sender, text string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET text = ? WHERE chat = ? AND id = ? AND sender = ?`, text, chat, id, sender)
	return err
}

func (s *messageStore) setGroupName(ctx context.Context, chat, name string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO groups VALUES (?, ?)
		ON CONFLICT (chat) DO UPDATE SET name = excluded.name`, chat, name)
	return err
}

func (s *messageStore) groupNames(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT chat, name FROM groups`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var chat, name string
		if err := rows.Scan(&chat, &name); err != nil {
			return nil, err
		}
		names[chat] = name
	}
	return names, rows.Err()
}

func (s *messageStore) count(ctx context.Context) (messages, chats int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*), count(DISTINCT chat) FROM messages`).Scan(&messages, &chats)
	return
}

type chat struct {
	Chat    string `json:"chat"`
	Name    string `json:"name,omitempty"`
	Time    string `json:"last_time"`
	FromMe  bool   `json:"last_from_me"`
	Preview string `json:"last_text"`
	CanSend bool   `json:"can_draft"`
}

func (s *messageStore) chats(ctx context.Context) ([]chat, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.chat, m.ts, m.from_me, substr(m.text, 1, 100), g.written
		FROM (SELECT chat, max(from_me) AS written FROM messages GROUP BY chat) g
		JOIN messages m ON m.n = (SELECT n FROM messages WHERE chat = g.chat ORDER BY ts DESC, n DESC LIMIT 1)
		ORDER BY m.ts DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []chat
	for rows.Next() {
		var c chat
		var ts int64
		if err := rows.Scan(&c.Chat, &ts, &c.FromMe, &c.Preview, &c.CanSend); err != nil {
			return nil, err
		}
		c.Time = formatTime(ts)
		out = append(out, c)
	}
	return out, rows.Err()
}

// hasWrittenTo reports whether the owner has sent at least one message to chat.
func (s *messageStore) hasWrittenTo(ctx context.Context, chat string) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM messages WHERE chat = ? AND from_me)`, chat).Scan(&ok)
	return
}

func (s *messageStore) seenInOtherChat(ctx context.Context, chat, fragment string) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM messages
		WHERE chat <> ?1 AND NOT from_me AND instr(lower(text), lower(?2)) > 0)
		OR EXISTS (SELECT 1 FROM files WHERE chat <> ?1 AND NOT from_me AND instr(lower(text), lower(?2)) > 0)`, chat, fragment).Scan(&ok)
	return
}

// messages returns the newest matches in chronological order. Empty filters match everything.
func (s *messageStore) messages(ctx context.Context, chat, query string, since int64, limit, offset int) ([]message, error) {
	q := `SELECT chat, sender, name, from_me, ts, text, coalesce((SELECT n FROM files f WHERE f.chat = messages.chat AND f.id = messages.id), 0)
		FROM messages WHERE ts >= ?`
	args := []any{since}
	if chat != "" {
		q += ` AND chat = ?`
		args = append(args, chat)
	}
	if query != "" {
		q += ` AND n IN (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?)`
		args = append(args, ftsQuery(query))
	}
	rows, err := s.db.QueryContext(ctx, `SELECT * FROM (`+q+` ORDER BY ts DESC, n DESC LIMIT ? OFFSET ?) ORDER BY ts`, append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []message{}
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.Chat, &m.Sender, &m.Name, &m.FromMe, &m.ts, &m.Text, &m.file); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ftsQuery quotes every word so user input is never parsed as FTS5 syntax.
func ftsQuery(q string) string {
	words := strings.Fields(q)
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"*`
	}
	return strings.Join(words, " ")
}

func formatTime(ts int64) string { return time.Unix(ts, 0).UTC().Format(time.RFC3339) }
