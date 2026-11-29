package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/recodive/hansho/hub/internal/store"
)

// Templates, sounds and feeds of the admin JSON API (docs/admin-nuxt.md 2.7 to 2.9).

// adminUseOut says what names a template or a sound: a live channel, or (templates only) a feed.
type adminUseOut struct {
	Kind           string  `json:"kind"`
	ID             string  `json:"id"`
	ExternalUserID *string `json:"external_user_id,omitempty"`
	Name           string  `json:"name"`
}

func adminChannelUses(channels []store.Channel, names func(store.Channel) string, id string) []adminUseOut {
	out := []adminUseOut{}
	for _, c := range channels {
		if names(c) == id {
			out = append(out, adminUseOut{Kind: "channel", ID: c.ID, Name: c.Name})
		}
	}
	return out
}

// ---- templates (2.7)

type adminAPITemplateItem struct {
	ID        string        `json:"id"`
	Version   int           `json:"version"`
	Nodes     int           `json:"nodes"`
	UsedBy    []adminUseOut `json:"used_by"`
	ManagedBy string        `json:"managed_by"`
}

type adminAPITemplateDetail struct {
	adminAPITemplateItem
	Body json.RawMessage `json:"body"`
}

type adminTemplateSaved struct {
	adminAPITemplateDetail
	Changed bool `json:"changed"`
}

func (s *server) adminAPITemplateItem(t store.Template) (adminAPITemplateItem, error) {
	chs, feeds, err := s.Store.TemplateUses(t.ID)
	if err != nil {
		return adminAPITemplateItem{}, err
	}
	uses := adminChannelUses(chs, channelTemplate, t.ID)
	for _, f := range feeds {
		user := f.ExternalUserID
		uses = append(uses, adminUseOut{Kind: "feed", ID: f.ID, ExternalUserID: &user, Name: f.Title})
	}
	var v any
	_ = json.Unmarshal(t.Body, &v)
	return adminAPITemplateItem{t.ID, t.Version, adminNodes(v), uses, t.ManagedBy}, nil
}

func (s *server) adminAPITemplateDetail(t store.Template) (adminAPITemplateDetail, error) {
	it, err := s.adminAPITemplateItem(t)
	return adminAPITemplateDetail{it, json.RawMessage(t.Body)}, err
}

func (s *server) adminAPITemplateList(w http.ResponseWriter, _ *http.Request, _ string) {
	templates, err := s.Store.ListTemplates()
	if err != nil {
		s.adminInternal(w, "list templates failed", err)
		return
	}
	out := make([]adminAPITemplateItem, len(templates))
	for i, t := range templates {
		if out[i], err = s.adminAPITemplateItem(t); err != nil {
			s.adminInternal(w, "template uses failed", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out})
}

// adminAPIFindTemplate returns the stored template, or writes the answer and false.
func (s *server) adminAPIFindTemplate(w http.ResponseWriter, id string) (store.Template, bool) {
	t, err := s.Store.GetTemplate(id)
	switch {
	case err == nil:
		return t, true
	case errors.Is(err, store.ErrNotFound):
		adminNotFound(w, "template")
	default:
		s.adminInternal(w, "template lookup failed", err)
	}
	return store.Template{}, false
}

func (s *server) adminAPITemplateGet(w http.ResponseWriter, r *http.Request, _ string) {
	t, ok := s.adminAPIFindTemplate(w, r.PathValue("id"))
	if !ok {
		return
	}
	d, err := s.adminAPITemplateDetail(t)
	if err != nil {
		s.adminInternal(w, "template uses failed", err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *server) adminAPITemplateCreate(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		ID   string          `json:"id"`
		Body json.RawMessage `json:"body"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	id := strings.TrimSpace(in.ID)
	if !idPattern.MatchString(id) {
		adminInvalid(w, "The template was not saved.", map[string]string{"id": adminIDText})
		return
	}
	if _, err := s.Store.GetTemplate(id); err == nil {
		adminExists(w, "template")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.adminInternal(w, "template lookup failed", err)
		return
	}
	body := json.RawMessage(adminCompact(in.Body))
	if e := s.saveTemplate(id, 1, body, store.ByAdmin); e != nil {
		if e.Code == "version_conflict" { // created by someone else a moment ago
			adminExists(w, "template")
			return
		}
		s.adminAPIFail(w, "template", "templates", id, "template", e)
		return
	}
	s.log.Info("admin: template saved", "id", lc(id), "version", 1)
	t, _ := s.Store.GetTemplate(id)
	d, err := s.adminAPITemplateDetail(t)
	if err != nil {
		s.adminInternal(w, "template uses failed", err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *server) adminAPITemplatePut(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	var in struct {
		BaseVersion int             `json:"base_version"`
		Body        json.RawMessage `json:"body"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	cur, ok := s.adminAPIFindTemplate(w, id)
	if !ok {
		return
	}
	if in.BaseVersion < 1 {
		adminInvalid(w, "The template was not saved.", map[string]string{"base_version": "Reload the template and try again."})
		return
	}
	if cur.ManagedBy != "" {
		s.adminAPIManaged(w, "templates", id)
		return
	}
	conflict := func() {
		t, _ := s.Store.GetTemplate(id)
		adminError(w, http.StatusConflict, "version_conflict", "Someone saved this template while you were editing it.", map[string]any{"version": t.Version})
	}
	if cur.Version != in.BaseVersion {
		conflict()
		return
	}
	body := json.RawMessage(adminCompact(in.Body))
	changed := !bytes.Equal(adminCompact(cur.Body), body)
	if changed {
		if e := s.saveTemplate(id, cur.Version+1, body, store.ByAdmin); e != nil {
			if e.Code == "version_conflict" {
				conflict()
				return
			}
			s.adminAPIFail(w, "template", "templates", id, "template", e)
			return
		}
		s.log.Info("admin: template saved", "id", lc(id), "version", cur.Version+1)
	}
	t, ok := s.adminAPIFindTemplate(w, id)
	if !ok {
		return
	}
	d, err := s.adminAPITemplateDetail(t)
	if err != nil {
		s.adminInternal(w, "template uses failed", err)
		return
	}
	writeJSON(w, http.StatusOK, adminTemplateSaved{d, changed})
}

func (s *server) adminAPITemplateDelete(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	ok, err := s.Store.DeleteTemplate(id, store.ByAdmin)
	switch {
	case errors.Is(err, store.ErrInUse):
		t, _ := s.Store.GetTemplate(id)
		it, uerr := s.adminAPITemplateItem(t)
		if uerr != nil {
			s.adminInternal(w, "template uses failed", uerr)
			return
		}
		adminError(w, http.StatusConflict, "in_use", "Channels or feeds still use this template.", map[string]any{"used_by": it.UsedBy})
	case err != nil:
		s.adminAPIStoreErr(w, "templates", id, "delete template failed", err)
	case !ok:
		adminNotFound(w, "template")
	default:
		s.log.Info("admin: template deleted", "id", lc(id))
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- sounds (2.9)

type adminSoundOut struct {
	ID           string        `json:"id"`
	ContentType  string        `json:"content_type"`
	Size         int           `json:"size"`
	SHA256Prefix string        `json:"sha256_prefix"`
	UsedBy       []adminUseOut `json:"used_by"`
	ManagedBy    string        `json:"managed_by"`
}

func adminSoundObj(x store.Sound, channels []store.Channel) adminSoundOut {
	sum := x.SHA256
	if len(sum) > 12 {
		sum = sum[:12]
	}
	return adminSoundOut{x.ID, x.ContentType, x.Size, sum, adminChannelUses(channels, channelSound, x.ID), x.ManagedBy}
}

func (s *server) adminAPISoundList(w http.ResponseWriter, _ *http.Request, _ string) {
	sounds, err := s.Store.ListSounds()
	if err == nil {
		var channels []store.Channel
		if channels, err = s.Store.ListChannels(); err == nil {
			out := make([]adminSoundOut, len(sounds))
			for i, x := range sounds {
				out[i] = adminSoundObj(x, channels)
			}
			writeJSON(w, http.StatusOK, map[string]any{"sounds": out})
			return
		}
	}
	s.adminInternal(w, "list sounds failed", err)
}

// adminAPISound reads one sound (Data included) with its uses; found is false when there is none.
func (s *server) adminAPISound(id string) (out adminSoundOut, found bool, err error) {
	x, err := s.Store.GetSound(id)
	if errors.Is(err, store.ErrNotFound) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	channels, err := s.Store.ListChannels()
	return adminSoundObj(x, channels), true, err
}

func (s *server) adminAPISoundGet(w http.ResponseWriter, r *http.Request, _ string) {
	out, found, err := s.adminAPISound(r.PathValue("id"))
	switch {
	case err != nil:
		s.adminInternal(w, "sound lookup failed", err)
	case !found:
		adminNotFound(w, "sound")
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

func adminTooBig(err error) bool {
	var big *http.MaxBytesError
	return errors.As(err, &big)
}

// adminAPISoundPut stores the first multipart part named "file". The part's file name only helps to tell the type when the
// bytes do not; it is never stored, logged or returned (Sound.Filename is id + extension, set by saveSound).
func (s *server) adminAPISoundPut(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	const what = "The sound was not saved."
	if !idPattern.MatchString(id) {
		adminInvalid(w, what, map[string]string{"id": adminIDText})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSoundBytes+64<<10)
	mr, err := r.MultipartReader()
	if err != nil {
		adminError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the sound as multipart/form-data.", nil)
		return
	}
	var data []byte
	var name string
	for {
		p, err := mr.NextPart()
		if err == nil && p.FormName() == "file" {
			name = p.FileName()
			data, err = io.ReadAll(io.LimitReader(p, maxSoundBytes+1))
		}
		if err == io.EOF {
			break
		}
		if adminTooBig(err) {
			adminError(w, http.StatusRequestEntityTooLarge, "too_large", "That file is larger than the hub accepts.", nil)
			return
		}
		if err != nil {
			adminInvalid(w, what, map[string]string{"file": "Choose a sound file."})
			return
		}
		if data != nil {
			break
		}
	}
	if len(data) > maxSoundBytes { // the rest of the body decides between a field error and 413
		if _, err := io.Copy(io.Discard, r.Body); adminTooBig(err) {
			adminError(w, http.StatusRequestEntityTooLarge, "too_large", "That file is larger than the hub accepts.", nil)
			return
		}
	}
	if len(data) == 0 {
		adminInvalid(w, what, map[string]string{"file": "Choose a sound file."})
		return
	}
	_, existed, err := s.adminAPISound(id)
	if err != nil {
		s.adminInternal(w, "sound lookup failed", err)
		return
	}
	ct := adminSoundType(name, data)
	if _, e := s.saveSound(id, ct, data, store.ByAdmin); e != nil {
		if e.Err == nil && e.Code != "managed" {
			text := "This does not look like a valid " + adminSoundNames[ct] + " file. Check that it is not damaged and try again."
			if e.Code != "invalid_audio" {
				_, text = adminFieldText("sound", e)
			}
			adminInvalid(w, what, map[string]string{"file": text})
			return
		}
		s.adminAPIFail(w, "sound", "sounds", id, "sound", e)
		return
	}
	s.log.Info("admin: sound saved", "id", lc(id), "type", ct, "bytes", len(data))
	out, _, err := s.adminAPISound(id)
	if err != nil {
		s.adminInternal(w, "sound lookup failed", err)
		return
	}
	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}
	writeJSON(w, status, out)
}

func (s *server) adminAPISoundDelete(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	ok, err := s.Store.DeleteSound(id, store.ByAdmin)
	switch {
	case errors.Is(err, store.ErrInUse):
		out, _, uerr := s.adminAPISound(id)
		if uerr != nil {
			s.adminInternal(w, "sound lookup failed", uerr)
			return
		}
		adminError(w, http.StatusConflict, "in_use", "Channels still use this sound.", map[string]any{"used_by": out.UsedBy})
	case err != nil:
		s.adminAPIStoreErr(w, "sounds", id, "delete sound failed", err)
	case !ok:
		adminNotFound(w, "sound")
	default:
		s.log.Info("admin: sound deleted", "id", lc(id))
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- feeds (2.8)

type adminFeedValues struct {
	Title      *string         `json:"title"`
	TemplateID *string         `json:"template_id"`
	Audience   *store.Audience `json:"audience"`
}

type adminFeedEffective struct {
	Title        string         `json:"title"`
	TemplateID   string         `json:"template_id"`
	Audience     store.Audience `json:"audience"`
	AudienceFrom string         `json:"audience_from"`
}

type adminFeedOut struct {
	ID             string             `json:"id"`
	ExternalUserID string             `json:"external_user_id"`
	Channel        string             `json:"channel"`
	UpdatedAt      string             `json:"updated_at"`
	Published      adminFeedValues    `json:"published"`
	Override       *adminFeedValues   `json:"override"`
	Effective      adminFeedEffective `json:"effective"`
}

func adminFeedObj(f store.Feed) adminFeedOut {
	norm := func(a *store.Audience) *store.Audience {
		if a == nil {
			return nil
		}
		n := a.Normalized()
		return &n
	}
	out := adminFeedOut{ID: f.ID, ExternalUserID: f.ExternalUserID, Channel: f.ChannelID, UpdatedAt: adminTimeJSON(f.UpdatedAt),
		Published: adminFeedValues{&f.Title, &f.TemplateID, norm(f.Audience)}}
	if f.AdminTitle != nil || f.AdminTemplateID != nil || f.AdminAudience != nil {
		out.Override = &adminFeedValues{f.AdminTitle, f.AdminTemplateID, norm(f.AdminAudience)}
	}
	eff := adminFeedEffective{Title: f.EffectiveTitle, TemplateID: f.EffectiveTemplateID, Audience: f.Effective.Normalized()}
	switch {
	case f.AdminAudience != nil:
		eff.AudienceFrom = "admin"
	case f.ExternalUserID != "":
		eff.AudienceFrom, eff.Audience = "person", store.Audience{Mode: store.AudienceOnly, Users: []string{f.ExternalUserID}}.Normalized()
	case f.Audience != nil:
		eff.AudienceFrom = "feed"
	case f.ChannelID != "":
		eff.AudienceFrom = "channel"
	default:
		eff.AudienceFrom = "everyone"
	}
	out.Effective = eff
	return out
}

func (s *server) adminAPIFeedList(w http.ResponseWriter, _ *http.Request, _ string) {
	feeds, err := s.Store.ListFeeds()
	if err != nil {
		s.adminInternal(w, "list feeds failed", err)
		return
	}
	out := make([]adminFeedOut, len(feeds))
	for i, f := range feeds {
		out[i] = adminFeedObj(f)
	}
	writeJSON(w, http.StatusOK, map[string]any{"feeds": out})
}

// adminAPIFindFeed returns the feed of the path and the external_user_id query ("" is the global feed), or writes the answer.
func (s *server) adminAPIFindFeed(w http.ResponseWriter, r *http.Request) (store.Feed, bool) {
	f, err := s.Store.GetFeed(r.PathValue("id"), r.URL.Query().Get("external_user_id"))
	switch {
	case err == nil:
		return f, true
	case errors.Is(err, store.ErrNotFound):
		adminNotFound(w, "feed")
	default:
		s.adminInternal(w, "feed lookup failed", err)
	}
	return store.Feed{}, false
}

func (s *server) adminAPIFeedGet(w http.ResponseWriter, r *http.Request, _ string) {
	if f, ok := s.adminAPIFindFeed(w, r); ok {
		writeJSON(w, http.StatusOK, adminFeedObj(f))
	}
}

// adminAPIFeedOverride replaces the whole override of a feed. A null value hands that field back to the publisher.
func (s *server) adminAPIFeedOverride(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Title      json.RawMessage `json:"title"`
		TemplateID json.RawMessage `json:"template_id"`
		Audience   json.RawMessage `json:"audience"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	old, ok := s.adminAPIFindFeed(w, r)
	if !ok {
		return
	}
	errs := map[string]string{}
	need := "Send this value, or null to use the publisher's."
	var title, tpl *string
	var aud *store.Audience
	text := func(key string, raw json.RawMessage, into **string) {
		switch {
		case len(raw) == 0:
			errs[key] = need
		case presentRaw(raw):
			var v string
			if json.Unmarshal(raw, &v) != nil {
				errs[key] = "Send text, or null to use the publisher's."
				return
			}
			*into = &v
		}
	}
	text("title", in.Title, &title)
	text("template_id", in.TemplateID, &tpl)
	if title != nil {
		if *title = strings.TrimSpace(*title); len(*title) > maxFeedTitleLen {
			errs["title"] = "Keep the title to " + "64 bytes or fewer."
		}
	}
	if tpl != nil && *tpl != "" {
		if _, err := s.Store.GetTemplate(*tpl); errors.Is(err, store.ErrNotFound) {
			errs["template_id"] = "That template does not exist. Choose another one, or none."
		} else if err != nil {
			s.adminInternal(w, "template lookup failed", err)
			return
		}
	}
	switch {
	case len(in.Audience) == 0:
		errs["audience"] = need
	case presentRaw(in.Audience) && old.ExternalUserID != "":
		errs["audience"] = "A personal feed is only for its person."
	case presentRaw(in.Audience):
		var a store.Audience
		if json.Unmarshal(in.Audience, &a) != nil {
			errs["audience"] = "Choose who may see this feed."
			break
		}
		a.Users, a.Groups = adminTrimmed(a.Users), adminTrimmed(a.Groups)
		checked, field, msg := checkAudience(a, "audience")
		if field == "" {
			var err error
			if field, msg, err = s.checkGroupsExist(checked, "audience"); err != nil {
				s.adminInternal(w, "group lookup failed", err)
				return
			}
		}
		if field != "" {
			path, text := adminFieldText("channel", &apiError{Field: field, Msg: msg})
			errs[path] = text
			break
		}
		aud = &checked
	}
	if len(errs) > 0 {
		adminInvalid(w, "The feed was not saved.", errs)
		return
	}
	if ok, err := s.Store.SetFeedOverride(old.ID, old.ExternalUserID, title, tpl, aud); err != nil {
		s.adminInternal(w, "save feed override failed", err)
		return
	} else if !ok {
		adminNotFound(w, "feed")
		return
	}
	cur, err := s.Store.GetFeed(old.ID, old.ExternalUserID)
	if err != nil {
		s.adminInternal(w, "feed lookup failed", err)
		return
	}
	if _, e := s.notifyFeed(r.Context(), cur, old.Effective, cur.Effective); e != nil {
		s.adminAPIFail(w, "feed", "feeds", old.ID, "feed", e)
		return
	}
	s.log.Info("admin: feed override saved", "feed_id", lc(old.ID), "external_user_id", lc(old.ExternalUserID))
	writeJSON(w, http.StatusOK, adminFeedObj(cur))
}
