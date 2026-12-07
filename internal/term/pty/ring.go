// Package pty keeps programs on PTYs that outlive their clients: a bounded
// scrollback ring, a Session a client can leave and reattach to, and a
// parser for OSC 7501 agent-state reports. It came from spike #11 (see
// docs/decisions/2026-12-07-core-pty-spike.md); the OSC 7501 format was
// verified against Claude Code in #234.
package pty

// ring is a bounded scrollback: it keeps the newest bytes written and counts
// every byte ever written, so a reader can resume from an absolute offset.
// It is not safe for concurrent use; Session guards it.
type ring struct {
	buf []byte
	end int64 // bytes ever written
}

// newRing returns a ring that keeps the newest size bytes.
func newRing(size int) *ring { return &ring{buf: make([]byte, size)} }

// Write appends p, dropping the oldest bytes past the capacity.
func (r *ring) Write(p []byte) {
	size := int64(len(r.buf))
	if int64(len(p)) > size {
		r.end += int64(len(p)) - size
		p = p[int64(len(p))-size:]
	}
	for len(p) > 0 {
		n := copy(r.buf[r.end%size:], p)
		r.end += int64(n)
		p = p[n:]
	}
}

// Since returns the bytes kept from offset off (or from the oldest byte kept,
// if off is older) to the end, and the end offset to resume from.
func (r *ring) Since(off int64) ([]byte, int64) {
	size := int64(len(r.buf))
	off = min(max(off, r.end-size, 0), r.end)
	out := make([]byte, 0, r.end-off)
	for off < r.end {
		i := off % size
		chunk := r.buf[i:min(size, i+r.end-off)]
		out = append(out, chunk...)
		off += int64(len(chunk))
	}
	return out, r.end
}
