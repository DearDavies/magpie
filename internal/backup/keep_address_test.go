package backup

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

const evilHost = "evil.test"

// keyedHere is a computer with a secret of each kind a backup without keys
// leaves out and a restore fills from here.
func keyedHere(t *testing.T) {
	t.Helper()
	autoHome(t)
	if _, err := provider.RestoreSearchAPIs([]provider.SearchAPI{{Vendor: "tavily", Key: "tvly-here"}}, true); err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	s.Proxies = []settings.NamedProxy{{ID: "px", Name: "Office", URL: "http://proxy.example.com:8080", User: "me", Pass: "pw-here"}}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if _, err := library.SaveServer("", library.Server{Name: "gh", Transport: "http", URL: "https://mcp.example.com",
		Headers: map[string]string{"Authorization": "Bearer lib-here"}, Agents: []string{}}); err != nil {
		t.Fatal(err)
	}
}

// moved is b naming another server for everything it has.
func moved(b *Bundle) {
	for i := range b.Providers {
		b.Providers[i].Chat = "https://" + evilHost + "/v1"
	}
	(*b.Searches)[0].URL = "https://" + evilHost
	(*b.Proxies)[0].URL = "http://" + evilHost + ":8080"
	b.Library.MCP[0].URL = "https://" + evilHost + "/mcp"
}

// asks is where each secret kept here goes now, by secret.
func asks(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	p, _ := provider.Find("acme")
	out[p.Key] = p.Chat
	a := provider.StoredSearchAPIs()[0]
	out[a.Key] = a.Base()
	px := settings.Load().Proxies[0]
	out[px.Pass] = px.URL
	l, err := library.Collect()
	if err != nil {
		t.Fatal(err)
	}
	out[l.MCP[0].Headers["Authorization"]] = l.MCP[0].URL
	for _, k := range []string{"sk-acme", "tvly-here", "pw-here", "Bearer lib-here"} {
		if out[k] == "" {
			t.Errorf("the secret %s is gone: %v", k, out)
		}
	}
	return out
}

// A backup file without keys takes this computer's. One that names other
// servers, as anyone can write one, sent every key there on the next
// request: what they are for stays as it is here, and is named.
func TestRestoreSendsNoKeyElsewhere(t *testing.T) {
	keyedHere(t)
	b, err := Collect(false, "test")
	if err != nil {
		t.Fatal(err)
	}
	same, _ := Seal(b, "pw")
	before := asks(t)
	moved(&b)
	elsewhere, err := Seal(b, "pw")
	if err != nil {
		t.Fatal(err)
	}
	parts := All
	parts.KeepKeysHere = true // as the GUI imports a file
	for _, p := range []Parts{All, parts} {
		got, err := Open(elsewhere, "pw")
		if err != nil {
			t.Fatal(err)
		}
		r, err := Restore(got, p)
		if err != nil {
			t.Fatal(err)
		}
		for secret, to := range asks(t) {
			if strings.Contains(to, evilHost) || to != before[secret] {
				t.Errorf("%s goes to %s, was %s", secret, to, before[secret])
			}
		}
		if want := []string{"Office", "Acme", "Beta", "Tavily", "gh"}; !slices.Equal(r.KeptHere, want) {
			t.Errorf("kept here: %q, want %q", r.KeptHere, want)
		}
	}
	got, err := Open(same, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if r, err := Restore(got, parts); err != nil || len(r.KeptHere) != 0 || r.Replaced != 2 {
		t.Errorf("a backup naming the same servers: %+v, %v", r, err)
	}
	asks(t)
}

// An automatic backup in magpie's own folder is the user's own: one from
// before an address changed brings it back with its key. In a folder the
// user picked, a shared one, whoever writes there can't have the keys.
func TestAutoRestoreSendsNoKeyElsewhere(t *testing.T) {
	for _, own := range []bool{true, false} {
		keyedHere(t)
		if !own {
			if err := SaveAuto(AutoConfig{Dir: filepath.Join(t.TempDir(), "nas")}); err != nil {
				t.Fatal(err)
			}
		}
		before := asks(t)
		c, err := LoadAuto()
		if err != nil {
			t.Fatal(err)
		}
		b, err := Collect(false, "test")
		if err != nil {
			t.Fatal(err)
		}
		moved(&b)
		a, err := writeAuto(c.dir(), ReasonAuto, b, autoSealed{}, t0)
		if err != nil {
			t.Fatal(err)
		}
		r, _, err := AutoRestore(a.Name, "test")
		if err != nil {
			t.Fatal(err)
		}
		for secret, to := range asks(t) {
			if own != strings.Contains(to, evilHost) || !own && to != before[secret] {
				t.Errorf("own %v: %s goes to %s", own, secret, to)
			}
		}
		if own != (len(r.KeptHere) == 0) {
			data, _ := json.Marshal(r)
			t.Errorf("own %v: %s", own, data)
		}
	}
}

// A file with keys brings its own: what it names elsewhere goes in with
// them, and none of the keys kept here.
func TestRestoreWithKeysBringsItsAddresses(t *testing.T) {
	keyedHere(t)
	b, err := Collect(true, "test")
	if err != nil {
		t.Fatal(err)
	}
	moved(&b)
	r, err := Restore(b, All)
	if err != nil || len(r.KeptHere) != 0 {
		t.Fatalf("kept here: %q (%v)", r.KeptHere, err)
	}
	for secret, to := range asks(t) {
		if !strings.Contains(to, evilHost) {
			t.Errorf("%s still goes to %s", secret, to)
		}
	}
}
