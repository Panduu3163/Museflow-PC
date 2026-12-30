package player

import (
	"io"
	"sync"
)

// The sound device takes its samples from every song in turn, on one thread.
// Were that thread to wait for a stream that has stalled, all sound would stop
// with it, the song fading out under a new one included. So each decoder is
// read on a goroutine of its own, well ahead, and the device is only ever
// handed what has already arrived.

// aheadLimit is thirty seconds of sound, as Echo Music Desktop keeps: ffmpeg
// decodes faster than the song plays, so this fills while the network is good
// and carries the song through a pause in it. A song starts as soon as its
// first samples arrive, without waiting for the rest.
const aheadLimit = 30 * bytesPerSec

type readAhead struct {
	mu   sync.Mutex
	room *sync.Cond
	// ring holds size bytes of sound, the oldest at start.
	ring        []byte
	start, size int
	err         error
	closed      bool
}

func ahead(source io.Reader) *readAhead {
	r := &readAhead{ring: make([]byte, aheadLimit)}
	r.room = sync.NewCond(&r.mu)
	go r.fill(source)
	return r
}

func (r *readAhead) fill(source io.Reader) {
	chunk := make([]byte, 16<<10)
	for {
		n, err := source.Read(chunk)
		r.mu.Lock()
		for left := chunk[:n]; len(left) > 0; {
			for r.size == len(r.ring) && !r.closed {
				r.room.Wait()
			}
			if r.closed {
				break
			}
			end := (r.start + r.size) % len(r.ring)
			took := copy(r.ring[end:min(len(r.ring), end+len(r.ring)-r.size)], left)
			r.size += took
			left = left[took:]
		}
		closed := r.closed
		r.err = err
		r.mu.Unlock()
		if err != nil || closed {
			return
		}
	}
}

// Read hands over what has arrived, which may be nothing yet, without waiting.
// The source's error follows the last of its samples.
func (r *readAhead) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Whole frames only, so that the two channels never change places.
	const frame = Channels * 2
	n := min(len(p), r.size)
	if r.err == nil {
		n -= n % frame
	}
	if n == 0 {
		if r.size == 0 {
			return 0, r.err
		}
		return 0, nil
	}
	first := copy(p[:n], r.ring[r.start:min(len(r.ring), r.start+n)])
	copy(p[first:n], r.ring)
	r.start = (r.start + n) % len(r.ring)
	r.size -= n
	r.room.Signal()
	return n, nil
}

// Close lets the goroutine reading ahead finish and gives the sound back.
func (r *readAhead) Close() {
	r.mu.Lock()
	r.closed, r.ring, r.start, r.size = true, nil, 0, 0
	r.mu.Unlock()
	r.room.Broadcast()
}
