package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrVersionConflict means a template version did not increase.
var ErrVersionConflict = errors.New("store: template version must increase")

// ErrInUse means a template or sound is still named by a live channel (an admin delete of a template: or a feed).
var ErrInUse = errors.New("store: still in use")

// ErrManaged means an admin write or delete was refused because a sender marked the object (managed_by is set).
var ErrManaged = errors.New("store: managed by a sender")

// By says who writes a catalog object. Sender writes carry the X-Hansho-Managed-By value ("" clears the mark);
// admin writes are refused by the store itself when the row is marked, so a check and a write can never race.
type By struct {
	ManagedBy string
	Admin     bool
}

// ByAdmin is the admin UI as the writer.
var ByAdmin = By{Admin: true}

// mark is the managed_by value a write stores: an admin write always clears it.
func (b By) mark() string {
	if b.Admin {
		return ""
	}
	return b.ManagedBy
}

// write runs one INSERT, UPDATE or DELETE on a row of table (a fixed name) carrying the guard
// "NOT ? OR <table>.managed_by = ”" with b.Admin as its last argument. It reports whether a row changed. An admin
// statement runs in a transaction: when it changes no row, the row is re-read there and ErrManaged is returned if it
// is marked. live is an extra condition (or "") a row must meet to count, e.g. a channel not deleted.
func (s *Store) write(b By, table, live, id, q string, args ...any) (bool, error) {
	if !b.Admin {
		res, err := s.exec(q, args...)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		return n > 0, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(q, args...)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		if err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	var mark string
	err = tx.QueryRow(`SELECT managed_by FROM `+table+` WHERE id = ?`+live, id).Scan(&mark)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if mark != "" {
		return false, ErrManaged
	}
	return false, nil
}

// ClearManagedBy is the take-over: it clears the mark of one object of table (channels, groups, templates or sounds;
// anything else panics). It reports false when the object does not exist, a deleted channel counting as missing.
func (s *Store) ClearManagedBy(table, id string) (bool, error) {
	q := `UPDATE ` + table + ` SET managed_by = '' WHERE id = ?`
	switch table {
	case "channels":
		q += ` AND deleted_at IS NULL`
	case "groups", "templates", "sounds":
	default:
		panic("store: ClearManagedBy: unknown table " + table)
	}
	res, err := s.exec(q, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AdoptManagedBy marks an unmarked object of table with mark (a sender claiming what it reads); a mark already there stays.
// Same tables as ClearManagedBy.
func (s *Store) AdoptManagedBy(table, id, mark string) error {
	q := `UPDATE ` + table + ` SET managed_by = ? WHERE id = ? AND managed_by = ''`
	switch table {
	case "channels":
		q += ` AND deleted_at IS NULL`
	case "groups", "templates", "sounds":
	default:
		panic("store: AdoptManagedBy: unknown table " + table)
	}
	_, err := s.exec(q, mark, id)
	return err
}

const guard = ` WHERE NOT ? OR `
const liveChannel = ` AND deleted_at IS NULL`

// Channel is a sender-defined message channel.
type Channel struct {
	ID           string
	Name         string
	DefaultLevel string
	MaxLevel     string
	Sound        string // sound id, "" = default
	TemplateID   string
	Thread       string
	ActionsJSON  string // JSON array
	Audience     Audience
	DeletedAt    time.Time
	ManagedBy    string
}

const channelCols = `id, name, default_level, max_level, sound, template_id, thread, actions_json, audience_json, deleted_at, managed_by`

func scanChannel(sc interface{ Scan(...any) error }) (Channel, error) {
	var c Channel
	var del sql.NullInt64
	var aud string
	if err := sc.Scan(&c.ID, &c.Name, &c.DefaultLevel, &c.MaxLevel, &c.Sound, &c.TemplateID, &c.Thread, &c.ActionsJSON, &aud, &del, &c.ManagedBy); err != nil {
		return c, err
	}
	c.Audience, c.DeletedAt = decodeAudience(aud), nullTime(del)
	return c, nil
}

// UpsertChannel creates or replaces a channel and undeletes it. ErrManaged when by is the admin and the live channel is
// marked; the mark of a deleted channel does not count, and an admin write clears it.
func (s *Store) UpsertChannel(c Channel, by By) error {
	if c.ActionsJSON == "" {
		c.ActionsJSON = "[]"
	}
	_, err := s.write(by, "channels", liveChannel, c.ID, `INSERT INTO channels(`+channelCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, default_level = excluded.default_level,
		max_level = excluded.max_level, sound = excluded.sound, template_id = excluded.template_id,
		thread = excluded.thread, actions_json = excluded.actions_json, audience_json = excluded.audience_json, deleted_at = NULL,
		managed_by = excluded.managed_by`+guard+`channels.managed_by = '' OR channels.deleted_at IS NOT NULL`,
		c.ID, c.Name, c.DefaultLevel, c.MaxLevel, c.Sound, c.TemplateID, c.Thread, c.ActionsJSON, c.Audience.encode(), by.mark(), by.Admin)
	return err
}

// GetChannel returns a channel, deleted or not (check DeletedAt).
func (s *Store) GetChannel(id string) (Channel, error) {
	c, err := scanChannel(s.queryRow(`SELECT `+channelCols+` FROM channels WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	return c, err
}

// ListChannels returns non-deleted channels ordered by id.
func (s *Store) ListChannels() ([]Channel, error) {
	rows, err := s.query(`SELECT ` + channelCols + ` FROM channels WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteChannel soft-deletes a channel; false if it does not exist or was already deleted. It leaves the mark alone.
// ErrManaged when by is the admin and the channel is marked.
func (s *Store) DeleteChannel(id string, now time.Time, by By) (bool, error) {
	return s.write(by, "channels", liveChannel, id,
		`UPDATE channels SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL AND (NOT ? OR managed_by = '')`, unix(now), id, by.Admin)
}

// Template is a versioned UI template.
type Template struct {
	ID        string
	Version   int
	Body      []byte
	ManagedBy string
}

// PutTemplate stores a template; the version must be greater than the stored one (ErrVersionConflict). ErrManaged
// when by is the admin and the template is marked.
func (s *Store) PutTemplate(id string, version int, body []byte, by By) error {
	changed, err := s.write(by, "templates", "", id, `INSERT INTO templates(id, version, body_json, managed_by) VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET version = excluded.version, body_json = excluded.body_json, managed_by = excluded.managed_by
		WHERE excluded.version > templates.version AND (NOT ? OR templates.managed_by = '')`,
		id, version, string(body), by.mark(), by.Admin)
	if err == nil && !changed {
		return ErrVersionConflict
	}
	return err
}

// GetTemplate returns a template.
func (s *Store) GetTemplate(id string) (Template, error) {
	var t Template
	var body string
	err := s.queryRow(`SELECT id, version, body_json, managed_by FROM templates WHERE id = ?`, id).Scan(&t.ID, &t.Version, &body, &t.ManagedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	t.Body = []byte(body)
	return t, err
}

// DeleteTemplate removes a template; false if it does not exist, ErrInUse while a live channel names it. For the admin
// a feed naming it, through its published template_id or an override, blocks it too. ErrManaged when by is the admin
// and the template is marked.
func (s *Store) DeleteTemplate(id string, by By) (bool, error) {
	if by.Admin {
		return s.deleteUnused("templates", "template_id", id, by,
			` AND NOT EXISTS (SELECT 1 FROM feeds WHERE template_id = ? OR admin_template_id = ?)`, id, id)
	}
	return s.deleteUnused("templates", "template_id", id, by, "")
}

// TemplateUse is a feed that names a template, for the admin's "used by" list; Title is the effective one.
type TemplateUse struct{ ID, ExternalUserID, Title string }

// TemplateUses returns the live channels and the feeds that name the template, in id order: a feed counts when its
// published template_id or its admin override is the template.
func (s *Store) TemplateUses(id string) ([]Channel, []TemplateUse, error) {
	rows, err := s.query(`SELECT `+channelCols+` FROM channels WHERE template_id = ? AND deleted_at IS NULL ORDER BY id`, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var chs []Channel
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, nil, err
		}
		chs = append(chs, c)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	frows, err := s.query(`SELECT f.id, f.external_user_id, `+feedEffectiveTitleSQL+` FROM feeds f
		WHERE f.template_id = ? OR f.admin_template_id = ?
		ORDER BY f.id, f.external_user_id IS NOT NULL, f.external_user_id`, id, id)
	if err != nil {
		return nil, nil, err
	}
	defer frows.Close()
	var feeds []TemplateUse
	for frows.Next() {
		var u TemplateUse
		var user, title sql.NullString
		if err := frows.Scan(&u.ID, &user, &title); err != nil {
			return nil, nil, err
		}
		u.ExternalUserID, u.Title = user.String, title.String
		feeds = append(feeds, u)
	}
	return chs, feeds, frows.Err()
}

// deleteUnused deletes a row of table unless a live channel names it in channelCol, or extra (an AND condition
// with its args, or "") holds it back.
func (s *Store) deleteUnused(table, channelCol, id string, by By, extra string, extraArgs ...any) (bool, error) {
	args := append([]any{id, by.Admin, id}, extraArgs...)
	changed, err := s.write(by, table, "", id, `DELETE FROM `+table+` WHERE id = ? AND (NOT ? OR managed_by = '') AND NOT EXISTS (
		SELECT 1 FROM channels WHERE `+channelCol+` = ? AND deleted_at IS NULL)`+extra, args...)
	if err != nil || changed {
		return changed, err
	}
	var one int
	err = s.queryRow(`SELECT 1 FROM `+table+` WHERE id = ?`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return false, ErrInUse
}

// ListTemplates returns all templates ordered by id.
func (s *Store) ListTemplates() ([]Template, error) {
	rows, err := s.query(`SELECT id, version, body_json, managed_by FROM templates ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Template
	for rows.Next() {
		var t Template
		var body string
		if err := rows.Scan(&t.ID, &t.Version, &body, &t.ManagedBy); err != nil {
			return nil, err
		}
		t.Body = []byte(body)
		out = append(out, t)
	}
	return out, rows.Err()
}

// Sound is an uploaded notification sound.
type Sound struct {
	ID          string
	Filename    string
	ContentType string
	Data        []byte
	SHA256      string
	Size        int
	ManagedBy   string
}

// PutSound stores or replaces a sound. ErrManaged when by is the admin and the sound is marked.
func (s *Store) PutSound(snd Sound, by By) error {
	_, err := s.write(by, "sounds", "", snd.ID, `INSERT INTO sounds(id, filename, content_type, data, sha256, managed_by) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET filename = excluded.filename, content_type = excluded.content_type,
		data = excluded.data, sha256 = excluded.sha256, managed_by = excluded.managed_by`+guard+`sounds.managed_by = ''`,
		snd.ID, snd.Filename, snd.ContentType, snd.Data, snd.SHA256, by.mark(), by.Admin)
	return err
}

// DeleteSound removes a sound; false if it does not exist, ErrInUse while a live channel names it. ErrManaged when by
// is the admin and the sound is marked.
func (s *Store) DeleteSound(id string, by By) (bool, error) {
	return s.deleteUnused("sounds", "sound", id, by, "")
}

// GetSound returns a sound including its bytes.
func (s *Store) GetSound(id string) (Sound, error) {
	var snd Sound
	err := s.queryRow(`SELECT id, filename, content_type, data, sha256, managed_by FROM sounds WHERE id = ?`, id).
		Scan(&snd.ID, &snd.Filename, &snd.ContentType, &snd.Data, &snd.SHA256, &snd.ManagedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return Sound{}, ErrNotFound
	}
	snd.Size = len(snd.Data)
	return snd, err
}

// ListSounds returns sound metadata (Data left nil, Size set) ordered by id.
func (s *Store) ListSounds() ([]Sound, error) {
	rows, err := s.query(`SELECT id, filename, content_type, sha256, length(data), managed_by FROM sounds ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sound
	for rows.Next() {
		var snd Sound
		if err := rows.Scan(&snd.ID, &snd.Filename, &snd.ContentType, &snd.SHA256, &snd.Size, &snd.ManagedBy); err != nil {
			return nil, err
		}
		out = append(out, snd)
	}
	return out, rows.Err()
}
