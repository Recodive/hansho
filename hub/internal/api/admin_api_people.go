package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/recodive/hansho/hub/internal/store"
)

// The pair, people, key, send, message and settings endpoints of the admin JSON API (docs/admin-nuxt.md 2.3, 2.4, 2.10,
// 2.11). They share the sender API's code, as the HTML admin does.

func (s *server) adminPeopleRoutes() []adminAPIRoute {
	return []adminAPIRoute{
		{"GET /admin/api/people", adminRead, s.adminAPIPeople},
		{"POST /admin/api/people/display-name", adminWrite, s.adminAPIDisplayName},
		{"POST /admin/api/people/remove", adminWrite, s.adminAPIRemove},
		{"POST /admin/api/pair", adminWrite, s.adminAPIPair},
		{"GET /admin/api/keys", adminRead, s.adminAPIKeys},
		{"POST /admin/api/keys", adminWrite, s.adminAPICreateKey},
		{"DELETE /admin/api/keys/{id}", adminWrite, s.adminAPIRevokeKey},
		{"GET /admin/api/send/options", adminRead, s.adminAPISendOptions},
		{"POST /admin/api/send", adminWrite, s.adminAPISend},
		{"GET /admin/api/messages/{id}", adminRead, s.adminAPIMessage},
		{"GET /admin/api/settings", adminRead, s.adminAPISettings},
	}
}

func adminRFC(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// adminRFCOrNil is null for the zero time.
func adminRFCOrNil(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	v := adminRFC(t)
	return &v
}

// adminQR draws text as a QR code for a viewBox of 0 0 size size: the path has the four-module quiet zone built in, so
// size is the code's modules plus eight. The SPA paints it black on white.
func adminQR(text string) (size int, path string, err error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return 0, "", err
	}
	const quiet = 4
	var b strings.Builder
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if !c.Black(x, y) {
				continue
			}
			start := x
			for x+1 < c.Size && c.Black(x+1, y) {
				x++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start+quiet, y+quiet, x-start+1, x-start+1)
		}
	}
	return c.Size + 2*quiet, b.String(), nil
}

type adminAPIDevice struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
	JoinedAt string `json:"joined_at"`
}

type adminAPIPerson struct {
	Name        string           `json:"name"`
	DisplayName string           `json:"display_name"`
	PairedAt    *string          `json:"paired_at"`
	Devices     []adminAPIDevice `json:"devices"`
}

// adminAPIPeopleList is adminPersons for the API. Times come from the store again, so the list is not parsed back from
// the HTML admin's text.
func (s *server) adminAPIPeopleList() ([]adminAPIPerson, error) {
	devs, err := s.Store.AllActiveDevices()
	if err != nil {
		return nil, err
	}
	names, err := s.Store.DisplayNames()
	if err != nil {
		return nil, err
	}
	out := []adminAPIPerson{}
	at := map[string]int{}
	for _, d := range devs { // oldest first, so the first device's pairing is the person's earliest
		u := d.Pairing.ExternalUserID
		i, ok := at[u]
		if !ok {
			i = len(out)
			at[u] = i
			out = append(out, adminAPIPerson{Name: u, DisplayName: names[u], PairedAt: adminRFCOrNil(d.Pairing.CreatedAt), Devices: []adminAPIDevice{}})
		}
		out[i].Devices = append(out[i].Devices, adminAPIDevice{Name: d.Name, Platform: d.Platform, JoinedAt: adminRFC(d.CreatedAt)})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (s *server) adminAPIPeople(w http.ResponseWriter, _ *http.Request, _ string) {
	people, err := s.adminAPIPeopleList()
	if err != nil {
		s.adminInternal(w, "list people failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"display_name_edit": s.Cfg.AllowDisplayNameEdit, "people": people})
}

func (s *server) adminAPIDisplayName(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Person      string `json:"person"`
		DisplayName string `json:"display_name"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	fields := map[string]string{}
	if !validExternalUserID(in.Person) {
		fields["person"] = "Enter a name, at most 256 bytes long."
	}
	name, ok := cleanDisplayName(in.DisplayName)
	if !ok {
		fields["display_name"] = "A display name can be at most 40 characters and cannot contain line breaks or other control characters."
	}
	if len(fields) > 0 {
		adminInvalid(w, "The name was not saved.", fields)
		return
	}
	if err := s.Store.SetDisplayName(in.Person, name, s.Now()); err != nil {
		s.adminInternal(w, "set display name failed", err)
		return
	}
	s.log.Info("admin: display name saved", "external_user_id", lc(in.Person))
	people, err := s.adminAPIPeopleList()
	if err != nil {
		s.adminInternal(w, "list people failed", err)
		return
	}
	p := adminAPIPerson{Name: in.Person, DisplayName: name, Devices: []adminAPIDevice{}}
	for _, q := range people {
		if q.Name == in.Person {
			p = q
		}
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) adminAPIRemove(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Person string `json:"person"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	if !validExternalUserID(in.Person) {
		adminInvalid(w, "No one was removed.", map[string]string{"person": "Enter a name, at most 256 bytes long."})
		return
	}
	n, err := s.kickUser(r.Context(), in.Person)
	if err != nil {
		s.log.Error("admin: remove person failed", "external_user_id", lc(in.Person), "err", lc(err.Error()))
		adminError(w, http.StatusInternalServerError, "internal", "The hub could not remove this person completely. Check the list and try again.", nil)
		return
	}
	s.log.Info("admin: person removed", "external_user_id", lc(in.Person), "pairings", n)
	writeJSON(w, http.StatusOK, map[string]int{"removed": n})
}

// adminAPIPair mints a pairing ticket for a name the admin typed. The answer is the only place the link ever appears.
func (s *server) adminAPIPair(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Name string `json:"name"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if !validExternalUserID(name) {
		adminInvalid(w, "No pair code was made.", map[string]string{
			"name": "Enter a name for this person, at most 256 bytes long (a letter without accents is one byte).",
		})
		return
	}
	_, link, expires, err := s.issueTicket(name)
	if err != nil {
		s.adminInternal(w, "create pair code failed", err)
		return
	}
	var code any
	if size, path, err := adminQR(link); err != nil {
		s.log.Error("admin: render QR code failed", "err", err)
	} else {
		code = map[string]any{"size": size, "path": path}
	}
	s.log.Info("admin: pair code created", "external_user_id", lc(name), "expires_at", adminRFC(expires))
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "link": link, "expires_at": adminRFC(expires), "qr": code})
}

type adminAPIKeyView struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	CreatedAt string  `json:"created_at"`
	RevokedAt *string `json:"revoked_at"`
}

func adminAPIKeyOf(k store.APIKey) adminAPIKeyView {
	return adminAPIKeyView{ID: k.ID, Name: k.Name, CreatedAt: adminRFC(k.CreatedAt), RevokedAt: adminRFCOrNil(k.RevokedAt)}
}

func (s *server) adminAPIKeys(w http.ResponseWriter, _ *http.Request, _ string) {
	keys, err := s.Store.ListAPIKeys()
	if err != nil {
		s.adminInternal(w, "list api keys failed", err)
		return
	}
	out := make([]adminAPIKeyView, len(keys))
	for i, k := range keys {
		out[i] = adminAPIKeyOf(k)
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": out})
}

func (s *server) adminAPICreateKey(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Name string `json:"name"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxFieldLen {
		adminInvalid(w, "The key was not made.", map[string]string{"name": "Enter a name that tells you what the key is for, at most 256 bytes long."})
		return
	}
	id, secret, err := s.Store.CreateAPIKeyID(name)
	if err != nil {
		s.adminInternal(w, "create api key failed", err)
		return
	}
	s.log.Info("admin: api key created", "id", id, "name", lc(name)) // never the key
	keys, err := s.Store.ListAPIKeys()
	if err != nil {
		s.adminInternal(w, "list api keys failed", err)
		return
	}
	for _, k := range keys {
		if k.ID == id {
			writeJSON(w, http.StatusCreated, map[string]any{"key": adminAPIKeyOf(k), "secret": secret})
			return
		}
	}
	s.adminInternal(w, "api key vanished", errors.New("key "+strconv.FormatInt(id, 10)))
}

func (s *server) adminAPIRevokeKey(w http.ResponseWriter, r *http.Request, _ string) {
	notFound := func() { adminError(w, http.StatusNotFound, "not_found", "There is no API key with this number.", nil) }
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		notFound()
		return
	}
	keys, err := s.Store.ListAPIKeys()
	if err != nil {
		s.adminInternal(w, "list api keys failed", err)
		return
	}
	for _, k := range keys {
		if k.ID != id {
			continue
		}
		if !k.RevokedAt.IsZero() {
			adminError(w, http.StatusConflict, "already_revoked", "This key was revoked already.", map[string]any{"revoked_at": adminRFC(k.RevokedAt)})
			return
		}
		if err := s.Store.RevokeAPIKey(id); errors.Is(err, store.ErrNotFound) {
			notFound()
			return
		} else if err != nil {
			s.adminInternal(w, "revoke api key failed", err)
			return
		}
		s.log.Info("admin: api key revoked", "id", id)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	notFound()
}

func (s *server) adminAPISendOptions(w http.ResponseWriter, r *http.Request, _ string) {
	person := r.URL.Query().Get("person")
	if !validExternalUserID(person) {
		adminInvalid(w, "Choose a person.", map[string]string{"person": "Choose a person, or type a name of at most 256 bytes."})
		return
	}
	devs, err := s.Store.ActiveDevicesForUser(person)
	if err != nil {
		s.adminInternal(w, "list devices failed", err)
		return
	}
	channels, err := s.Store.ListChannels()
	if err != nil {
		s.adminInternal(w, "list channels failed", err)
		return
	}
	acc, err := s.Store.AccessFor(person)
	if err != nil {
		s.adminInternal(w, "access lookup failed", err)
		return
	}
	type option struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		DefaultLevel string `json:"default_level"`
		MaxLevel     string `json:"max_level"`
	}
	out := []option{}
	for _, c := range channels {
		if acc.Allows(c.Audience) {
			out = append(out, option{c.ID, c.Name, c.DefaultLevel, c.MaxLevel})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"person": person, "devices": len(devs), "channels": out})
}

type adminAPIDelivery struct {
	DeviceID string  `json:"device_id"`
	Status   string  `json:"status"`
	Error    *string `json:"error"`
}

type adminAPIMessage struct {
	ID         string             `json:"id"`
	Person     string             `json:"person"`
	Channel    string             `json:"channel"`
	Level      string             `json:"level"`
	Status     string             `json:"status"`
	Attempts   int                `json:"attempts"`
	CreatedAt  string             `json:"created_at"`
	AckedAt    *string            `json:"acked_at"`
	AckedBy    *string            `json:"acked_by"`
	Deliveries []adminAPIDelivery `json:"deliveries"`
}

func adminAPIMessageOf(m store.Message, dels []deliveryView) adminAPIMessage {
	out := adminAPIMessage{ID: m.ID, Person: m.ExternalUserID, Channel: m.ChannelID, Level: m.Level, Status: m.Status, Attempts: m.Attempts,
		CreatedAt: adminRFC(m.CreatedAt), AckedAt: adminRFCOrNil(m.AckedAt), Deliveries: []adminAPIDelivery{}}
	if m.AckedBy != "" {
		out.AckedBy = &m.AckedBy
	}
	for _, d := range dels {
		v := adminAPIDelivery{DeviceID: d.DeviceID, Status: d.Status}
		if d.Error != "" {
			v.Error = &d.Error
		}
		out.Deliveries = append(out.Deliveries, v)
	}
	return out
}

// adminAPISend sends through the same code as POST /api/v1/messages.
func (s *server) adminAPISend(w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Person  string          `json:"person"`
		Channel string          `json:"channel"`
		Level   *string         `json:"level"`
		Title   string          `json:"title"`
		Body    string          `json:"body"`
		Data    json.RawMessage `json:"data"`
		Page    *struct {
			IntervalS  *int `json:"interval_s"`
			MaxRetries *int `json:"max_retries"`
		} `json:"page"`
	}
	if !adminDecode(w, r, maxJSONBody, &in) {
		return
	}
	fail := func(fields map[string]string) { adminInvalid(w, "The message was not sent.", fields) }
	if !validExternalUserID(in.Person) {
		fail(map[string]string{"person": "Choose a person first."})
		return
	}
	req := sendRequest{ExternalUserID: in.Person, Channel: in.Channel, Title: strings.TrimSpace(in.Title), Body: strings.TrimSpace(in.Body), Page: &sendPage{}}
	if in.Level != nil && *in.Level != "" {
		req.Level = in.Level
	}
	if d := strings.TrimSpace(string(in.Data)); d != "" && d != "null" {
		var obj map[string]any
		if d[0] != '{' || json.Unmarshal(in.Data, &obj) != nil {
			fail(map[string]string{"data": "This must be a JSON object such as {\"name\": \"Ada\"}, or empty."})
			return
		}
		req.Data = in.Data
	}
	if in.Page != nil {
		req.Page.IntervalS, req.Page.MaxRetries = in.Page.IntervalS, in.Page.MaxRetries
	}
	sent, recipients, e := s.send(r.Context(), req)
	switch {
	case e != nil && e.Err != nil:
		s.adminInternal(w, "test message failed", errors.New(lc(e.Err.Error())))
		return
	case e != nil:
		path, text := adminFieldText("send", e)
		fields := map[string]string{}
		if path != "" {
			fields[path] = text
		}
		adminInvalid(w, text, fields)
		return
	case recipients[0].MessageID == "":
		adminError(w, http.StatusConflict, "not_allowed", in.Person+" may not use this channel. Choose another one, or change who may use it on the Channels page.", nil)
		return
	}
	m, dels, e := s.loadMessage(recipients[0].MessageID)
	if e != nil {
		err := e.Err
		if err == nil {
			err = errors.New(e.Code)
		}
		s.adminInternal(w, "test message lookup failed", err)
		return
	}
	var lowered *string
	if req.Level != nil && *req.Level != sent {
		lowered = req.Level
	}
	s.log.Info("admin: test message sent", "message_id", lc(m.ID), "channel", lc(in.Channel), "external_user_id", lc(in.Person), "level", lc(sent), "status", lc(m.Status))
	writeJSON(w, http.StatusOK, map[string]any{"message": adminAPIMessageOf(m, dels), "lowered_from": lowered})
}

func (s *server) adminAPIMessage(w http.ResponseWriter, r *http.Request, _ string) {
	m, dels, e := s.loadMessage(r.PathValue("id"))
	switch {
	case e != nil && e.Err != nil:
		s.adminInternal(w, "message lookup failed", e.Err)
	case e != nil:
		adminError(w, http.StatusNotFound, "not_found", "There is no message with this id.", nil)
	default:
		writeJSON(w, http.StatusOK, adminAPIMessageOf(m, dels))
	}
}

func (s *server) adminAPISettings(w http.ResponseWriter, _ *http.Request, _ string) {
	type setting struct {
		Name  string   `json:"name"`
		Value string   `json:"value"`
		Env   []string `json:"env"`
		Note  string   `json:"note"`
	}
	list := s.adminSettingsList()
	out := make([]setting, len(list))
	for i, v := range list {
		out[i] = setting{v.Name, v.Value, v.Env, v.Note}
		if out[i].Env == nil {
			out[i].Env = []string{}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": out, "logo": len(s.Cfg.Logo) > 0})
}
