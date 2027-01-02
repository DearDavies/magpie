package davsync

import (
	"context"
	"testing"

	"github.com/yetone/magpie/internal/library"
)

// A sync is between the user's own computers: a server's address changed on
// one reaches the others, and each goes on with the secret it keeps. Only a
// file from elsewhere leaves such a server as it is here (backup.Parts.Own).
func TestSyncedAddressKeepsSecretHere(t *testing.T) {
	f, srv := newFakeS3(t)
	cfg := f.config(srv)
	cfg.Keys, cfg.Agents = false, false
	save := func(url, token string) {
		t.Helper()
		old := ""
		if b, err := library.Collect(); err != nil {
			t.Fatal(err)
		} else if b != nil && len(b.MCP) > 0 {
			old = "web"
		}
		if _, err := library.SaveServer(old, library.Server{Name: "web", Transport: "http", URL: url,
			Headers: map[string]string{"Authorization": token}, Agents: []string{}}); err != nil {
			t.Fatal(err)
		}
	}
	now := func() library.Server {
		t.Helper()
		if err := Now(context.Background()); err != nil {
			t.Fatal(err)
		}
		b, err := library.Collect()
		if err != nil || len(b.MCP) != 1 {
			t.Fatal(b, err)
		}
		return *b.MCP[0]
	}
	const was, is = "https://old.example.com/mcp", "https://new.example.com/mcp"

	a, c := newComputer(t), newComputer(t)
	a.use(t)
	save(was, "Bearer a")
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	now()
	c.use(t)
	if err := Configure(cfg); err != nil {
		t.Fatal(err)
	}
	if s := now(); s.URL != was || s.Headers["Authorization"] != "" {
		t.Fatalf("the synced file carries a secret, or no server: %+v", s)
	}
	save(was, "Bearer c")
	now()

	a.use(t)
	now()
	save(is, "Bearer a")
	now()
	c.use(t)
	if s := now(); s.URL != is || s.Headers["Authorization"] != "Bearer c" {
		t.Fatalf("now %s with %q, want %s with the secret kept here", s.URL, s.Headers["Authorization"], is)
	}
}
