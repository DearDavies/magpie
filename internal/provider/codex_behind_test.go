package provider

import (
	"net/http"
	"testing"
)

// A turn of OpenAI's own Codex is behind when its version is older than the
// newest Codex magpie knows, a pre-release judged by its release. Said
// newer, it keeps all else it said of itself (#10147).
func TestCodexBehindAndSaidNewer(t *testing.T) {
	newest := codexVersion()
	for _, c := range []struct {
		name, originator, ua, was, said string
		behind                          bool
	}{
		{"the app's pre-release", "Codex Desktop",
			"Codex Desktop/0.165.0-alpha.1.2 (Windows 10.0.26100; x86_64) unknown (Codex Desktop; 26.1201.1)", "0.165.0",
			"Codex Desktop/" + newest + " (Windows 10.0.26100; x86_64) unknown (Codex Desktop; 26.1201.1)", true},
		{"the CLI", "codex_cli_rs", "codex_cli_rs/0.99.0 (Mac OS 26.2.0; arm64) iTerm.app/3.6", "0.99.0",
			"codex_cli_rs/" + newest + " (Mac OS 26.2.0; arm64) iTerm.app/3.6", true},
		{"a version and nothing else", "codex_exec", "codex_exec/0.1.0", "0.1.0", "codex_exec/" + newest, true},
		{"the newest", "codex_cli_rs", "codex_cli_rs/" + newest + " (Linux; x86_64)", newest, "", false},
		{"a newer one", "codex_cli_rs", "codex_cli_rs/9999.0.0 (Linux; x86_64)", "9999.0.0", "", false},
		{"another app that runs Codex", "my_adapter", "my_adapter/0.1.0 (Linux; x86_64)", "", "", false},
		{"a User-Agent of another's", "codex_cli_rs", "curl/8.7.1", "", "", false},
		{"no version", "codex_cli_rs", "codex_cli_rs/dev (Linux; x86_64)", "", "", false},
		{"no headers", "", "", "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := http.Header{}
			h.Set("originator", c.originator)
			h.Set("User-Agent", c.ua)
			was, as, behind := CodexBehind(h)
			if was != c.was || behind != c.behind || behind && as != newest {
				t.Fatalf("CodexBehind(%q) = %q, %q, %v; want %q, %q, %v", c.ua, was, as, behind, c.was, newest, c.behind)
			}
			if !behind {
				return
			}
			CodexSayVersion(h, as)
			if got := h.Get("User-Agent"); got != c.said {
				t.Errorf("User-Agent %q, want %q", got, c.said)
			}
			if got := h.Get("version"); got != newest {
				t.Errorf("version %q, want %q", got, newest)
			}
			if got := h.Get("originator"); got != c.originator {
				t.Errorf("originator %q, want %q", got, c.originator)
			}
		})
	}
	h := http.Header{"User-Agent": {"curl/8.7.1"}}
	if CodexSayVersion(h, newest); h.Get("User-Agent") != "curl/8.7.1" || h.Get("version") != "" {
		t.Errorf("a client that isn't Codex was changed: %v", h)
	}
}
