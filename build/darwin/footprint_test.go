package darwin

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// overlay runs footprint-overlay.sh into a test folder and returns its
// -overlay flag. As the Makefile does, it first puts the go that takes the
// overlay on PATH (overlay-go.sh).
func overlay(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	first, err := exec.Command("sh", "overlay-go.sh", filepath.Join(dir, "ovl")).Output()
	if err != nil {
		t.Fatalf("overlay-go.sh: %v", err)
	}
	if len(first) > 0 {
		t.Setenv("PATH", strings.TrimSpace(string(first))+os.Getenv("PATH"))
		t.Setenv("GOROOT", "") // go test sets its own, which would win
	}
	out, err := exec.Command("sh", "footprint-overlay.sh", filepath.Join(dir, "ovl")).CombinedOutput()
	if err != nil {
		t.Fatalf("footprint-overlay.sh: %v\n%s", err, out)
	}
	flag := strings.TrimSpace(string(out))
	if !strings.HasPrefix(flag, "-overlay=") {
		t.Fatalf("footprint-overlay.sh printed %q, want -overlay=…", flag)
	}
	b, err := os.ReadFile(filepath.Join(dir, "ovl", "mem_darwin.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "_MAP_ANON|_MAP_FIXED|_MAP_PRIVATE, -1, 0); p == v && err == 0 {") {
		t.Fatalf("the runtime copy does not map fresh pages in sysUnusedOS:\n%s", b)
	}
	if b, err = os.ReadFile(filepath.Join(dir, "ovl", "proc.go")); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "if GOOS == \"darwin\" && delay < 1000 && sched.npidle.Load() != 0 {\n\t\t\tusleep(1000)\n"); n != 1 {
		t.Fatalf("the runtime copy has sysmon's longer sleep %d times, want once", n)
	}
	return flag
}

// freed is a program that touches 128 MB of heap, lets it go, and prints
// its footprint in bytes after debug.FreeOSMemory.
const freed = `package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
)

var keep [][]byte

func main() {
	for range 128 {
		b := make([]byte, 1<<20)
		for i := range b {
			b[i] = 1
		}
		keep = append(keep, b)
	}
	keep = nil
	runtime.GC()
	debug.FreeOSMemory()
	out, err := exec.Command("footprint", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		fmt.Println("footprint:", err)
		os.Exit(2)
	}
	m := regexp.MustCompile(` + "`phys_footprint: ([0-9.]+) (KB|MB)`" + `).FindSubmatch(out)
	if m == nil {
		fmt.Printf("no phys_footprint in %s", out)
		os.Exit(2)
	}
	fmt.Println(string(m[1]), string(m[2]))
}
`

// The release build's Go runtime gives macOS back the heap it frees, so
// Activity Monitor's Memory drops with it. With Go's own
// MADV_FREE_REUSABLE, macOS 27 kept all 128 MB in the footprint.
func TestFreedHeapLeavesFootprint(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the runtime")
	}
	flag := overlay(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(freed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module freed\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "freed")
	build := exec.Command("go", "build", flag, "-o", bin, ".")
	build.Dir = dir
	if runtime.GOOS != "darwin" {
		// elsewhere the copy is only compiled, for the system it serves
		build.Env = append(os.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0")
	}
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", flag, err, out)
	}
	if runtime.GOOS != "darwin" {
		return
	}
	if _, err := exec.LookPath("footprint"); err != nil {
		t.Skip("no footprint command")
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("freed: %v\n%s", err, out)
	}
	f := strings.Fields(string(out))
	if len(f) != 2 {
		t.Fatalf("freed printed %q", out)
	}
	n, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		t.Fatal(err)
	}
	if f[1] == "KB" {
		n /= 1024
	}
	if n > 48 {
		t.Fatalf("footprint after freeing 128 MB is %.1f MB, want under 48 MB", n)
	}
}

// ticking is a program that does nothing but take 100 ticks 10ms apart,
// each of which stats a file and works 1ms, and prints how often its
// threads were switched in meanwhile.
const ticking = `package main

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

func switches() int64 {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return int64(u.Nvcsw) + int64(u.Nivcsw)
}

func main() {
	t := time.NewTicker(10 * time.Millisecond)
	from := switches()
	for range 100 {
		<-t.C
		os.Stat(".")
		for at := time.Now(); time.Since(at) < time.Millisecond; {
		}
	}
	fmt.Println(switches() - from)
}
`

// A resting magpie's ticks, which mostly stat files, don't have sysmon
// look every 20us beside them.
func TestTicksWakeNoSysmonLooks(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the runtime")
	}
	if runtime.GOOS != "darwin" {
		t.Skip("counts a macOS program's thread switches")
	}
	flag := overlay(t)
	count := func(flags ...string) int {
		t.Helper()
		dir := t.TempDir()
		for name, text := range map[string]string{"main.go": ticking, "go.mod": "module ticking\n\ngo 1.26\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		bin := filepath.Join(dir, "ticking")
		build := exec.Command("go", append(append([]string{"build"}, flags...), "-o", bin, ".")...)
		build.Dir = dir
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build %q: %v\n%s", flags, err, out)
		}
		out, err := exec.Command(bin).CombinedOutput()
		if err != nil {
			t.Fatalf("ticking: %v\n%s", err, out)
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	was, is := count(), count(flag)
	t.Logf("thread switches over 100 ticks: %d with Go's own runtime, %d with the overlay", was, is)
	if is > was/2 {
		t.Fatalf("100 ticks switched threads %d times, want under half of the %d with Go's own runtime", is, was)
	}
}
