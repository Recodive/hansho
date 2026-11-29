package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/recodive/hansho/hub/internal/store"
)

// The catalog half of the admin JSON API (docs/admin-nuxt.md 2.5 to 2.9): channels, groups, templates, sounds and feeds.
// The rules live in the shared save* functions of the sender API; these handlers only decode, call them with
// store.ByAdmin, and shape the answer. The store itself refuses an edit of a marked object (ErrManaged).

// adminCatalogRoutes are the channel, group, template, sound and feed endpoints.
func (s *server) adminCatalogRoutes() []adminAPIRoute {
	return []adminAPIRoute{
		{"GET /admin/api/channels", adminRead, s.adminAPIChannelList},
		{"POST /admin/api/channels", adminWrite, s.adminAPIChannelCreate},
		{"GET /admin/api/channels/{id}", adminRead, s.adminAPIChannelGet},
		{"PUT /admin/api/channels/{id}", adminWrite, s.adminAPIChannelPut},
		{"DELETE /admin/api/channels/{id}", adminWrite, s.adminAPIChannelDelete},
		{"POST /admin/api/channels/{id}/take-over", adminWrite, s.adminAPITakeOver("channels", s.adminAPIChannelGet)},

		{"GET /admin/api/groups", adminRead, s.adminAPIGroupList},
		{"POST /admin/api/groups", adminWrite, s.adminAPIGroupCreate},
		{"GET /admin/api/groups/{id}", adminRead, s.adminAPIGroupGet},
		{"PUT /admin/api/groups/{id}", adminWrite, s.adminAPIGroupPut},
		{"DELETE /admin/api/groups/{id}", adminWrite, s.adminAPIGroupDelete},
		{"POST /admin/api/groups/{id}/take-over", adminWrite, s.adminAPITakeOver("groups", s.adminAPIGroupGet)},

		{"GET /admin/api/templates", adminRead, s.adminAPITemplateList},
		{"POST /admin/api/templates", adminWrite, s.adminAPITemplateCreate},
		{"GET /admin/api/templates/{id}", adminRead, s.adminAPITemplateGet},
		{"PUT /admin/api/templates/{id}", adminWrite, s.adminAPITemplatePut},
		{"DELETE /admin/api/templates/{id}", adminWrite, s.adminAPITemplateDelete},
		{"POST /admin/api/templates/{id}/take-over", adminWrite, s.adminAPITakeOver("templates", s.adminAPITemplateGet)},

		{"GET /admin/api/sounds", adminRead, s.adminAPISoundList},
		{"PUT /admin/api/sounds/{id}", adminUpload, s.adminAPISoundPut},
		{"DELETE /admin/api/sounds/{id}", adminWrite, s.adminAPISoundDelete},
		{"POST /admin/api/sounds/{id}/take-over", adminWrite, s.adminAPITakeOver("sounds", s.adminAPISoundGet)},

		{"GET /admin/api/feeds", adminRead, s.adminAPIFeedList},
		{"GET /admin/api/feeds/{id}", adminRead, s.adminAPIFeedGet},
		{"PUT /admin/api/feeds/{id}/override", adminWrite, s.adminAPIFeedOverride},
	}
}

const (
	adminChannelIDText = "Use letters, numbers, dots, dashes and underscores only, starting with a letter or number, at most 64 characters."
	adminIDText        = "Use letters, numbers, dashes and underscores only, starting with a letter or number, at most 64 characters."
	adminAudienceNeed  = "Pick at least one person or group, or choose Everyone."
)

func adminTimeJSON(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func adminNotFound(w http.ResponseWriter, what string) {
	adminError(w, http.StatusNotFound, "not_found", "There is no "+what+" with this id.", nil)
}

func adminExists(w http.ResponseWriter, what string) {
	adminError(w, http.StatusConflict, "exists", "A "+what+" with this id already exists. Open it from the list to change it.", nil)
}

// adminAPIMark reads the mark of an object, for the answer of a refused edit; "" when it is gone or was just cleared.
func (s *server) adminAPIMark(table, id string) string {
	switch table {
	case "channels":
		c, _ := s.Store.GetChannel(id)
		return c.ManagedBy
	case "groups":
		gs, _ := s.Store.ListGroups()
		for _, g := range gs {
			if g.ID == id {
				return g.ManagedBy
			}
		}
	case "templates":
		t, _ := s.Store.GetTemplate(id)
		return t.ManagedBy
	case "sounds":
		x, _ := s.Store.GetSound(id)
		return x.ManagedBy
	}
	return ""
}

// adminAPIManaged answers 409 managed for an object a sender marked.
func (s *server) adminAPIManaged(w http.ResponseWriter, table, id string) {
	mark := s.adminAPIMark(table, id)
	adminError(w, http.StatusConflict, "managed", "This was set by "+mark+". Take it over to edit it here.", map[string]any{"managed_by": mark})
}

// adminAPIFail answers a failed shared save (kind is the adminFieldText kind, table the catalog table of the object).
func (s *server) adminAPIFail(w http.ResponseWriter, kind, table, id, what string, e *apiError) {
	switch {
	case e.Err != nil:
		s.adminInternal(w, e.What, e.Err)
	case e.Code == "managed":
		s.adminAPIManaged(w, table, id)
	case e.Code == "invalid_template" || e.Status == http.StatusBadRequest && e.Field != "":
		path, text := adminFieldText(kind, e)
		if path == "" {
			path = e.Field
		}
		code := "invalid_request"
		if e.Code == "invalid_template" {
			code = "invalid_template"
		}
		adminError(w, http.StatusBadRequest, code, "The "+what+" was not saved.", map[string]any{"fields": map[string]string{path: text}})
	default:
		adminError(w, e.Status, e.Code, "The hub refused this.", nil)
	}
}

// adminAPIStoreErr answers an unexpected store failure, or the managed refusal.
func (s *server) adminAPIStoreErr(w http.ResponseWriter, table, id, what string, err error) {
	if errors.Is(err, store.ErrManaged) {
		s.adminAPIManaged(w, table, id)
		return
	}
	s.adminInternal(w, what, err)
}

// adminAPITakeOver clears the mark of the object in the path, then answers with show.
func (s *server) adminAPITakeOver(table string, show adminHandler) adminHandler {
	return func(w http.ResponseWriter, r *http.Request, csrf string) {
		id := r.PathValue("id")
		ok, err := s.Store.ClearManagedBy(table, id)
		switch {
		case err != nil:
			s.adminInternal(w, "take over failed", err)
		case !ok:
			adminNotFound(w, strings.TrimSuffix(table, "s"))
		default:
			s.log.Info("admin: took over", "kind", table, "id", lc(id))
			show(w, r, csrf)
		}
	}
}

// ---- channels (2.5)

type adminChannelOut struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	DefaultLevel string          `json:"default_level"`
	MaxLevel     string          `json:"max_level"`
	Sound        string          `json:"sound"`
	TemplateID   string          `json:"template_id"`
	Thread       string          `json:"thread"`
	Actions      json.RawMessage `json:"actions"`
	Audience     store.Audience  `json:"audience"`
	ManagedBy    string          `json:"managed_by"`
}

func adminChannelObj(c store.Channel) adminChannelOut {
	thread := c.Thread
	if thread == c.ID {
		thread = "" // the same as leaving it out
	}
	actions := json.RawMessage(c.ActionsJSON)
	if !json.Valid(actions) {
		actions = json.RawMessage("[]")
	}
	return adminChannelOut{c.ID, c.Name, c.DefaultLevel, c.MaxLevel, c.Sound, c.TemplateID, thread, actions, c.Audience.Normalized(), c.ManagedBy}
}

func (s *server) adminAPIChannelList(w http.ResponseWriter, _ *http.Request, _ string) {
	channels, err := s.Store.ListChannels()
	if err != nil {
		s.adminInternal(w, "list channels failed", err)
		return
	}
	out := make([]adminChannelOut, len(channels))
	for i, c := range channels {
		out[i] = adminChannelObj(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": out})
}

// adminAPILiveChannel returns a channel that exists and is not deleted, or writes the answer.
func (s *server) adminAPILiveChannel(w http.ResponseWriter, id string) (store.Channel, bool) {
	c, err := s.Store.GetChannel(id)
	switch {
	case err == nil && c.DeletedAt.IsZero():
		return c, true
	case err == nil || errors.Is(err, store.ErrNotFound):
		adminNotFound(w, "channel")
	default:
		s.adminInternal(w, "channel lookup failed", err)
	}
	return store.Channel{}, false
}

func (s *server) adminAPIChannelGet(w http.ResponseWriter, r *http.Request, _ string) {
	if c, ok := s.adminAPILiveChannel(w, r.PathValue("id")); ok {
		writeJSON(w, http.StatusOK, adminChannelObj(c))
	}
}

// adminTrimmed trims every name and drops the blank ones.
func adminTrimmed(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// adminChannelPrepare trims a channel body and checks what the shared save does not: the audience is always sent, and a
// channel for "only" or "except" names somebody. It returns the field errors it found.
func adminChannelPrepare(in *channelInput) map[string]string {
	in.Name, in.Thread = strings.TrimSpace(in.Name), strings.TrimSpace(in.Thread)
	if in.Audience == nil {
		return map[string]string{"audience": "Choose who may use this channel."}
	}
	a := *in.Audience
	a.Users, a.Groups = adminTrimmed(a.Users), adminTrimmed(a.Groups)
	in.Audience = &a
	if (a.Mode == store.AudienceOnly || a.Mode == store.AudienceExcept) && len(a.Users)+len(a.Groups) == 0 {
		return map[string]string{"audience": adminAudienceNeed}
	}
	return nil
}

func (s *server) adminAPIChannelCreate(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		ID string `json:"id"`
		channelInput
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	id := strings.TrimSpace(in.ID)
	errs := adminChannelPrepare(&in.channelInput)
	if !channelIDPattern.MatchString(id) {
		if errs == nil {
			errs = map[string]string{}
		}
		errs["id"] = adminChannelIDText
	}
	if errs != nil {
		adminInvalid(w, "The channel was not saved.", errs)
		return
	}
	if c, err := s.Store.GetChannel(id); err == nil && c.DeletedAt.IsZero() {
		adminExists(w, "channel")
		return
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.adminInternal(w, "channel lookup failed", err)
		return
	}
	c, e := s.saveChannel(id, in.channelInput, store.ByAdmin)
	if e != nil {
		s.adminAPIFail(w, "channel", "channels", id, "channel", e)
		return
	}
	s.log.Info("admin: channel created", "id", lc(id))
	writeJSON(w, http.StatusCreated, adminChannelObj(c))
}

func (s *server) adminAPIChannelPut(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	var in channelInput
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	if _, ok := s.adminAPILiveChannel(w, id); !ok {
		return
	}
	if errs := adminChannelPrepare(&in); errs != nil {
		adminInvalid(w, "The channel was not saved.", errs)
		return
	}
	c, e := s.saveChannel(id, in, store.ByAdmin)
	if e != nil {
		s.adminAPIFail(w, "channel", "channels", id, "channel", e)
		return
	}
	s.log.Info("admin: channel saved", "id", lc(id))
	writeJSON(w, http.StatusOK, adminChannelObj(c))
}

func (s *server) adminAPIChannelDelete(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	ok, err := s.Store.DeleteChannel(id, s.Now(), store.ByAdmin)
	switch {
	case err != nil:
		s.adminAPIStoreErr(w, "channels", id, "delete channel failed", err)
	case !ok:
		adminNotFound(w, "channel")
	default:
		s.log.Info("admin: channel deleted", "id", lc(id))
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- groups (2.6)

type adminGroupUseOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mode string `json:"mode"`
}

type adminGroupOut struct {
	ID        string             `json:"id"`
	Members   []string           `json:"members"`
	ManagedBy string             `json:"managed_by"`
	UsedBy    []adminGroupUseOut `json:"used_by"`
}

// adminAPIGroups lists the groups with the live channels that name each.
func (s *server) adminAPIGroups() ([]adminGroupOut, error) {
	groups, err := s.Store.ListGroups()
	if err != nil {
		return nil, err
	}
	channels, err := s.Store.ListChannels()
	if err != nil {
		return nil, err
	}
	used := map[string][]adminGroupUseOut{}
	for _, c := range channels {
		a := c.Audience.Normalized()
		seen := map[string]bool{}
		for _, g := range a.Groups {
			if !seen[g] {
				seen[g] = true
				used[g] = append(used[g], adminGroupUseOut{c.ID, c.Name, a.Mode})
			}
		}
	}
	out := make([]adminGroupOut, len(groups))
	for i, g := range groups {
		u := used[g.ID]
		if u == nil {
			u = []adminGroupUseOut{}
		}
		out[i] = adminGroupOut{g.ID, g.Members, g.ManagedBy, u}
	}
	return out, nil
}

func (s *server) adminAPIGroupList(w http.ResponseWriter, _ *http.Request, _ string) {
	groups, err := s.adminAPIGroups()
	if err != nil {
		s.adminInternal(w, "list groups failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

// adminAPIFindGroup returns the group, or writes the answer and false.
func (s *server) adminAPIFindGroup(w http.ResponseWriter, id string) (adminGroupOut, bool) {
	groups, err := s.adminAPIGroups()
	if err != nil {
		s.adminInternal(w, "group lookup failed", err)
		return adminGroupOut{}, false
	}
	for _, g := range groups {
		if g.ID == id {
			return g, true
		}
	}
	adminNotFound(w, "group")
	return adminGroupOut{}, false
}

func (s *server) adminAPIGroupGet(w http.ResponseWriter, r *http.Request, _ string) {
	if g, ok := s.adminAPIFindGroup(w, r.PathValue("id")); ok {
		writeJSON(w, http.StatusOK, g)
	}
}

func (s *server) adminAPIGroupCreate(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		ID      string   `json:"id"`
		Members []string `json:"members"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	id := strings.TrimSpace(in.ID)
	if !idPattern.MatchString(id) {
		adminInvalid(w, "The group was not saved.", map[string]string{"id": adminIDText})
		return
	}
	if _, err := s.Store.GetGroup(id); err == nil {
		adminExists(w, "group")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.adminInternal(w, "group lookup failed", err)
		return
	}
	if _, e := s.saveGroup(id, adminTrimmed(in.Members), store.ByAdmin); e != nil {
		s.adminAPIFail(w, "group", "groups", id, "group", e)
		return
	}
	s.log.Info("admin: group created", "id", lc(id))
	if g, ok := s.adminAPIFindGroup(w, id); ok {
		writeJSON(w, http.StatusCreated, g)
	}
}

func (s *server) adminAPIGroupPut(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	var in struct {
		Members []string `json:"members"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	if _, ok := s.adminAPIFindGroup(w, id); !ok {
		return
	}
	if _, e := s.saveGroup(id, adminTrimmed(in.Members), store.ByAdmin); e != nil {
		s.adminAPIFail(w, "group", "groups", id, "group", e)
		return
	}
	s.log.Info("admin: group saved", "id", lc(id))
	if g, ok := s.adminAPIFindGroup(w, id); ok {
		writeJSON(w, http.StatusOK, g)
	}
}

func (s *server) adminAPIGroupDelete(w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	ok, err := s.Store.DeleteGroup(id, store.ByAdmin)
	switch {
	case err != nil:
		s.adminAPIStoreErr(w, "groups", id, "delete group failed", err)
	case !ok:
		adminNotFound(w, "group")
	default:
		s.log.Info("admin: group deleted", "id", lc(id))
		w.WriteHeader(http.StatusNoContent)
	}
}
