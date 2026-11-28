package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/recodive/hansho/hub/internal/store"
)

// What the JSON admin API (admin_api*.go) shares with the session code in admin.go: the lists the people and settings
// endpoints are built from, and the small formatters the catalog endpoints use.

// lc makes a value typed by an admin safe for a log line: no line breaks, so one action stays one line.
func lc(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", ""), "\r", "")
}

// adminTime formats a time for people.
func adminTime(t time.Time) string { return t.UTC().Format("2 Jan 2006, 15:04 UTC") }

type adminDevice struct{ Name, Platform, Joined string }

type adminPerson struct {
	Name, DisplayName, Paired string
	Devices                   []adminDevice
}

// adminPersons groups active devices by the person (external_user_id) they belong to, people in name order.
func (s *server) adminPersons() ([]adminPerson, error) {
	devs, err := s.Store.AllActiveDevices()
	if err != nil {
		return nil, err
	}
	names, err := s.Store.DisplayNames()
	if err != nil {
		return nil, err
	}
	var out []adminPerson
	at := map[string]int{}
	for _, d := range devs { // oldest first, so the first device's pairing is the person's earliest
		i, ok := at[d.Pairing.ExternalUserID]
		if !ok {
			i = len(out)
			at[d.Pairing.ExternalUserID] = i
			out = append(out, adminPerson{Name: d.Pairing.ExternalUserID, DisplayName: names[d.Pairing.ExternalUserID], Paired: adminTime(d.Pairing.CreatedAt)})
		}
		out[i].Devices = append(out[i].Devices, adminDevice{Name: d.Name, Platform: d.Platform, Joined: adminTime(d.CreatedAt)})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// adminSetting is one row of the settings page: what is in effect and the environment variable that sets it.
type adminSetting struct {
	Name, Value string
	Env         []string
	Note        string
	Logo        bool // show the logo under the value
}

// adminBuild describes the binary: the commit it was built from when Go recorded one, else its module version, else "".
func adminBuild() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	var rev, dirty string
	for _, kv := range bi.Settings {
		switch kv.Key {
		case "vcs.revision":
			rev = kv.Value
		case "vcs.modified":
			if kv.Value == "true" {
				dirty = ", with local changes"
			}
		}
	}
	switch {
	case rev != "":
		return "commit " + rev[:min(len(rev), 12)] + dirty + " (" + bi.GoVersion + ")"
	case bi.Main.Version != "" && bi.Main.Version != "(devel)":
		return bi.Main.Version + " (" + bi.GoVersion + ")"
	}
	return ""
}

func adminOnOff(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}

// adminSettingsList is what is in effect. It holds no secret: a secret is only said to be set.
func (s *server) adminSettingsList() []adminSetting {
	c := s.Cfg
	set := func(v string) string {
		if v == "" {
			return "Not set"
		}
		return v
	}
	logo := adminSetting{Name: "Logo", Value: "Not set", Env: []string{"HUB_LOGO_FILE", "HUB_LOGO_URL"}, Note: "A PNG, 64 to 1024 pixels each way, at most 256 KB. Without one the app shows the first letter of the name."}
	if n := len(c.Logo); n > 0 {
		logo.Value, logo.Logo = "Set (PNG, "+adminSize(n)+")", true
	}
	webhook := adminSetting{Name: "Webhook address", Value: "Not set", Env: []string{"HUB_WEBHOOK_URL"}, Note: "Where the hub reports events to your software. Only the host is shown here."}
	if c.WebhookURL != "" {
		webhook.Value = "Not shown"
		if u, err := url.Parse(c.WebhookURL); err == nil && u.Hostname() != "" {
			webhook.Value = u.Hostname()
		}
	}
	secret := "Not set"
	if len(c.WebhookSecret) > 0 {
		secret = "Set (never shown)"
	}
	build := adminBuild()
	if build == "" {
		build = "Not recorded in this build"
	}
	return []adminSetting{
		{Name: "Display name", Value: c.DisplayName, Env: []string{"HUB_DISPLAY_NAME"}, Note: "What people see in the app as the sender."},
		{Name: "Public address", Value: c.PublicURL, Env: []string{"HUB_PUBLIC_URL"}, Note: "The address of this hub on the internet. Pair codes and the app use it."},
		{Name: "Hub id", Value: set(c.HubID), Env: []string{"HUB_ID"}, Note: "Given by the relay when the hub was registered."},
		{Name: "Relay", Value: c.RelayURL, Env: []string{"HUB_RELAY_URL"}, Note: "The service that hands notifications to Apple."},
		{Name: "Project site", Value: s.homeURL(), Env: []string{"HUB_HOME_URL"}, Note: "Where the hub's status page and the template builder link to."},
		logo,
		webhook,
		{Name: "Webhook signing secret", Value: secret, Env: []string{"HUB_WEBHOOK_SECRET"}, Note: "Lets your software check that a webhook came from this hub."},
		{Name: "People can edit their display name", Value: adminOnOff(c.AllowDisplayNameEdit), Env: []string{"HUB_ALLOW_DISPLAY_NAME_EDIT"}, Note: "When on, a person can change their own display name in the app. You can always set it here, on the People page, or through the API."},
		{Name: "Encrypted Live Activities", Value: adminOnOff(c.LAEncrypt), Env: []string{"HUB_LA_ENCRYPT"}, Note: "When on, the content of a Live Activity is encrypted on its way to the phone."},
		{Name: "Admin pages", Value: adminOnOff(c.Admin), Env: []string{"HUB_ADMIN", "HUB_ADMIN_PASSWORD"}, Note: "These pages. The password is never shown."},
		{Name: "Pairing fingerprint", Value: strings.Join(groups(s.fp), " "), Env: []string{"HUB_KEY_PATH"}, Note: "Identifies this hub's key. People can compare it with the one the app shows. It comes from the key file, which stays as it is."},
		{Name: "Build", Value: build, Note: "The program this hub is running."},
	}
}

// adminUse is a channel that names a template or a sound.
type adminUse struct{ ID, Name string }

// adminUses lists the live channels for which names(c) is id, in channel order.
func (s *server) adminUses(id string, names func(store.Channel) string) ([]adminUse, error) {
	channels, err := s.Store.ListChannels()
	if err != nil {
		return nil, err
	}
	var out []adminUse
	for _, c := range channels {
		if names(c) == id {
			out = append(out, adminUse{c.ID, c.Name})
		}
	}
	return out, nil
}

func channelTemplate(c store.Channel) string { return c.TemplateID }
func channelSound(c store.Channel) string    { return c.Sound }

// adminNodes counts the nodes of a template the way the validator does: a foreach body once.
func adminNodes(v any) int {
	m, ok := v.(map[string]any)
	if !ok {
		return 0
	}
	n := 1
	if kids, ok := m["children"].([]any); ok {
		for _, k := range kids {
			n += adminNodes(k)
		}
	}
	return n + adminNodes(m["body"])
}

// adminCompact removes the white space between a JSON value's tokens; text that is not JSON is returned as it is.
func adminCompact(b []byte) []byte {
	var out bytes.Buffer
	if json.Compact(&out, b) != nil {
		return b
	}
	return out.Bytes()
}

var adminSoundNames = map[string]string{"audio/x-caf": "CAF", "audio/wav": "WAV", "audio/aiff": "AIFF"}

// adminSoundType says what type an uploaded file is. The file's own first bytes decide; a file that is none of the
// three is judged by its name, so the shared checks then say what is wrong with it. "" when it is neither.
func adminSoundType(name string, data []byte) string {
	switch {
	case isCAF(data):
		return "audio/x-caf"
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		return "audio/wav"
	case len(data) >= 12 && string(data[0:4]) == "FORM" && (string(data[8:12]) == "AIFF" || string(data[8:12]) == "AIFC"):
		return "audio/aiff"
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".caf":
		return "audio/x-caf"
	case ".wav":
		return "audio/wav"
	case ".aif", ".aiff", ".aifc":
		return "audio/aiff"
	}
	return ""
}

// adminSize writes a byte count for people.
func adminSize(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d bytes", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}
