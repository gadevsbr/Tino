package chat

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types/events"
	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

type Conversation struct {
	JID, Name, LastMessage string
	LastAt                 time.Time
	Unread                 int
}

type Message struct {
	ID, ChatJID, SenderJID, Text             string
	MediaType, MimeType, FileName, MediaPath string
	Timestamp                                time.Time
	FromMe                                   bool
}

func Open(path string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS chat_messages (
		id TEXT PRIMARY KEY, chat_jid TEXT NOT NULL, sender_jid TEXT NOT NULL,
		body TEXT NOT NULL, timestamp INTEGER NOT NULL, from_me INTEGER NOT NULL,
		media_type TEXT NOT NULL DEFAULT '', mime_type TEXT NOT NULL DEFAULT '',
		file_name TEXT NOT NULL DEFAULT '', media_path TEXT NOT NULL DEFAULT '');
		CREATE INDEX IF NOT EXISTS idx_chat_messages_chat_time ON chat_messages(chat_jid, timestamp);
		CREATE TABLE IF NOT EXISTS chats (
		jid TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '', last_message TEXT NOT NULL DEFAULT '',
		last_at INTEGER NOT NULL DEFAULT 0, unread INTEGER NOT NULL DEFAULT 0);`)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("criar histórico local: %w", err)
	}
	_, _ = db.Exec(`ALTER TABLE chat_messages ADD COLUMN account_id TEXT NOT NULL DEFAULT 'operacao'`)
	_, _ = db.Exec(`ALTER TABLE chats ADD COLUMN account_id TEXT NOT NULL DEFAULT 'operacao'`)
	var chatsSQL string
	_ = db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='chats'`).Scan(&chatsSQL)
	if chatsSQL != "" && !strings.Contains(chatsSQL, "PRIMARY KEY (account_id") {
		_, _ = db.Exec(`CREATE TABLE chats_new (account_id TEXT NOT NULL DEFAULT 'operacao', jid TEXT NOT NULL, name TEXT NOT NULL DEFAULT '', last_message TEXT NOT NULL DEFAULT '', last_at INTEGER NOT NULL DEFAULT 0, unread INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (account_id, jid));
			INSERT OR IGNORE INTO chats_new(account_id,jid,name,last_message,last_at,unread) SELECT account_id,jid,name,last_message,last_at,unread FROM chats;
			DROP TABLE chats; ALTER TABLE chats_new RENAME TO chats;`)
	}
	for _, migration := range []string{
		`ALTER TABLE chat_messages ADD COLUMN media_type TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE chat_messages ADD COLUMN mime_type TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE chat_messages ADD COLUMN file_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE chat_messages ADD COLUMN media_path TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = db.Exec(migration)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) SaveEvent(ctx context.Context, evt *events.Message, unread bool) error {
	return s.SaveEventAccount(ctx, "operacao", evt, unread)
}

func (s *Store) SaveEventAccount(ctx context.Context, accountID string, evt *events.Message, unread bool) error {
	if evt == nil || evt.Info.ID == "" {
		return nil
	}
	if !IsPrivateChat(evt.Info.Chat.String()) {
		return nil
	}
	text := ExtractText(evt)
	mediaType, mimeType, fileName := MediaMetadata(evt)
	if text == "" && mediaType == "" {
		return nil
	}
	if text == "" {
		text = mediaLabel(mediaType, fileName)
	}
	name := strings.TrimSpace(evt.Info.PushName)
	if name == "" {
		name = evt.Info.Chat.User
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO chat_messages(id,chat_jid,sender_jid,body,timestamp,from_me,media_type,mime_type,file_name,account_id) VALUES(?,?,?,?,?,?,?,?,?,?)`, accountID+":"+string(evt.Info.ID), evt.Info.Chat.String(), evt.Info.Sender.String(), text, evt.Info.Timestamp.Unix(), evt.Info.IsFromMe, mediaType, mimeType, fileName, accountID)
	if err != nil {
		return err
	}
	inserted, _ := res.RowsAffected()
	inc := 0
	if unread && !evt.Info.IsFromMe && inserted > 0 {
		inc = 1
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO chats(account_id,jid,name,last_message,last_at,unread) VALUES(?,?,?,?,?,?)
		ON CONFLICT(account_id,jid) DO UPDATE SET name=CASE WHEN excluded.name<>'' THEN excluded.name ELSE chats.name END,
		last_message=CASE WHEN excluded.last_at>=chats.last_at THEN excluded.last_message ELSE chats.last_message END,
		last_at=MAX(chats.last_at,excluded.last_at), unread=chats.unread+?`, accountID, evt.Info.Chat.String(), name, text, evt.Info.Timestamp.Unix(), inc, inc)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Conversations(ctx context.Context, search string) ([]Conversation, error) {
	return s.ConversationsAccount(ctx, "operacao", search)
}

func (s *Store) ConversationsAccount(ctx context.Context, accountID, search string) ([]Conversation, error) {
	pattern := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	rows, err := s.db.QueryContext(ctx, `SELECT jid,name,last_message,last_at,unread FROM chats WHERE account_id=? AND (jid LIKE '%@s.whatsapp.net' OR jid LIKE '%@lid') AND (lower(name) LIKE ? OR lower(jid) LIKE ? OR lower(last_message) LIKE ?) ORDER BY last_at DESC`, accountID, pattern, pattern, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Conversation
	for rows.Next() {
		var c Conversation
		var ts int64
		if err := rows.Scan(&c.JID, &c.Name, &c.LastMessage, &ts, &c.Unread); err != nil {
			return nil, err
		}
		c.LastAt = time.Unix(ts, 0)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Messages(ctx context.Context, jid string, limit int) ([]Message, error) {
	return s.MessagesAccount(ctx, "operacao", jid, limit)
}

func (s *Store) MessagesAccount(ctx context.Context, accountID, jid string, limit int) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,chat_jid,sender_jid,body,timestamp,from_me,media_type,mime_type,file_name,media_path FROM (SELECT id,chat_jid,sender_jid,body,timestamp,from_me,media_type,mime_type,file_name,media_path FROM chat_messages WHERE chat_jid=? AND account_id=? ORDER BY timestamp DESC LIMIT ?) ORDER BY timestamp`, jid, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		var ts int64
		if err := rows.Scan(&m.ID, &m.ChatJID, &m.SenderJID, &m.Text, &ts, &m.FromMe, &m.MediaType, &m.MimeType, &m.FileName, &m.MediaPath); err != nil {
			return nil, err
		}
		m.Timestamp = time.Unix(ts, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) MarkRead(ctx context.Context, jid string) error {
	return s.MarkReadAccount(ctx, "operacao", jid)
}

func (s *Store) MarkReadAccount(ctx context.Context, accountID, jid string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE chats SET unread=0 WHERE account_id=? AND jid=?`, accountID, jid)
	return err
}

func (s *Store) SaveMediaPath(ctx context.Context, id, path string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE chat_messages SET media_path=? WHERE id=?`, path, id)
	return err
}

func (s *Store) MediaPath(ctx context.Context, id string) (string, error) {
	var path string
	err := s.db.QueryRowContext(ctx, `SELECT media_path FROM chat_messages WHERE id=?`, id).Scan(&path)
	return path, err
}

// MarkUnread keeps a conversation visible in the human-attendance queue.
// It never decrements an existing counter and creates a single unread marker
// when the chat had already been opened by an operator.
func (s *Store) MarkUnread(ctx context.Context, jid string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE chats SET unread=MAX(unread,1) WHERE jid=?`, jid)
	return err
}

func (s *Store) UpdateName(ctx context.Context, jid, name string) error {
	return s.UpdateNameAccount(ctx, "operacao", jid, name)
}
func (s *Store) UpdateNameAccount(ctx context.Context, account, jid, name string) error {
	name = strings.TrimSpace(name)
	if jid == "" || name == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE chats SET name=? WHERE jid=? AND account_id=?`, name, jid, account)
	return err
}

func IsPrivateChat(jid string) bool {
	jid = strings.ToLower(strings.TrimSpace(jid))
	return strings.HasSuffix(jid, "@s.whatsapp.net") || strings.HasSuffix(jid, "@lid")
}

func ExtractText(evt *events.Message) string {
	if evt == nil || evt.Message == nil {
		return ""
	}
	if v := evt.Message.GetConversation(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetExtendedTextMessage().GetText(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetImageMessage().GetCaption(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetVideoMessage().GetCaption(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetDocumentMessage().GetCaption(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetButtonsResponseMessage().GetSelectedDisplayText(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetTemplateButtonReplyMessage().GetSelectedDisplayText(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetListResponseMessage().GetSingleSelectReply().GetSelectedRowID(); v != "" {
		return strings.TrimSpace(v)
	}
	if v := evt.Message.GetProductMessage().GetProduct().GetTitle(); v != "" {
		return strings.TrimSpace(v)
	}
	return ""
}

func MediaMetadata(evt *events.Message) (kind, mime, name string) {
	if evt == nil || evt.Message == nil {
		return "", "", ""
	}
	if m := evt.Message.GetImageMessage(); m != nil {
		return "image", m.GetMimetype(), "imagem"
	}
	if m := evt.Message.GetVideoMessage(); m != nil {
		return "video", m.GetMimetype(), "video"
	}
	if m := evt.Message.GetAudioMessage(); m != nil {
		return "audio", m.GetMimetype(), "audio"
	}
	if m := evt.Message.GetDocumentMessage(); m != nil {
		return "document", m.GetMimetype(), m.GetFileName()
	}
	if m := evt.Message.GetStickerMessage(); m != nil {
		return "sticker", m.GetMimetype(), "figurinha"
	}
	return "", "", ""
}

func mediaLabel(kind, name string) string {
	switch kind {
	case "image":
		return "📷 Imagem"
	case "video":
		return "🎥 Vídeo"
	case "audio":
		return "🎤 Áudio"
	case "sticker":
		return "Figurinha"
	case "document":
		if strings.TrimSpace(name) != "" {
			return "📎 " + name
		}
		return "📎 Documento"
	default:
		return "[mensagem não textual]"
	}
}

// ProtectionHistory reads metadata only, including conversations older than
// the visible list when they still have pending messages.
type ProtectionRow struct {
	JID            string
	Last, Outgoing int64
	Pending        bool
}

func (s *Store) ProtectionHistory(ctx context.Context, account string, since int64) ([]ProtectionRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.jid,c.last_at,COALESCE((SELECT MAX(m.timestamp) FROM chat_messages m WHERE m.account_id=c.account_id AND m.chat_jid=c.jid AND m.from_me=1 AND m.timestamp>=?),0),c.unread>0 FROM chats c WHERE c.account_id=? AND (c.last_at>=? OR c.unread>0)`, since, account, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ProtectionRow
	for rows.Next() {
		var row ProtectionRow
		if err := rows.Scan(&row.JID, &row.Last, &row.Outgoing, &row.Pending); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// LearningPairs deliberately keeps media and intervening messages in the
// window so unrelated texts cannot be paired across a receipt or attachment.
type LearningPair struct{ ID, Question, Answer string }

func (s *Store) LearningPairs(ctx context.Context, account, jid string, since, until int64) ([]LearningPair, error) {
	if !IsPrivateChat(jid) {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `WITH messages AS (
 SELECT id,body,from_me,media_type,timestamp,
 lag(body) OVER w AS q,lag(timestamp) OVER w AS qt,lag(from_me) OVER w AS prev,lag(media_type) OVER w AS media
 FROM chat_messages WHERE account_id=? AND chat_jid=? AND timestamp BETWEEN ? AND ?
 WINDOW w AS (ORDER BY timestamp,rowid))
 SELECT id,q,body FROM messages WHERE from_me=1 AND prev=0 AND media_type='' AND media='' AND timestamp-qt BETWEEN 0 AND 1800`, account, jid, since, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pairs []LearningPair
	for rows.Next() {
		var p LearningPair
		if err = rows.Scan(&p.ID, &p.Question, &p.Answer); err != nil {
			return nil, err
		}
		p.ID = strings.TrimPrefix(p.ID, account+":")
		pairs = append(pairs, p)
	}
	return pairs, rows.Err()
}
