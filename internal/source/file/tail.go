package file

import (
	"bytes"
	"context"
	"io"
	"os"
	"time"
)

// MaxLine caps one line. Longer lines are cut and the rest is discarded up
// to the next newline, so a runaway line cannot grow memory.
const MaxLine = 16 << 10

// Line is one raw line from a target.
type Line struct {
	Service string
	Data    []byte
}

type Tailer struct {
	Root *os.Root
	Poll time.Duration
	Out  chan<- Line
}

// Follow emits lines appended to the target until ctx ends. It starts at
// offset, or at the end of the file when offset is negative. Rotation by
// rename and by truncation are both handled.
func (t *Tailer) Follow(ctx context.Context, tg Target, offset int64) {
	var (
		f    *os.File
		info os.FileInfo
		pos  int64
		pend []byte
		buf  = make([]byte, 64<<10)
	)
	defer func() {
		if f != nil {
			f.Close()
		}
	}()

	open := func(start int64) bool {
		nf, err := openRegular(t.Root, tg.Path)
		if err != nil {
			return false
		}
		st, err := nf.Stat()
		if err != nil {
			nf.Close()
			return false
		}
		if start < 0 || start > st.Size() {
			start = st.Size()
		}
		if _, err := nf.Seek(start, io.SeekStart); err != nil {
			nf.Close()
			return false
		}
		f, info, pos, pend = nf, st, start, pend[:0]
		return true
	}

	// drain reads everything currently available. It reports false when
	// ctx ended while handing a line over.
	drain := func() bool {
		for {
			n, err := f.Read(buf)
			pos += int64(n)
			b := buf[:n]
			for len(b) > 0 {
				i := bytes.IndexByte(b, '\n')
				if i < 0 {
					pend = appendCapped(pend, b)
					break
				}
				pend = appendCapped(pend, b[:i])
				select {
				case t.Out <- Line{Service: tg.Service, Data: bytes.Clone(pend)}:
				case <-ctx.Done():
					return false
				}
				pend = pend[:0]
				b = b[i+1:]
			}
			if n == 0 || err != nil {
				return true
			}
		}
	}

	open(offset)
	tick := time.NewTicker(t.Poll)
	defer tick.Stop()
	for {
		if f == nil {
			open(0) // the file appeared or came back after rotation
		}
		if f != nil {
			if !drain() {
				return
			}
			if cur, err := t.Root.Lstat(tg.Path); err == nil && !os.SameFile(cur, info) {
				// Renamed away and recreated: the old file is drained, move on.
				f.Close()
				f = nil
				continue
			}
			if cur, err := f.Stat(); err == nil && cur.Size() < pos {
				// Truncated in place (copytruncate).
				f.Seek(0, io.SeekStart)
				pos, pend = 0, pend[:0]
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func appendCapped(dst, src []byte) []byte {
	if room := MaxLine - len(dst); len(src) > room {
		src = src[:max(room, 0)]
	}
	return append(dst, src...)
}

// openRegular opens a file inside the root and refuses anything that is not
// a regular file (symlinks, FIFOs, devices).
func openRegular(root *os.Root, path string) (*os.File, error) {
	st, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	return root.Open(path)
}

// LastLines returns up to n complete lines from the end of the file and the
// offset right after them, which is where Follow should continue. It reads
// backwards in growing blocks, so a multi-gigabyte file is never scanned.
func LastLines(root *os.Root, path string, n int) (lines [][]byte, next int64, mod time.Time, err error) {
	f, err := openRegular(root, path)
	if err != nil {
		return nil, 0, mod, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, 0, mod, err
	}
	size, mod := st.Size(), st.ModTime()
	if n <= 0 || size == 0 {
		return nil, size, mod, nil
	}
	const maxBlock = 4 << 20
	var chunk []byte
	for block := int64(64 << 10); ; block *= 2 {
		block = min(block, size, maxBlock)
		chunk = make([]byte, block)
		if _, err := f.ReadAt(chunk, size-block); err != nil && err != io.EOF {
			return nil, size, mod, err
		}
		if bytes.Count(chunk, []byte{'\n'}) > n || block == size || block == maxBlock {
			break
		}
	}
	end := bytes.LastIndexByte(chunk, '\n')
	if end < 0 {
		return nil, size, mod, nil
	}
	next = size - int64(len(chunk)) + int64(end) + 1
	all := bytes.Split(chunk[:end], []byte{'\n'})
	if int64(len(chunk)) < size {
		all = all[1:] // the first piece starts mid-line
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	for i, l := range all {
		if len(l) > MaxLine {
			all[i] = l[:MaxLine]
		}
	}
	return all, next, mod, nil
}
