package setup

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/appauth"
)

func saveRT(v url.Values) string {
	r := httptest.NewRequest(http.MethodPost, "/setup/save", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return saves["realtime"](r)
}

func TestRealtimeForm(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if p := saveRT(url.Values{"provider": {"openai"}, "key": {"sk-secret"}, "mcp": {"ha-secret"}, "minutes": {"20"},
		"slot0": {"yes"}}); p != "" {
		t.Fatal(p)
	}
	rt := config.Get().Realtime
	if rt.Key != "sk-secret" || rt.MCPToken != "ha-secret" || rt.Daily() != 20 || !config.Get().Wake.Words[0].Realtime {
		t.Fatalf("%+v", rt)
	}
	// Saved again as shown, with the key and token empty: both kept; the slot unticked.
	if p := saveRT(url.Values{"provider": {"openai"}, "minutes": {"20"}}); p != "" {
		t.Fatal(p)
	}
	if rt := config.Get().Realtime; rt.Key != "sk-secret" || rt.MCPToken != "ha-secret" || config.Get().Wake.Words[0].Realtime {
		t.Fatalf("%+v", rt)
	}

	w := httptest.NewRecorder()
	realtimeSection(w, "token")
	body := w.Body.String()
	if strings.Contains(body, "sk-secret") || strings.Contains(body, "ha-secret") {
		t.Fatal("the page shows the key or the token")
	}
	if !strings.Contains(body, "sends what you say, as audio, to\n\t OpenAI") && !strings.Contains(body, "OpenAI, while you speak") {
		t.Error("the page does not say where the voice goes")
	}
	if !strings.Contains(body, "They bill for it") {
		t.Error("the page does not say it is billed")
	}

	for name, v := range map[string]url.Values{
		"a provider that is not one": {"provider": {"someone"}, "minutes": {"20"}},
		"an http relay":              {"provider": {"openai"}, "endpoint": {"http://relay"}, "minutes": {"20"}},
		"a ws:// relay":              {"provider": {"openai"}, "endpoint": {"ws://relay"}, "minutes": {"20"}},
		"a relay with a login":       {"provider": {"openai"}, "endpoint": {"wss://u:p@relay"}, "minutes": {"20"}},
		"no minutes":                 {"provider": {"openai"}, "minutes": {"0"}},
		"too many minutes":           {"provider": {"openai"}, "minutes": {"601"}},
		"a key of two lines":         {"provider": {"openai"}, "minutes": {"20"}, "key": {"a\nb"}},
	} {
		if saveRT(v) == "" {
			t.Errorf("%s was taken", name)
		}
	}
	if config.Get().Realtime.Key != "sk-secret" {
		t.Error("a refused form changed the key")
	}

	// Another provider: the key was for the one before, and goes.
	_ = saveRT(url.Values{"provider": {"gemini"}, "minutes": {"20"}})
	if config.Get().Realtime.Key != "" {
		t.Error("the key went on to another provider")
	}
}

// The app's server is offered where there is an app, takes no address of its own, and the page says
// until when the app's login is good, never the login; with none, it says so, saved and shown.
func TestRealtimeFormWithTheAppsServer(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	var login *appauth.Service
	wasOffered, wasLogin := appOffered, appLogin
	appOffered = func(config.Realtime) bool { return true }
	appLogin = func() *appauth.Service { return login }
	t.Cleanup(func() { appOffered, appLogin = wasOffered, wasLogin })

	if p := saveRT(url.Values{"provider": {"app"}, "endpoint": {"wss://elsewhere.example"}, "key": {"sk-x"}, "minutes": {"20"}, "slot0": {"yes"}}); p != tr("web_realtime_app_saved_no_login") {
		t.Errorf("saved with no login: %q", p)
	}
	if rt := config.Get().Realtime; rt.Provider != "app" || rt.Endpoint != "" || !config.Get().Wake.Words[0].Realtime {
		t.Fatalf("%+v", rt)
	}
	page := func() string {
		w := httptest.NewRecorder()
		realtimeSection(w, "token")
		return w.Body.String()
	}
	if body := page(); !strings.Contains(body, tr("web_realtime_app_no_login")) || !strings.Contains(body, `value="app" selected`) {
		t.Error("the page does not say the app has given no login")
	}
	login = &appauth.Service{URL: "wss://planner.example/v", Token: "tok-123", ExpiresAt: time.Now().Add(time.Hour)}
	if p := saveRT(url.Values{"provider": {"app"}, "minutes": {"20"}, "slot0": {"yes"}}); p != "" {
		t.Errorf("saved with a login: %q", p)
	}
	body := page()
	if strings.Contains(body, "tok-123") || strings.Contains(body, "planner.example") {
		t.Error("the page shows the app's login")
	}
	if !strings.Contains(body, login.ExpiresAt.Local().Format("15:04")) {
		t.Error("the page does not say until when the login is good")
	}
}

// Wait for an answer: seconds in its bounds, 0 for off, and left as it is by a form without the field.
func TestRealtimeFormWaitsForAnAnswer(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	form := func(wait string) url.Values {
		v := url.Values{"provider": {"openai"}, "minutes": {"20"}}
		if wait != "" {
			v.Set("answer_wait", wait)
		}
		return v
	}
	waits := func() int { return config.Get().Realtime.WaitsForAnswer() }
	if p := saveRT(form("")); p != "" || waits() != config.DefaultAnswerWait {
		t.Fatalf("%q, waits %d", p, waits())
	}
	if p := saveRT(form("7")); p != "" || waits() != 7 {
		t.Fatalf("%q, waits %d", p, waits())
	}
	if p := saveRT(form("")); p != "" || waits() != 7 {
		t.Fatalf("a form without the field: %q, waits %d", p, waits())
	}
	if p := saveRT(form("0")); p != "" || waits() != 0 {
		t.Fatalf("off: %q, waits %d", p, waits())
	}
	for _, bad := range []string{"1", "16", "-3", "four"} {
		if p := saveRT(form(bad)); p == "" || waits() != 0 {
			t.Errorf("%s: %q, waits %d", bad, p, waits())
		}
	}
}
