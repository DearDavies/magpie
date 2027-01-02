package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// oldCodexApp is aXiR3624's Codex app, as it says itself.
const oldCodexApp = "Codex Desktop/0.165.0-alpha.1.2 (Windows 10.0.26200; x86_64) unknown (Codex Desktop; 26.1001.10101)"

// codexRaiseSetup signs Codex in with ChatGPT, no account of magpie's
// beside it, on a computer whose newest Codex is newest.
func codexRaiseSetup(t *testing.T, newest string) {
	t.Helper()
	codexSignedIn(t)
	was := provider.CodexAppVersions
	provider.CodexAppVersions = func() []string { return []string{newest} }
	provider.ForgetCodexClientsForTest()
	forget := func() {
		codexRaiseMu.Lock()
		clear(codexRaised)
		codexRaiseMu.Unlock()
	}
	forget()
	t.Cleanup(func() {
		provider.CodexAppVersions = was
		provider.ForgetCodexClientsForTest()
		forget()
	})
}

// codexAppTurn is the Codex app's turn on model beside its own sign-in.
func codexAppTurn(t *testing.T, s *Server, ua, thread, model string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(
		`{"model":"`+model+`","stream":true,"store":false,"input":[`+userPing+`]}`))
	req.RemoteAddr = "127.0.0.1:51000"
	ver, _, _ := strings.Cut(strings.TrimPrefix(ua, "Codex Desktop/"), " ")
	for k, v := range map[string]string{"Content-Type": "application/json", "User-Agent": ua, "Originator": "Codex Desktop",
		"Version": ver, "Authorization": "Bearer chatgpt-token", "Chatgpt-Account-Id": "acct-1", "Session-Id": thread, "Thread-Id": thread} {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

const codexNotServed = `The 'gpt-6.3-astra' model is not supported when using Codex with a ChatGPT account.`

// appVersionSaid is the version h says, in the header and the User-Agent both.
func appVersionSaid(t *testing.T, h http.Header) string {
	t.Helper()
	ver, rest, _ := strings.Cut(strings.TrimPrefix(h.Get("User-Agent"), "Codex Desktop/"), " ")
	if h.Get("Version") != ver {
		t.Errorf("version header %q beside User-Agent %q", h.Get("Version"), h.Get("User-Agent"))
	}
	if want := "(Windows 10.0.26200; x86_64) unknown (Codex Desktop; 26.1001.10101)"; rest != want {
		t.Errorf("the app's User-Agent goes on %q, want %q", rest, want)
	}
	if h.Get("Originator") != "Codex Desktop" || h.Get("Authorization") != "Bearer chatgpt-token" {
		t.Errorf("sent as %q with %q", h.Get("Originator"), h.Get("Authorization"))
	}
	return ver
}

// aXiR3624 on Discord (#10147): the Codex app at 0.165, signed in with
// ChatGPT, on gpt-6.3-astra, which the list magpie names for it offers
// and the backend serves to Codex 0.177 or newer alone. The turn passed on
// as the app wrote it was refused, and served on magpie's account, which
// says the newest Codex. It is asked again as that now, once: the next
// turns say it from the start, and a model the app is new enough for goes
// out as the app wrote it.
func TestCodexRelayedTurnRaisesAnOldApp(t *testing.T) {
	backend := func(t *testing.T, needs string) (said func() []string) {
		var mu sync.Mutex
		var sent []string
		up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/responses") {
				http.NotFound(w, r)
				return
			}
			b, _ := io.ReadAll(r.Body)
			ver := appVersionSaid(t, r.Header)
			mu.Lock()
			sent = append(sent, modelOf(b)+"@"+ver)
			mu.Unlock()
			if modelOf(b) == "gpt-6.3-astra" && provider.CodexVersionBehind(ver, needs) {
				w.WriteHeader(400)
				io.WriteString(w, `{"detail":"`+codexNotServed+`"}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, sse(
				`data: {"type":"response.created","response":{"id":"r1"}}`,
				`data: {"type":"response.output_text.delta","delta":"pong"}`,
				`data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":7,"output_tokens":1}}}`))
		}))
		t.Cleanup(up.Close)
		was := provider.CodexBase
		provider.CodexBase = up.URL + "/backend-api/codex"
		t.Cleanup(func() { provider.CodexBase = was })
		return func() []string {
			mu.Lock()
			defer mu.Unlock()
			out := sent
			sent = nil
			return out
		}
	}
	turn := func(t *testing.T, s *Server, ua, model string, code int, said func() []string, want ...string) {
		t.Helper()
		got, body := codexAppTurn(t, s, ua, "", model)
		if got != code || code == 200 && !strings.Contains(body, "pong") || code != 200 && !strings.Contains(body, codexNotServed) {
			t.Fatalf("%s: got %d %s, want %d", model, got, body, code)
		}
		if sent := said(); !slices.Equal(sent, want) {
			t.Fatalf("%s: the backend was sent %v, want %v", model, sent, want)
		}
	}
	t.Run("an app that is behind", func(t *testing.T) {
		codexRaiseSetup(t, "0.180.0")
		said, s := backend(t, "0.177.0"), New()
		turn(t, s, oldCodexApp, "gpt-5.5", 200, said, "gpt-5.5@0.165.0-alpha.1.2")
		turn(t, s, oldCodexApp, "gpt-6.3-astra", 200, said, "gpt-6.3-astra@0.165.0-alpha.1.2", "gpt-6.3-astra@0.180.0")
		turn(t, s, oldCodexApp, "gpt-6.3-astra", 200, said, "gpt-6.3-astra@0.180.0")
		turn(t, s, oldCodexApp, "gpt-5.5", 200, said, "gpt-5.5@0.165.0-alpha.1.2")
	})
	// the plan lacks it: said as it is, and not asked twice each turn
	t.Run("a model the plan lacks", func(t *testing.T) {
		codexRaiseSetup(t, "0.180.0")
		said, s := backend(t, "9.0.0"), New()
		turn(t, s, oldCodexApp, "gpt-6.3-astra", 400, said, "gpt-6.3-astra@0.165.0-alpha.1.2", "gpt-6.3-astra@0.180.0")
		turn(t, s, oldCodexApp, "gpt-6.3-astra", 400, said, "gpt-6.3-astra@0.165.0-alpha.1.2")
	})
	t.Run("an app as new as any", func(t *testing.T) {
		codexRaiseSetup(t, "0.180.0")
		said, s := backend(t, "9.0.0"), New()
		ua := strings.Replace(oldCodexApp, "0.165.0-alpha.1.2", "0.180.0", 1)
		turn(t, s, ua, "gpt-6.3-astra", 400, said, "gpt-6.3-astra@0.180.0")
	})
}

// The same over the backend's WebSocket, which takes the version at the
// handshake: a conversation whose socket was opened as the old app is
// asked again on one opened as the newer, which its next turn goes on, and
// neither model's turn goes on the other's socket.
func TestCodexRelayedTurnRaisesAnOldAppOnItsSocket(t *testing.T) {
	codexRaiseSetup(t, "0.180.0")
	socketOn(t)
	var f *fakeSocketBackend
	f = &fakeSocketBackend{keep: true, frames: func(turn socketTurn) []string {
		if modelOf(turn.msg) == "gpt-6.3-astra" && provider.CodexVersionBehind(appVersionSaid(t, turn.header), "0.177.0") {
			return []string{`{"type":"error","status":400,"error":{"type":"invalid_request_error","message":"` + codexNotServed + `"}}`}
		}
		return wholeReply(turn)
	}}
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	was := provider.CodexBase
	provider.CodexBase = up.URL + "/backend-api/codex"
	t.Cleanup(func() { provider.CodexBase = was })

	s := New()
	for i, model := range []string{"gpt-5.5", "gpt-6.3-astra", "gpt-6.3-astra", "gpt-5.5", "gpt-6.3-astra"} {
		if code, body := codexAppTurn(t, s, oldCodexApp, "thread-1", model); code != 200 || !strings.Contains(body, "pong") {
			t.Fatalf("turn %d on %s: %d %s", i+1, model, code, body)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var went []string
	for _, turn := range f.sockets {
		went = append(went, modelOf(turn.msg)+"@"+turn.header.Get("Version"))
	}
	const was165 = "@0.165.0-alpha.1.2"
	want := []string{
		"gpt-5.5" + was165,
		// refused on the kept socket, then on one of its own as any fault
		// of a kept socket is (codexSocket.turn), then asked as the newer
		"gpt-6.3-astra" + was165, "gpt-6.3-astra" + was165, "gpt-6.3-astra@0.180.0",
		"gpt-6.3-astra@0.180.0",
		"gpt-5.5" + was165,
		"gpt-6.3-astra@0.180.0",
	}
	if !slices.Equal(went, want) || f.posts != 0 {
		t.Fatalf("turns went as\n%q, want\n%q; %d over HTTP", went, want, f.posts)
	}
}
