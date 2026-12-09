// Package render writes events as colored text or JSON lines.
package render

import (
	"bufio"
	"encoding/json"
	"hash/fnv"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Hercegman/swarmtail/internal/event"
)

type Options struct {
	Color    bool
	Time     bool
	Replicas bool
	Nodes    bool
	JSON     bool
}

type Renderer struct {
	w      *bufio.Writer
	o      Options
	colors map[string]int
	used   []bool
}

// 256-color palette for service names. It leaves out the reds and yellows
// that badges use, and anything too dark to read on a dark background.
var palette = []int{39, 45, 51, 43, 49, 79, 85, 114, 120, 150, 156, 111, 117, 123, 141, 147, 177, 183, 213, 219, 209, 215, 180, 186}

const (
	gray   = 245
	red    = 203
	yellow = 221
	green  = 78
	cyan   = 80
	blue   = 75
)

func New(w io.Writer, o Options) *Renderer {
	return &Renderer{w: bufio.NewWriterSize(w, 64<<10), o: o, colors: map[string]int{}, used: make([]bool, len(palette))}
}

func (r *Renderer) Flush() error { return r.w.Flush() }

func (r *Renderer) Write(e *event.Event) {
	if r.o.JSON {
		r.writeJSON(e)
		return
	}
	w := r.w
	if r.o.Time {
		r.sgr("38;5;" + strconv.Itoa(gray))
		w.WriteString(e.Time.Format("15:04:05"))
		r.sgr("0")
		w.WriteByte(' ')
	}
	r.sgr("1;38;5;" + strconv.Itoa(badgeColor(e)))
	w.WriteByte('{')
	w.WriteString(e.Badge())
	w.WriteByte('}')
	r.sgr("0")

	svc := Label(e.Service)
	r.sgr("38;5;" + strconv.Itoa(r.serviceColor(svc)))
	w.WriteByte('[')
	w.WriteString(svc)
	if suffix := r.suffix(e); suffix != "" {
		r.sgr("2")
		w.WriteString(suffix)
		r.sgr("22")
	}
	w.WriteByte(']')
	r.sgr("0")
	w.WriteByte(' ')

	msg, extra := e.Msg, 0
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		extra = strings.Count(strings.TrimRight(msg[i:], "\n"), "\n")
		msg = msg[:i]
	}
	w.WriteString(Sanitize(msg))
	if extra > 0 {
		r.sgr("38;5;" + strconv.Itoa(gray))
		w.WriteString(" (+" + strconv.Itoa(extra) + " lines)")
		r.sgr("0")
	}
	w.WriteByte('\n')
}

func (r *Renderer) suffix(e *event.Event) string {
	s := ""
	if r.o.Replicas && e.Replica != "" {
		s = "." + Label(e.Replica)
	}
	if r.o.Nodes && e.Node != "" {
		s += "@" + Label(e.Node)
	}
	return s
}

func (r *Renderer) sgr(code string) {
	if r.o.Color {
		r.w.WriteString("\x1b[" + code + "m")
	}
}

func badgeColor(e *event.Event) int {
	switch {
	case e.Status >= 400: // every failed call is red, 4xx included
		return red
	case e.Status >= 300:
		return cyan
	case e.Status > 0:
		return green
	}
	switch e.Level {
	case event.Error:
		return red
	case event.Warn:
		return yellow
	case event.Info:
		return blue
	}
	return gray
}

// serviceColor hashes the name into the palette, so a service keeps its
// color between runs. If two services on screen hash to the same slot the
// later one moves to the next free slot.
func (r *Renderer) serviceColor(svc string) int {
	if i, ok := r.colors[svc]; ok {
		return palette[i]
	}
	h := fnv.New32a()
	h.Write([]byte(svc))
	i := int(h.Sum32() % uint32(len(palette)))
	for n := 0; n < len(palette) && r.used[i]; n++ {
		i = (i + 1) % len(palette)
	}
	r.used[i] = true
	r.colors[svc] = i
	return palette[i]
}

type jsonLine struct {
	Time    string `json:"time"`
	Service string `json:"service"`
	Replica string `json:"replica,omitempty"`
	Node    string `json:"node,omitempty"`
	Level   string `json:"level,omitempty"`
	Status  int    `json:"status,omitempty"`
	Msg     string `json:"msg"`
}

func (r *Renderer) writeJSON(e *event.Event) {
	j := jsonLine{
		Time: e.Time.Format(time.RFC3339), Service: Label(e.Service),
		Replica: Label(e.Replica), Node: Label(e.Node), Status: e.Status,
		Msg: strings.ToValidUTF8(e.Msg, "�"),
	}
	if e.Level != event.None {
		j.Level = e.Level.String()
	}
	b, _ := json.Marshal(j)
	r.w.Write(b)
	r.w.WriteByte('\n')
}
