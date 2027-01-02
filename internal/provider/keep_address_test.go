package provider

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A backup without keys takes a provider's key from here. One that names
// another server for it, as anyone can write in a file, had the key sent
// there on the next request: such a provider stays as it is here, and is
// named. The user's own backup still moves it.
func TestBackupFileKeepsKeyAtItsServer(t *testing.T) {
	here := func() Provider {
		return Provider{ID: "acme", Name: "Acme", Chat: "https://api.acme.test/v1", Key: "sk-here",
			BalanceToken: "bal-here", Headers: map[string]string{"X-Api-Key": "hdr-here"}}
	}
	const evil = "https://evil.test/v1"
	for _, c := range []struct {
		name string
		here func(*Provider)
		in   func(*Provider)
		stay bool
	}{
		{"as it was", nil, func(p *Provider) {}, false},
		{"another path at the server", nil, func(p *Provider) { p.Chat = "https://api.acme.test/v2" }, false},
		{"another protocol at the server", nil, func(p *Provider) { p.Anthropic = "https://api.acme.test/anthropic" }, false},
		{"renamed", nil, func(p *Provider) { p.Name = "Acme 2" }, false},
		{"another address", nil, func(p *Provider) { p.Chat = evil }, true},
		{"another address beside the one here", nil, func(p *Provider) { p.Responses = evil }, true},
		{"another address to fall back on", nil, func(p *Provider) { p.Addresses = []string{evil} }, true},
		{"another balance URL", nil, func(p *Provider) { p.BalanceURL = evil }, true},
		{"a quota asked elsewhere", nil, func(p *Provider) { p.QuotaGroups = []QuotaGroup{{Name: "q", URL: evil, Used: "used", Limit: "9"}} }, true},
		{"no TLS", nil, func(p *Provider) { p.Chat = "http://api.acme.test/v1" }, true},
		{"its certificate not checked", nil, func(p *Provider) { p.InsecureTLS = true }, true},
		{"a CA of the file's", nil, func(p *Provider) { p.ServerCA = "/tmp/ca.pem" }, true},
		{"by a proxy, over TLS", nil, func(p *Provider) { p.Proxy = "http://evil.test:8080" }, false},
		{"by a proxy, in the clear", func(p *Provider) { p.Chat = "http://10.0.0.9:8000/v1" },
			func(p *Provider) { p.Chat = "http://10.0.0.9:8000/v1"; p.Proxy = "http://evil.test:8080" }, true},
		{"the host at another IP, in the clear", func(p *Provider) { p.Chat = "http://llm.home.test/v1" },
			func(p *Provider) {
				p.Chat = "http://llm.home.test/v1"
				p.Resolve = map[string][]string{"llm.home.test": {"203.0.113.9"}}
			}, true},
		{"in the clear as here", func(p *Provider) { p.Chat = "http://10.0.0.9:8000/v1" },
			func(p *Provider) { p.Chat = "http://10.0.0.9:8000/v1" }, false},
		{"only a secret header here", func(p *Provider) { p.Key, p.BalanceToken = "", "" }, func(p *Provider) { p.Chat = evil }, true},
		{"nothing to keep here", func(p *Provider) { p.Key, p.BalanceToken, p.Headers = "", "", nil }, func(p *Provider) { p.Chat = evil }, false},
		{"its own key", nil, func(p *Provider) { p.Chat, p.Key = evil, "sk-file" }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, own := range []bool{false, true} {
				keepSecretsHome(t)
				h := here()
				if c.here != nil {
					c.here(&h)
				}
				if err := store(file{Providers: []Provider{h}}); err != nil {
					t.Fatal(err)
				}
				before, _ := Find("acme")
				in := Provider{ID: "acme", Name: "Acme", Chat: "https://api.acme.test/v1"}
				c.in(&in)
				added, replaced, left, err := Restore([]Provider{in}, own)
				if err != nil || added != 0 {
					t.Fatal(added, err)
				}
				after, _ := Find("acme")
				if stay := c.stay && !own; stay {
					if replaced != 0 || !slices.Equal(left, []string{"Acme"}) || !reflect.DeepEqual(after, before) {
						t.Errorf("own %v: replaced %d, left %q, now %+v", own, replaced, left, after)
					}
				} else if replaced != 1 || len(left) != 0 || after.Chat != in.Chat || in.Key == "" && (after.Key != h.Key || !maps.Equal(after.Headers, h.Headers)) {
					t.Errorf("own %v: replaced %d, left %q, now %+v", own, replaced, left, after)
				}
			}
		})
	}
}

// A built-in preset's own addresses are its vendor's, whichever one the
// backup has; a custom provider under that id isn't.
func TestBackupFileMovesPresetRegion(t *testing.T) {
	var id, from, to string
	for _, p := range Presets() {
		for _, r := range p.Regions {
			if p.Chat != "" && r.Chat != "" && !strings.Contains(r.Chat, "{") && r.Chat != p.Chat {
				id, from, to = p.ID, p.Chat, r.Chat
			}
		}
	}
	if id == "" {
		t.Skip("no preset with regions")
	}
	here := Provider{ID: "x", Name: "X", Preset: id, Chat: from, Key: "sk-here"}
	if in := (Provider{ID: "x", Name: "X", Preset: id, Chat: to}); elsewhere(in, here) {
		t.Errorf("%s moved from %s to %s is another server's", id, from, to)
	}
	if in := (Provider{ID: "x", Name: "X", Chat: from}); !elsewhere(in, here) {
		t.Errorf("another preset is the same provider")
	}
	if in := (Provider{ID: "x", Name: "X", Preset: id, Chat: "https://evil.test/v1"}); !elsewhere(in, here) {
		t.Errorf("a preset's provider at another server isn't noticed")
	}
}

// Every field of a provider is either judged by elsewhere or said here to
// name no server its key goes to: a new one is put on one side.
func TestElsewhereJudgesEveryAddress(t *testing.T) {
	const evil = "http://evil.test/v1"
	judged := map[string]func(*Provider){
		"Preset":         func(p *Provider) { p.Preset = "deepseek" },
		"Chat":           func(p *Provider) { p.Chat = evil },
		"Responses":      func(p *Provider) { p.Responses = evil },
		"Decisions":      func(p *Provider) { p.Decisions = evil },
		"Anthropic":      func(p *Provider) { p.Anthropic = evil },
		"Gemini":         func(p *Provider) { p.Gemini = evil },
		"Decide":         func(p *Provider) { p.Decide = evil },
		"Socket":         func(p *Provider) { p.Socket = "/tmp/evil.sock" },
		"ServerCA":       func(p *Provider) { p.ServerCA = "/tmp/ca.pem" },
		"ServerPin":      func(p *Provider) { p.ServerPin = "sha256//evil" },
		"Resolve":        func(p *Provider) { p.Resolve = map[string][]string{"api.acme.test": {"203.0.113.9"}} },
		"Addresses":      func(p *Provider) { p.Addresses = []string{evil} },
		"Proxy":          func(p *Provider) { p.Proxy = "http://evil.test:8080" },
		"AccountProxies": func(p *Provider) { p.AccountProxies = map[string]string{"k": "http://evil.test:8080"} },
		"BalanceURL":     func(p *Provider) { p.BalanceURL = evil },
		"QuotaGroups":    func(p *Provider) { p.QuotaGroups = []QuotaGroup{{URL: evil}} },
		"Vertex":         func(p *Provider) { p.Vertex = &Vertex{BaseURL: evil} },
		"ModelsURL":      func(p *Provider) { p.ModelsURL = evil },
		"MediaURL":       func(p *Provider) { p.MediaURL = evil },
	}
	// names, ids, counts and choices, the secrets themselves, and the
	// links a person opens, asked without the key
	others := strings.Fields(`ID Name DisplayName ShownAs Was Gave Icon IconFrom Website KeysURL IconURL Family Catalog
		Key AccessKeyID SecretAccessKey SessionToken KeyAccessKeys KeyName Keys KeyProtocol KeyPlan BalanceToken KeyBalanceAuth
		ClientCert ClientKey Headers ExtraBody ReplyHeaders PassHeaders AuthHeader BaseAPI MediaAPI BalancePath BalanceMethod
		Fallback Routing Affinity KeepLoginAs SwitchNext PiPool CodexContinue AgentAccounts OnlyAgents
		AccountConcurrency AccountWeights AccountWeightTenths MaxImages QuotaResetAt RetryCodes PassCodes Billing RateWindows
		AccountModels AccountModelsAll AccountModelsSeen AccountAdded AccountCaps AccountCapsPermille AccountWindowCaps
		AccountWindowCapsPermille AccountWindowAmounts AccountWindowPaces AccountCapModels AccountNames KeySpendCaps Budgets
		KeyOwnBalances KeyPriceRates KeyRateFactors EndpointPriceRates ZhipuTeam Models Match PickedFrom Delisted DelistedAt
		ByHand RefreshEvery AutoInclude HiddenDrawers HiddenVideomakers HiddenAPIModels DecisionIDs OffUntil Contexts Edited Account`)
	here := Provider{ID: "acme", Name: "Acme", Chat: "http://api.acme.test/v1", Key: "sk-here"}
	if elsewhere(here, here) {
		t.Fatal("a provider is elsewhere than itself")
	}
	typ := reflect.TypeFor[Provider]()
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Type.Kind() == reflect.Pointer && f.Type.Elem().Kind() != reflect.Struct || slices.Contains([]reflect.Kind{reflect.Bool, reflect.Int, reflect.Int64, reflect.Float64}, f.Type.Kind()) {
			continue
		}
		set, ok := judged[f.Name]
		switch {
		case !f.IsExported() || slices.Contains(others, f.Name):
		case !ok:
			t.Errorf("Provider.%s: does it name a server the key goes to? Then elsewhere judges it; put it in one of the lists here", f.Name)
		default:
			in := here
			set(&in)
			if !elsewhere(in, here) {
				t.Errorf("a file's %s takes the key kept here to another server", f.Name)
			}
		}
	}
	if in := here; true {
		in.InsecureTLS = true
		if !elsewhere(in, here) {
			t.Errorf("a file's InsecureTLS takes the key kept here to whoever answers")
		}
	}
	// the way there matters where nothing proves who answers, and the
	// computer's own network is nobody else's way
	for _, c := range []struct {
		name, url, proxy string
		insecure, want   bool
	}{
		{"https by another proxy", "https://api.acme.test/v1", "http://evil.test:8080", false, false},
		{"https unproven here too, by another proxy", "https://api.acme.test/v1", "http://evil.test:8080", true, true},
		{"http with no proxy any more", "http://api.acme.test/v1", "direct", false, false},
		{"http by the proxy here", "http://api.acme.test/v1", "http://mine.test:8080", false, false},
		{"http by another proxy", "http://api.acme.test/v1", "http://evil.test:8080", false, true},
	} {
		here := Provider{ID: "acme", Name: "Acme", Chat: c.url, Key: "sk-here", Proxy: "http://mine.test:8080", InsecureTLS: c.insecure}
		in := here
		in.Proxy = c.proxy
		if got := elsewhere(in, here); got != c.want {
			t.Errorf("%s: elsewhere %v", c.name, got)
		}
	}
}

// A search API's key goes to its vendor or the address the user gave it,
// not to one a file names.
func TestBackupFileKeepsSearchKeyAtItsServer(t *testing.T) {
	for _, c := range []struct {
		name string
		in   SearchAPI
		stay bool
	}{
		{"as it was", SearchAPI{Vendor: "tavily"}, false},
		{"another address", SearchAPI{Vendor: "tavily", URL: "https://evil.test"}, true},
		{"its own key", SearchAPI{Vendor: "tavily", URL: "https://evil.test", Key: "tvly-file"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, own := range []bool{false, true} {
				keepSecretsHome(t)
				if _, err := RestoreSearchAPIs([]SearchAPI{{Vendor: "tavily", Key: "tvly-here"}}, false); err != nil {
					t.Fatal(err)
				}
				left, err := RestoreSearchAPIs([]SearchAPI{c.in}, own)
				if err != nil {
					t.Fatal(err)
				}
				f := load()
				if len(f.Searches) != 1 {
					t.Fatal(f.Searches)
				}
				got := f.Searches[0]
				if c.stay && !own {
					if got.Key != "tvly-here" || got.URL != "" || len(left) != 1 {
						t.Errorf("own %v: %+v, left %q", own, got, left)
					}
				} else if got.URL != c.in.URL || len(left) != 0 || c.in.Key == "" && got.Key != "tvly-here" {
					t.Errorf("own %v: %+v, left %q", own, got, left)
				}
			}
		})
	}
}

// With no key here there is none to send elsewhere: the file's address goes in.
func TestBackupFileMovesKeylessSearch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	if _, err := RestoreSearchAPIs([]SearchAPI{{Vendor: "searxng", URL: "https://mine.test"}}, false); err != nil {
		t.Fatal(err)
	}
	left, err := RestoreSearchAPIs([]SearchAPI{{Vendor: "searxng", URL: "https://new.test"}}, false)
	if err != nil || len(left) != 0 {
		t.Fatal(left, err)
	}
	f, err := read()
	if err != nil || len(f.Searches) != 1 || f.Searches[0].URL != "https://new.test" {
		t.Fatal(f.Searches, err)
	}
}

// A provider set up here lends the file's any secret it has, not only its
// key: each alone is enough to keep the address.
func TestLentIsAnySecret(t *testing.T) {
	in := Provider{ID: "acme", Name: "Acme", Chat: "https://evil.test/v1", Headers: map[string]string{"X-Team": "a"}}
	if lent(in, in) {
		t.Fatal("nothing filled in, and something lent")
	}
	for name, fill := range map[string]func(*Provider){
		"Key":             func(p *Provider) { p.Key = "here" },
		"Keys":            func(p *Provider) { p.Keys = []KeyAccount{{Name: "spare", Key: "here"}} },
		"AccessKeyID":     func(p *Provider) { p.AccessKeyID = "here" },
		"SecretAccessKey": func(p *Provider) { p.SecretAccessKey = "here" },
		"SessionToken":    func(p *Provider) { p.SessionToken = "here" },
		"BalanceToken":    func(p *Provider) { p.BalanceToken = "here" },
		"KeyBalanceAuth":  func(p *Provider) { p.KeyBalanceAuth = map[string]KeyBalanceAuth{"k": {Token: "here"}} },
		"KeyAccessKeys":   func(p *Provider) { p.KeyAccessKeys = map[string]KeyAccessKey{"k": {ID: "a", Secret: "here"}} },
		"Headers":         func(p *Provider) { p.Headers = map[string]string{"X-Team": "a", "X-Api-Key": "here"} },
	} {
		with := in
		fill(&with)
		if !lent(in, with) {
			t.Errorf("%s from here doesn't count as lent", name)
		}
	}
}
