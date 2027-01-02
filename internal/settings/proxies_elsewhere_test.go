package settings

import (
	"slices"
	"testing"
)

// A saved proxy's login stays with the proxy it was typed for: a backup
// without passwords that names another server for it, or another SSH host
// key, leaves the one here as it is.
func TestProxiesElsewhere(t *testing.T) {
	cur := []NamedProxy{
		{ID: "a", Name: "A", URL: "http://proxy.test:8080", User: "me", Pass: "pw-here"},
		{ID: "b", Name: "B", URL: "ssh://box.test:22", User: "me", Key: "key-here", HostKey: "SHA256:here"},
		{ID: "c", Name: "C", URL: "http://open.test:8080"},
		{ID: "e", Name: "E", URL: " bare.test:8080", User: "me", Pass: "pw-here"},
	}
	for _, c := range []struct {
		name string
		in   NamedProxy
		stay string
	}{
		{"as it was", NamedProxy{ID: "a", Name: "A", URL: "http://proxy.test:8080", User: "me"}, ""},
		{"written without its scheme", NamedProxy{ID: "a", Name: "A", URL: "proxy.test:8080", User: "me"}, ""},
		{"renamed", NamedProxy{ID: "a", Name: "Mine", URL: "http://proxy.test:8080", User: "me"}, ""},
		{"another server", NamedProxy{ID: "a", Name: "A", URL: "http://evil.test:8080", User: "me"}, "A"},
		{"another port", NamedProxy{ID: "a", Name: "A", URL: "http://proxy.test:9999", User: "me"}, "A"},
		{"ssh as it was", NamedProxy{ID: "b", Name: "B", URL: "ssh://box.test:22", User: "me", HostKey: "SHA256:here"}, ""},
		{"another host key", NamedProxy{ID: "b", Name: "B", URL: "ssh://box.test:22", User: "me", HostKey: "SHA256:evil"}, "B"},
		{"no login here", NamedProxy{ID: "c", Name: "C", URL: "http://evil.test:8080"}, ""},
		{"kept here without its scheme", NamedProxy{ID: "e", Name: "E", URL: "http://bare.test:8080", User: "me"}, ""},
		{"that one at another server", NamedProxy{ID: "e", Name: "E", URL: "evil.test:8080", User: "me"}, "E"},
		{"one not here", NamedProxy{ID: "d", Name: "D", URL: "http://new.test:8080"}, ""},
	} {
		rest, left := ProxiesElsewhere(cur, []NamedProxy{c.in})
		if c.stay != "" && (len(rest) != 0 || !slices.Equal(left, []string{c.stay})) ||
			c.stay == "" && (len(rest) != 1 || rest[0].URL != c.in.URL || len(left) != 0) {
			t.Errorf("%s: brings %+v, leaves %q", c.name, rest, left)
		}
	}
}
