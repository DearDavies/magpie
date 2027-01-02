package provider

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/redirect"
)

// keyElsewhere says p, a provider a backup file brings, would take a secret
// kept here to a server it was never for: with is p filled with here's
// secrets (KeepSecrets), and p asks at a server here doesn't. Anyone can
// write a backup file, and one that left a provider's key out and named
// another address for it had the key sent there.
func keyElsewhere(p, with, here Provider) bool {
	return lent(p, with) && elsewhere(normalize(p), normalize(here))
}

// lent says with, p filled from here, has a secret p came without.
func lent(p, with Provider) bool {
	return p.Key != with.Key || !reflect.DeepEqual(p.Keys, with.Keys) ||
		p.AccessKeyID != with.AccessKeyID || p.SecretAccessKey != with.SecretAccessKey || p.SessionToken != with.SessionToken ||
		p.BalanceToken != with.BalanceToken ||
		len(p.KeyBalanceAuth) != len(with.KeyBalanceAuth) || len(p.KeyAccessKeys) != len(with.KeyAccessKeys) ||
		!maps.Equal(p.Headers, with.Headers)
}

// elsewhere says in, normalized as here is, sends what it is asked with to
// a server here doesn't, or takes another's word for which server it is.
func elsewhere(in, here Provider) bool {
	if in.Preset != here.Preset {
		return true // a preset's keys go to its vendor's servers, whatever the addresses
	}
	if in.Socket != "" && in.Socket != here.Socket {
		return true
	}
	known := append(here.keyAddresses(), presetAddresses(here.Preset)...)
	asks := in.keyAddresses()
	for _, u := range asks {
		if !slices.ContainsFunc(known, func(k string) bool { return redirect.SameServer(k, u) }) {
			return true
		}
	}
	if in.InsecureTLS && !here.InsecureTLS || in.ServerCA != "" && in.ServerCA != here.ServerCA || in.ServerPin != "" && in.ServerPin != here.ServerPin {
		return true // an impostor at the same address would be taken for it
	}
	// where nothing proves which server answers, the way there decides it
	unproven := in.InsecureTLS || slices.ContainsFunc(asks, func(u string) bool {
		return !strings.HasPrefix(strings.ToLower(u), "https://")
	})
	return unproven && otherWay(in, here)
}

// otherWay says in's requests go by a proxy, or to an IP, here's don't.
func otherWay(in, here Provider) bool {
	other := func(to, from string) bool { return to != "" && to != "direct" && to != from }
	if other(in.Proxy, here.Proxy) {
		return true
	}
	for acct, to := range in.AccountProxies {
		if other(to, here.AccountProxies[acct]) {
			return true
		}
	}
	for host, ips := range in.Resolve {
		for _, ip := range ips {
			if !slices.Contains(here.Resolve[host], ip) {
				return true
			}
		}
	}
	return false
}

// keyAddresses are the addresses p sends its key or its headers to.
func (p Provider) keyAddresses() []string {
	us := []string{p.Chat, p.Responses, p.Decisions, p.Anthropic, p.Gemini, p.Decide, p.MediaURL, p.ModelsURL, p.BalanceURL}
	us = append(us, p.Addresses...)
	for _, g := range p.QuotaGroups {
		us = append(us, g.URL)
	}
	if p.Vertex != nil {
		us = append(us, p.Vertex.BaseURL)
	}
	return typed(us)
}

// presetAddresses are the addresses a built-in preset's vendor serves it at.
func presetAddresses(id string) []string {
	pr := builtinPreset(id)
	if pr == nil {
		return nil
	}
	us := []string{pr.Chat, pr.Responses, pr.Anthropic, pr.Decide}
	for _, r := range pr.Regions {
		us = append(us, r.Chat, r.Responses, r.Anthropic, r.Decide)
	}
	return typed(us)
}

// typed is us trimmed, without the empty ones.
func typed(us []string) []string {
	var out []string
	for _, u := range us {
		if u = strings.TrimSpace(u); u != "" {
			out = append(out, u)
		}
	}
	return out
}
