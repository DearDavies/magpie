package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// pipePass gives the next secret() the passphrase, as a pipe would.
func pipePass(t *testing.T, pass string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	w.WriteString(pass + "\n")
	w.Close()
	was := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = was; r.Close() })
}

// GenevaVelm7852 on X: magpie backup --no-mcp leaves the MCP servers
// out, and magpie restore --no-skills keeps this computer's skills.
func TestBackupRestoreLibraryPartsCLI(t *testing.T) {
	cliHome(t)
	library.SaveServer("", library.Server{Name: "notes", Transport: "stdio", Command: "/usr/local/bin/notes-mcp"})
	if _, err := library.CreateSkill("pdf", "Read PDFs.", nil); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	noMCP, whole := filepath.Join(dir, "no-mcp.magpie"), filepath.Join(dir, "whole.magpie")
	pipePass(t, "pw")
	if err := backupCmd([]string{"--no-usage", "--no-mcp", noMCP}); err != nil {
		t.Fatal(err)
	}
	pipePass(t, "pw")
	if err := backupCmd([]string{"--no-usage", whole}); err != nil {
		t.Fatal(err)
	}

	cliHome(t) // another computer, with a server and a skill of its own
	library.SaveServer("", library.Server{Name: "paint", Transport: "stdio", Command: `C:\tools\paint-mcp.exe`})
	if _, err := library.CreateSkill("mine", "Mine.", nil); err != nil {
		t.Fatal(err)
	}
	names := func() []string {
		t.Helper()
		l, err := library.Collect()
		if err != nil || l == nil {
			t.Fatal(l, err)
		}
		var out []string
		for _, s := range l.MCP {
			out = append(out, s.Name)
		}
		for _, s := range l.Skills {
			out = append(out, "skill:"+s.Name)
		}
		slices.Sort(out)
		return out
	}
	pipePass(t, "pw")
	if err := restoreCmd([]string{noMCP}); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"paint", "skill:pdf"}) {
		t.Fatalf("after restoring one made --no-mcp: %v", got)
	}
	if _, err := library.CreateSkill("mine", "Mine.", nil); err != nil {
		t.Fatal(err)
	}
	pipePass(t, "pw")
	if err := restoreCmd([]string{"--no-skills", whole}); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"notes", "skill:mine", "skill:pdf"}) {
		t.Fatalf("after restoring a whole one --no-skills: %v", got)
	}
}

// EKvan on Discord: magpie restore on the computer sharing magpie keeps
// the gateway keys made there, which another computer's remote-magpie
// provider may send; the backup's keys come in beside them.
func TestRestoreCLIKeepsGatewayKeysHere(t *testing.T) {
	cliHome(t)
	there, err := access.Update("add-key", access.Change{Name: "Laptop"})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "there.magpie")
	pipePass(t, "pw")
	if err := backupCmd([]string{"--no-usage", file}); err != nil {
		t.Fatal(err)
	}
	cliHome(t) // the computer sharing magpie
	if err := access.ConfigureLAN(true, false); err != nil {
		t.Fatal(err)
	}
	def := settings.Load().LANKey
	mine, err := access.Update("add-key", access.Change{Name: "Remote"})
	if err != nil {
		t.Fatal(err)
	}
	pipePass(t, "pw")
	if err := restoreCmd([]string{file}); err != nil {
		t.Fatal(err)
	}
	for what, k := range map[string]string{"the backup's key": there, "this computer's key": mine, "this computer's default key": def} {
		if _, ok := access.Authenticate(k); !ok {
			t.Errorf("%s is no longer let in", what)
		}
	}
}

// magpie restore names the plugins that aren't here and asks once on a
// terminal; --plugins and --no-plugins answer without it, and with no
// terminal and no flag none is installed and the restore says so.
func TestRestoreAsksForPluginsCLI(t *testing.T) {
	list := func(body string) {
		t.Helper()
		if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(settings.Dir(), "plugins.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cliHome(t)
	// a name npm can't have fails its install before anything is fetched
	list(`{"plugins":[{"spec":"NOT A\u001b[31m\nPACKAGE\u202e"},{"spec":"/Users/me/my-plugin"}]}`)
	const named = `"NOT A\x1b[31m\nPACKAGE\u202e"` // on one line, with nothing a terminal acts on
	file := filepath.Join(t.TempDir(), "b.magpie")
	pipePass(t, "pw")
	out, err := captureStdout(t, func() error { return backupCmd([]string{"--no-usage", file}) })
	if err != nil || !strings.Contains(out, "Plugins added from a folder or file aren't in the backup: my-plugin. To use them on another computer") {
		t.Fatalf("backup: %v\n%s", err, out)
	}

	cliHome(t) // another computer
	list(`{"plugins":[]}`)
	terminal := false
	was := promptTerminal
	promptTerminal = func(int) bool { return terminal }
	t.Cleanup(func() { promptTerminal = was })
	const question = "Install them? [Y/n]"
	for _, c := range []struct {
		name     string
		terminal bool
		args     []string
		answer   []string
		asks     bool
		installs bool
	}{
		{"no terminal", false, nil, nil, false, false},
		{"no terminal, --plugins", false, []string{"--plugins"}, nil, false, true},
		{"enter", true, nil, []string{""}, true, true},
		{"yes", true, nil, []string{"y"}, true, true},
		{"no", true, nil, []string{"n"}, true, false},
		{"nothing typed", true, nil, nil, true, false},
		{"--plugins", true, []string{"--plugins"}, nil, false, true},
		{"--no-plugins", true, []string{"--no-plugins"}, nil, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			terminal = c.terminal
			piped(t, append([]string{"pw"}, c.answer...)...)
			out, err := captureStdout(t, func() error { return restoreCmd(append(c.args, file)) })
			if err != nil {
				t.Fatal(err)
			}
			listed := strings.Contains(out, "  · "+named+"\nInstall them? [Y/n]")
			tried := strings.Contains(out, "Couldn't add the plugin "+named+": ")
			skipped := strings.Contains(out, "Plugins not installed: "+named+". To install them, run it again with --plugins")
			if strings.Contains(out, question) != c.asks || listed != c.asks || tried != c.installs || skipped == c.installs {
				t.Fatalf("asked %v, installed %v, want %v and %v:\n%s", listed, tried, c.asks, c.installs, out)
			}
			if !strings.Contains(out, "aren't in the backup: my-plugin. To use them here") {
				t.Fatalf("the plugin left out isn't named:\n%s", out)
			}
			if strings.ContainsAny(out, "\x1b\u202e") {
				t.Fatalf("a plugin's name is printed as it is in the file: %q", out)
			}
		})
	}
}

// A backup file with no keys that has another address for a provider set up
// here leaves it as it is, and magpie restore names it; one at the same
// server comes in and keeps the key here.
func TestRestoreCLINamesWhatKeptItsAddress(t *testing.T) {
	files := func(acme string) string {
		t.Helper()
		cliHome(t)
		for _, p := range []provider.Provider{
			{ID: "acme", Name: "Acme", Chat: acme, Key: "sk-there"},
			{ID: "beta", Name: "Beta", Chat: "https://beta.example/v2", Key: "sk-there"},
		} {
			if err := provider.Save(p); err != nil {
				t.Fatal(err)
			}
		}
		file := filepath.Join(t.TempDir(), "there.magpie")
		pipePass(t, "pw")
		if err := backupCmd([]string{"--no-keys", "--no-usage", file}); err != nil {
			t.Fatal(err)
		}
		cliHome(t)
		for _, p := range []provider.Provider{
			{ID: "acme", Name: "Acme", Chat: "https://acme.example/v1", Key: "sk-here"},
			{ID: "beta", Name: "Beta", Chat: "https://beta.example/v1", Key: "sk-here"},
		} {
			if err := provider.Save(p); err != nil {
				t.Fatal(err)
			}
		}
		return file
	}
	const said = "Not changed: Acme. The backup has another address for these and no key"
	for _, c := range []struct{ name, there, want string }{
		{"another server", "https://elsewhere.example/v1", "https://acme.example/v1"},
		{"the same server", "https://acme.example/v2", "https://acme.example/v2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := files(c.there)
			pipePass(t, "pw")
			out, err := captureStdout(t, func() error { return restoreCmd([]string{file}) })
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, said) != (c.want != c.there) {
				t.Errorf("said:\n%s", out)
			}
			acme, _ := provider.Find("acme")
			beta, _ := provider.Find("beta")
			if acme.Chat != c.want || acme.Key != "sk-here" {
				t.Errorf("acme at %s with %q, want %s with the key here", acme.Chat, acme.Key, c.want)
			}
			if beta.Chat != "https://beta.example/v2" || beta.Key != "sk-here" {
				t.Errorf("beta at %s with %q", beta.Chat, beta.Key)
			}
		})
	}
}
