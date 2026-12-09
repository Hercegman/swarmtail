package render

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Hercegman/swarmtail/internal/event"
)

func TestSanitizeHostileLines(t *testing.T) {
	hostile := []string{
		"GET /\x1b]0;pwned\x07 HTTP/1.1",
		"\x1b]52;c;ZXZpbA==\x07",
		"\x1b]8;;http://example.com/\x1b\\click\x1b]8;;\x1b\\",
		"ok\r{200}[prod_api] forged healthy line",
		"x\x1b[1A\x1b[2K{ERROR}[prod_db] fake",
		"\x1b[?2004l\x1b[?1049h",
		"\x1bPpayload\x1b\\",
		"\x1b]0;never closed",
		"raw c1 \x9b31m and \u009b31m",
		"bidi \u202e]ipa_dorp[}002{",
		"zero\u200bwidth",
		"bad utf8 \xff\xfe and nul \x00",
		"two\nlines\u2028three",
	}
	for _, in := range hostile {
		out := Sanitize(in)
		for _, r := range out {
			if r < 0x20 || (r >= 0x7f && r < 0xa0) || r == 0x202e || r == 0x200b || r == 0x2028 {
				t.Errorf("Sanitize(%q) = %q still contains %U", in, out, r)
			}
		}
	}
	if got := Sanitize("plain text 123"); got != "plain text 123" {
		t.Errorf("plain text changed: %q", got)
	}
	if got := Sanitize("čćž ok"); got != "čćž ok" {
		t.Errorf("unicode text changed: %q", got)
	}
}

func TestLabel(t *testing.T) {
	if got := Label("evil\x1b[31m_svc"); strings.ContainsRune(got, 0x1b) || got != "evil??31m_svc" {
		t.Errorf("got %q", got)
	}
}

func render(o Options, e event.Event) string {
	var b bytes.Buffer
	r := New(&b, o)
	r.Write(&e)
	r.Flush()
	return b.String()
}

func TestTextFormat(t *testing.T) {
	ts := time.Date(2026, 12, 9, 10, 11, 14, 0, time.UTC)
	e := event.Event{Time: ts, Service: "shop_api", Replica: "2", Node: "node-3", Level: event.Error, Msg: "upstream error 503\n at a\n at b"}
	cases := map[string]Options{
		"10:11:14 {ERROR}[shop_api] upstream error 503 (+2 lines)\n":          {Time: true},
		"{ERROR}[shop_api.2] upstream error 503 (+2 lines)\n":                 {Replicas: true},
		"10:11:14 {ERROR}[shop_api.2@node-3] upstream error 503 (+2 lines)\n": {Time: true, Replicas: true, Nodes: true},
	}
	for want, o := range cases {
		if got := render(o, e); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	e.Status = 200
	if got := render(Options{}, e); !strings.HasPrefix(got, "{200}[shop_api] ") {
		t.Errorf("status badge: %q", got)
	}
}

func TestNoEscapesWithoutColor(t *testing.T) {
	e := event.Event{Service: "a", Msg: "\x1b[31mred"}
	if got := render(Options{}, e); strings.ContainsRune(got, 0x1b) {
		t.Errorf("escape leaked: %q", got)
	}
	if got := render(Options{Color: true}, e); !strings.Contains(got, `\x1b[31mred`) {
		t.Errorf("message escape must be shown as text: %q", got)
	}
}

func TestJSON(t *testing.T) {
	e := event.Event{Time: time.Unix(0, 0).UTC(), Service: "a", Level: event.Warn, Msg: "x\ny"}
	want := `{"time":"1970-01-01T00:00:00Z","service":"a","level":"WARN","msg":"x\ny"}` + "\n"
	if got := render(Options{JSON: true}, e); got != want {
		t.Errorf("got %s", got)
	}
}
