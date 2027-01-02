package redirect

import "testing"

func TestSameServer(t *testing.T) {
	for _, c := range []struct {
		from, to string
		want     bool
	}{
		{"https://api.example.com/v1", "https://api.example.com/v2/chat", true},
		{"https://api.example.com/v1", "https://API.example.com:443/v1/", true},
		{" https://api.example.com/v1/ ", "https://api.example.com/v1", true},
		{"socks5://10.0.0.1:1080", "socks5://10.0.0.1:1080", true},
		{"https://api.example.com/v1", "https://api.example.com.evil.test/v1", false},
		{"https://api.example.com/v1", "https://api.example.com@evil.test/v1", false},
		{"https://api.example.com/v1", "https://api.example.com:8443/v1", false},
		{"https://api.example.com/v1", "http://api.example.com/v1", false},
		{"https://api.example.com/v1", "", false},
		{"", "https://api.example.com/v1", false},
		{"", "", true},
		{"https://api.example.com/v1", "https://[bad", false},
		{"socks5://10.0.0.1:1080", "socks5://10.0.0.2:1080", false},
	} {
		if got := SameServer(c.from, c.to); got != c.want {
			t.Errorf("SameServer(%q, %q) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}
