package file

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(s)
	f.Close()
}

func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func TestDiscover(t *testing.T) {
	dir := t.TempDir()
	long := "monitoring-alert-router_alertrouter"
	short := long[:tagLimit]
	write(t, filepath.Join(dir, "shop_api", "shop_api.log"), "x\n")
	write(t, filepath.Join(dir, "shop_api", "shop_api.log.1.gz"), "x\n")
	write(t, filepath.Join(dir, long, long+".log"), "x\n")
	write(t, filepath.Join(dir, short, short+".log"), "x\n")
	write(t, filepath.Join(dir, "0123456789ab", "0123456789ab.log"), "x\n")
	write(t, filepath.Join(dir, "outside.log"), "secret\n")
	os.Mkdir(filepath.Join(dir, "evil"), 0o755)
	os.Symlink(filepath.Join(dir, "outside.log"), filepath.Join(dir, "evil", "evil.log"))
	os.Symlink(filepath.Join(dir, "shop_api"), filepath.Join(dir, "linked"))

	sc, err := Discover(openRoot(t, dir), false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, tg := range sc.Targets {
		got[tg.Path] = tg.Service
	}
	want := map[string]string{
		"shop_api/shop_api.log":      "shop_api",
		long + "/" + long + ".log":   long,
		short + "/" + short + ".log": long,
	}
	if len(got) != len(want) {
		t.Fatalf("targets = %v", got)
	}
	for p, s := range want {
		if got[p] != s {
			t.Errorf("%s -> %q, want %q", p, got[p], s)
		}
	}
	if sc.IDDirs != 1 || sc.Services != 2 {
		t.Errorf("IDDirs=%d Services=%d", sc.IDDirs, sc.Services)
	}
	if sc, _ := Discover(openRoot(t, dir), true); len(sc.Targets) != 4 {
		t.Errorf("with ids: %d targets", len(sc.Targets))
	}
}

func collect(t *testing.T, ch <-chan Line, n int) []string {
	t.Helper()
	var out []string
	deadline := time.After(3 * time.Second)
	for len(out) < n {
		select {
		case l := <-ch:
			out = append(out, string(l.Data))
		case <-deadline:
			t.Fatalf("timeout, got %q", out)
		}
	}
	return out
}

func TestFollowRotationAndTruncate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a", "a.log")
	write(t, p, "old\n")
	ch := make(chan Line, 16)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tl := &Tailer{Root: openRoot(t, dir), Poll: 10 * time.Millisecond, Out: ch}
	go tl.Follow(ctx, Target{Service: "a", Path: "a/a.log"}, -1)
	time.Sleep(50 * time.Millisecond)

	write(t, p, "one\npart")
	if got := collect(t, ch, 1); got[0] != "one" {
		t.Fatalf("got %q", got)
	}
	write(t, p, "ial\n")
	if got := collect(t, ch, 1); got[0] != "partial" {
		t.Fatalf("partial line: %q", got)
	}

	os.Rename(p, p+".1") // logrotate create mode
	write(t, p, "after-rename\n")
	if got := collect(t, ch, 1); got[0] != "after-rename" {
		t.Fatalf("rename: %q", got)
	}

	os.Truncate(p, 0) // copytruncate mode
	time.Sleep(50 * time.Millisecond)
	write(t, p, "after-truncate\n")
	if got := collect(t, ch, 1); got[0] != "after-truncate" {
		t.Fatalf("truncate: %q", got)
	}

	write(t, p, strings.Repeat("x", MaxLine*3)+"\nnext\n")
	got := collect(t, ch, 2)
	if len(got[0]) != MaxLine || got[1] != "next" {
		t.Fatalf("cap: len=%d next=%q", len(got[0]), got[1])
	}
}

func TestLastLines(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a", "a.log"), "1\n2\n3\n4\nhalf")
	lines, next, _, err := LastLines(openRoot(t, dir), "a/a.log", 2)
	if err != nil || len(lines) != 2 || string(lines[0]) != "3" || string(lines[1]) != "4" || next != 8 {
		t.Fatalf("lines=%q next=%d err=%v", lines, next, err)
	}
	big := strings.Repeat("line\n", 100000)
	write(t, filepath.Join(dir, "b", "b.log"), big)
	lines, next, _, _ = LastLines(openRoot(t, dir), "b/b.log", 3)
	if len(lines) != 3 || next != int64(len(big)) {
		t.Fatalf("big: %d lines next=%d", len(lines), next)
	}
	if _, _, _, err := LastLines(openRoot(t, dir), "../etc/passwd", 1); err == nil {
		t.Fatal("path outside the root must fail")
	}
}
