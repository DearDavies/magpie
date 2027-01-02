#!/bin/sh
# footprint-overlay.sh <dir>: writes <dir>/overlay.json and copies of two
# of Go's runtime files, and prints the -overlay flag that builds magpie
# with them.
#
# mem_darwin.go gives the heap pages Go lets go back in a way macOS takes
# out of the process's footprint.
#
# Go lets a free heap page go with madvise(MADV_FREE_REUSABLE). On macOS
# 27 the page stays in phys_footprint, the number Activity Monitor shows
# as Memory, until the system is short of memory: an idle magpie showed
# ~98 MB of which ~69 MB was heap Go had already given back. A fresh
# anonymous mapping over the same range (mmap MAP_FIXED, as sysFaultOS
# does with PROT_NONE) drops the pages at once and keeps the range
# mapped read-write, so Go's next use of it finds zeroed memory, which
# needZeroAfterSysUnusedOS already has Go expect.
#
# proc.go has sysmon, the runtime's watcher thread, look less often on
# macOS while a P is idle. A system call wakes it from its long sleep, and
# from then on it looks every 20us for as long as anything runs: a tick
# that stats one file and works 1ms had ~30 thread switches instead of ~6,
# and magpie's ticks at rest mostly stat files. What it looks for that
# soon is a P held by a system call while every other P is busy. With one
# idle, goroutines waiting on that P are taken over by the idle one, and
# retake leaves a P with none waiting alone for 10ms; sysmon's other jobs
# (ending a goroutine's turn, polling the network) are due after 10ms too.
# So with an idle P it sleeps 1ms at least, and with none as Go has it.
set -eu
dir=$1
src="$(go env GOROOT)/src/runtime/mem_darwin.go"
proc="$(go env GOROOT)/src/runtime/proc.go"
mkdir -p "$dir"
awk '
/^func sysUnusedOS\(v unsafe.Pointer, n uintptr\) \{$/ { print; inside = 1; next }
inside && /^}$/ {
	print "\t// magpie (build/darwin/footprint-overlay.sh): a fresh mapping, so the"
	print "\t// pages leave the footprint now, not when macOS is short of memory"
	print "\tif p, err := mmap(v, n, _PROT_READ|_PROT_WRITE, _MAP_ANON|_MAP_FIXED|_MAP_PRIVATE, -1, 0); p == v && err == 0 {"
	print "\t\treturn"
	print "\t}"
	print "\tmadvise(v, n, _MADV_FREE_REUSABLE)"
	print; inside = 0; done = 1; next
}
inside { next }
{ print }
END { if (!done) exit 3 }
' "$src" > "$dir/mem_darwin.go" || {
	echo "footprint-overlay.sh: sysUnusedOS not found in $src" >&2
	exit 1
}
awk '
/^func sysmon\(\) \{$/ { inside = 1 }
inside && /^\t\tusleep\(delay\)$/ {
	print "\t\t// magpie (build/darwin/footprint-overlay.sh): no 20us looks while a P"
	print "\t\t// is idle, each of them wakes the CPU"
	print "\t\tif GOOS == \"darwin\" && delay < 1000 && sched.npidle.Load() != 0 {"
	print "\t\t\tusleep(1000)"
	print "\t\t} else {"
	print "\t\t\tusleep(delay)"
	print "\t\t}"
	done++; next
}
inside && /^}$/ { inside = 0 }
{ print }
END { if (done != 1) exit 3 }
' "$proc" > "$dir/proc.go" || {
	echo "footprint-overlay.sh: sysmon's usleep not found in $proc" >&2
	exit 1
}
out="$(cd "$dir" && pwd)"
printf '{"Replace":{"%s":"%s","%s":"%s"}}\n' "$src" "$out/mem_darwin.go" "$proc" "$out/proc.go" > "$out/overlay.json"
echo "-overlay=$out/overlay.json"
