package library

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A file without keys takes an MCP server's from here. One that names
// another address for the server had them sent there: the server then stays
// as it is here, and is named.
func TestFileKeepsServerSecretsAtTheirAddress(t *testing.T) {
	secret := func(k string) bool {
		return strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "client_secret")
	}
	const url, evil = "https://mcp.acme.test/mcp", "https://evil.test/mcp"
	auth := func(v string) map[string]string { return map[string]string{"Authorization": v, "X-Team": "a"} }
	for _, c := range []struct {
		name string
		here Server
		in   string
		stay bool
	}{
		{"as it was", Server{URL: url, Headers: auth("Bearer here")}, url, false},
		{"another path at the server", Server{URL: url, Headers: auth("Bearer here")}, "https://mcp.acme.test/v2/mcp", false},
		{"a header", Server{URL: url, Headers: auth("Bearer here")}, evil, true},
		{"an account's header", Server{URL: url, Accounts: []Account{{ID: "1", Name: "w", Headers: auth("Bearer here")}}}, evil, true},
		{"its app's secret", Server{URL: url, OAuth: &OAuthApp{ClientID: "app", ClientSecret: "here"}}, evil, true},
		{"no secret here", Server{URL: url, Headers: map[string]string{"X-Team": "a"}}, evil, false},
		{"nothing at all here", Server{URL: url}, evil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := c.here
			h.Name, h.Transport = "web", "http"
			have := &Bundle{MCP: []*Server{&h}}
			s := h
			var file Bundle // through JSON, as a file carries it
			if err := json.Unmarshal([]byte(mustJSON(t, Bundle{MCP: []*Server{&s}})), &file); err != nil {
				t.Fatal(err)
			}
			file.WithoutSecrets(secret)
			if strings.Contains(mustJSON(t, file), "here\"") {
				t.Fatalf("the file carries a secret: %s", mustJSON(t, file))
			}
			file.MCP[0].URL = c.in
			asCame := mustJSON(t, file)
			out, left := file.KeepElsewhere(have, secret)
			if mustJSON(t, file) != asCame {
				t.Errorf("the file's own bundle was changed: %s", mustJSON(t, file))
			}
			got := out.WithSecrets(have, secret).MCP[0]
			if c.stay {
				if !slices.Equal(left, []string{"web"}) || !reflect.DeepEqual(*got, h) {
					t.Errorf("left %q, now %s", left, mustJSON(t, got))
				}
				return
			}
			want := h
			want.URL = c.in
			if len(left) != 0 || mustJSON(t, got) != mustJSON(t, want) {
				t.Errorf("left %q, now %s", left, mustJSON(t, got))
			}
		})
	}
	// one the file adds, and a library with nothing in it
	file := &Bundle{MCP: []*Server{{Name: "new", Transport: "http", URL: evil}}}
	for _, have := range []*Bundle{nil, {}, {MCP: []*Server{{Name: "web", URL: url, Headers: auth("Bearer here")}}}} {
		if out, left := file.KeepElsewhere(have, secret); len(left) != 0 || len(out.MCP) != 1 || out.MCP[0].URL != evil {
			t.Errorf("a new server: left %q, now %s", left, mustJSON(t, out))
		}
	}
	// one started by a command has no address to send a secret to: the
	// file's goes in
	here := &Bundle{MCP: []*Server{{Name: "web", URL: url, Headers: auth("Bearer here")}}}
	file = &Bundle{MCP: []*Server{{Name: "web", Transport: "stdio", Command: "web-mcp", Headers: auth("")}}}
	if out, left := file.KeepElsewhere(here, secret); len(left) != 0 || out.MCP[0].Command != "web-mcp" {
		t.Errorf("a command: left %q, now %s", left, mustJSON(t, out))
	}
}
