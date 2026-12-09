// Command swarmtail follows the logs of every service at once and prints
// them as one stream: TIME {BADGE}[stack_service] message
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/Hercegman/swarmtail/internal/event"
	"github.com/Hercegman/swarmtail/internal/parse"
	"github.com/Hercegman/swarmtail/internal/render"
	"github.com/Hercegman/swarmtail/internal/source/file"
)

var version = "dev"

const (
	pollInterval   = 250 * time.Millisecond
	rescanInterval = 5 * time.Second
	// A file nobody wrote to for this long is left out of the --tail
	// backfill, so services that died months ago do not flood the screen.
	backfillMaxAge = 24 * time.Hour
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

type config struct {
	root             string
	include, exclude multi
	level            string
	grep, invert     string
	tail             int
	noFollow, all    bool
	replicas, nodes  bool
	noTime           bool
	color, output    string
	showVersion      bool
}

func main() {
	var c config
	fs := flag.NewFlagSet("swarmtail", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, usage)
	}
	both := func(short, long string, f func(name string)) {
		if short != "" {
			f(short)
		}
		f(long)
	}
	fs.StringVar(&c.root, "root", envOr("SWARMTAIL_ROOT", "/var/log/docker"), "")
	both("s", "service", func(n string) { fs.Var(&c.include, n, "") })
	both("x", "exclude", func(n string) { fs.Var(&c.exclude, n, "") })
	both("l", "level", func(n string) { fs.StringVar(&c.level, n, "", "") })
	both("g", "grep", func(n string) { fs.StringVar(&c.grep, n, "", "") })
	both("v", "invert", func(n string) { fs.StringVar(&c.invert, n, "", "") })
	both("n", "tail", func(n string) { fs.IntVar(&c.tail, n, -1, "") })
	both("o", "output", func(n string) { fs.StringVar(&c.output, n, "text", "") })
	fs.BoolVar(&c.noFollow, "no-follow", false, "")
	fs.BoolVar(&c.all, "all", false, "")
	fs.BoolVar(&c.replicas, "replicas", false, "")
	fs.BoolVar(&c.nodes, "nodes", false, "")
	fs.BoolVar(&c.noTime, "no-time", false, "")
	fs.StringVar(&c.color, "color", "auto", "")
	fs.BoolVar(&c.showVersion, "version", false, "")
	fs.Parse(os.Args[1:])
	c.include = append(c.include, fs.Args()...)

	if c.showVersion {
		fmt.Println("swarmtail", version)
		return
	}
	if err := run(c); err != nil {
		fmt.Fprintln(os.Stderr, "swarmtail:", err)
		os.Exit(2)
	}
}

const usage = `swarmtail - follow the logs of every service at once

Usage: swarmtail [flags] [SERVICE_GLOB...]

  -s, --service GLOB   only services matching the glob (repeatable)
  -x, --exclude GLOB   hide services matching the glob (repeatable)
  -l, --level LEVEL    minimum level: trace, debug, info, warn, error
                       (4xx and 5xx responses count as error)
  -g, --grep REGEX     only lines matching the regex
  -v, --invert REGEX   hide lines matching the regex
  -n, --tail N         print the last N lines of each service first
      --no-follow      print and exit (implies --tail 10 unless set)
      --replicas       show the replica number: [stack_service.2]
      --nodes          show the node: [stack_service@node-1]
      --no-time        hide the timestamp
      --all            include directories named after a container ID
      --root DIR       log tree, default /var/log/docker ($SWARMTAIL_ROOT)
      --color MODE     auto, always, never (NO_COLOR is respected)
  -o, --output FORMAT  text or json
      --version
`

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type filter struct {
	c        config
	minLevel event.Level
	grep     *regexp.Regexp
	invert   *regexp.Regexp
}

func newFilter(c config) (*filter, error) {
	f := &filter{c: c}
	for _, g := range append(append(multi{}, c.include...), c.exclude...) {
		if _, err := path.Match(g, ""); err != nil {
			return nil, fmt.Errorf("bad glob %q", g)
		}
	}
	if c.level != "" {
		l, ok := event.ParseLevel(c.level)
		if !ok {
			return nil, fmt.Errorf("unknown level %q", c.level)
		}
		f.minLevel = l
	}
	var err error
	if c.grep != "" {
		if f.grep, err = regexp.Compile(c.grep); err != nil {
			return nil, err
		}
	}
	if c.invert != "" {
		if f.invert, err = regexp.Compile(c.invert); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *filter) service(name string) bool {
	for _, g := range f.c.exclude {
		if ok, _ := path.Match(g, name); ok {
			return false
		}
	}
	if len(f.c.include) == 0 {
		return true
	}
	for _, g := range f.c.include {
		if ok, _ := path.Match(g, name); ok {
			return true
		}
	}
	return false
}

func (f *filter) event(e *event.Event) bool {
	if e.Severity() < f.minLevel {
		return false
	}
	if f.grep != nil && !f.grep.MatchString(e.Msg) {
		return false
	}
	if f.invert != nil && f.invert.MatchString(e.Msg) {
		return false
	}
	return true
}

func useColor(mode string) bool {
	switch mode {
	case "always":
		return true
	case "never":
		return false
	}
	st, err := os.Stdout.Stat()
	tty := err == nil && st.Mode()&os.ModeCharDevice != 0
	return tty && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}

// taskName prefers the swarm service name found in the file's last line
// over the directory name: some rsyslog templates name the directory after
// the service alone and leave the stack out.
func taskName(root *os.Root, t file.Target) string {
	lines, _, _, err := file.LastLines(root, t.Path, 1)
	if err == nil && len(lines) == 1 {
		if name, ok := parse.TagService(lines[0]); ok {
			return name
		}
	}
	return t.Service
}

func run(c config) error {
	flt, err := newFilter(c)
	if err != nil {
		return err
	}
	if c.output != "text" && c.output != "json" {
		return fmt.Errorf("unknown output %q", c.output)
	}
	if c.tail < 0 {
		c.tail = 0
		if c.noFollow {
			c.tail = 10
		}
	}

	root, err := os.OpenRoot(c.root)
	if err != nil {
		return fmt.Errorf("cannot open the log tree: %w\n  point --root at a directory laid out as <root>/<service>/<service>.log", err)
	}
	defer root.Close()

	sc, err := file.Discover(root, c.all)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", c.root, err)
	}
	var targets []file.Target
	services := map[string]bool{}
	for _, t := range sc.Targets {
		t.Service = taskName(root, t)
		if flt.service(t.Service) {
			targets = append(targets, t)
			services[t.Service] = true
		}
	}
	note := fmt.Sprintf("swarmtail: %d services under %s", len(services), c.root)
	if sc.IDDirs > 0 {
		note += fmt.Sprintf(", %d container-id dirs skipped (--all shows them)", sc.IDDirs)
	}
	if sc.Denied > 0 {
		note += fmt.Sprintf(", %d dirs not readable", sc.Denied)
	}
	fmt.Fprintln(os.Stderr, note)
	if len(targets) == 0 {
		return fmt.Errorf("nothing to follow: no readable *.log file matches")
	}

	out := render.New(os.Stdout, render.Options{
		Color: useColor(c.color), Time: !c.noTime, Replicas: c.replicas, Nodes: c.nodes, JSON: c.output == "json",
	})
	defer out.Flush()
	now := time.Now()

	// Backfill: the last N lines of every live file, merged by time.
	offsets := map[string]int64{}
	var backlog []event.Event
	for _, t := range targets {
		lines, next, mod, err := file.LastLines(root, t.Path, c.tail)
		if err != nil {
			continue
		}
		offsets[t.Path] = next
		if now.Sub(mod) > backfillMaxAge {
			continue
		}
		for _, l := range lines {
			if e := parse.Line(t.Service, l, now); flt.event(&e) {
				backlog = append(backlog, e)
			}
		}
	}
	sort.SliceStable(backlog, func(i, j int) bool { return backlog[i].Time.Before(backlog[j].Time) })
	for i := range backlog {
		out.Write(&backlog[i])
	}
	out.Flush()
	if c.noFollow {
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lines := make(chan file.Line, 4096)
	tailer := &file.Tailer{Root: root, Poll: pollInterval, Out: lines}
	known := map[string]bool{}
	for _, t := range sc.Targets {
		known[t.Path] = true
	}
	for _, t := range targets {
		go tailer.Follow(ctx, t, offsets[t.Path])
	}

	// Services deployed while we run get picked up by a periodic rescan.
	go func() {
		tick := time.NewTicker(rescanInterval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			sc, err := file.Discover(root, c.all)
			if err != nil {
				continue
			}
			for _, t := range sc.Targets {
				if known[t.Path] {
					continue
				}
				known[t.Path] = true
				t.Service = taskName(root, t)
				if flt.service(t.Service) {
					go tailer.Follow(ctx, t, 0)
				}
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case l := <-lines:
			if e := parse.Line(l.Service, l.Data, time.Now()); flt.event(&e) {
				out.Write(&e)
			}
			if len(lines) == 0 {
				if err := out.Flush(); err != nil {
					return nil // stdout is gone (closed pipe)
				}
			}
		}
	}
}
