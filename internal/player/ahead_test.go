package player

import (
	"bytes"
	"io"
	"testing"
	"time"
)

func TestASlowSourceIsNeverWaitedFor(t *testing.T) {
	source, feed := io.Pipe()
	r := ahead(source)
	defer r.Close()
	got := make([]byte, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if n, err := r.Read(got); n != 0 || err != nil {
			t.Error("nothing has come, yet", n, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reading waited for the source")
	}

	sent := []byte("0123456789abcdefXY") // four frames and a half
	go func() {
		feed.Write(sent)
		feed.Close()
	}()
	var all []byte
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n, err := r.Read(got)
		all = append(all, got[:n]...)
		if err != nil {
			if err != io.EOF || !bytes.Equal(all, sent) {
				t.Fatal(err, string(all))
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the end never came")
}

func TestReadingAheadStopsWhenFullAndWhenClosed(t *testing.T) {
	source, feed := io.Pipe()
	r := ahead(source)
	written := make(chan int, 1)
	go func() {
		total := 0
		for range aheadLimit/(16<<10) + 100 {
			n, err := feed.Write(make([]byte, 16<<10))
			total += n
			if err != nil {
				break
			}
		}
		written <- total
	}()
	select {
	case n := <-written:
		t.Fatal("everything was taken in at once", n)
	case <-time.After(200 * time.Millisecond):
	}
	r.Close()
	source.Close()
	select {
	case <-written:
	case <-time.After(2 * time.Second):
		t.Fatal("the writer was never let go")
	}
}

// The buffer goes round many times over, and every byte must come out in turn.
func TestEverythingComesOutInOrderRoundTheBuffer(t *testing.T) {
	total := 2*aheadLimit + 12345*4
	sent := make([]byte, total)
	for i := range sent {
		sent[i] = byte(i*7 + i>>11)
	}
	r := ahead(bytes.NewReader(sent))
	defer r.Close()
	got := make([]byte, 0, total)
	piece := make([]byte, 9000)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		n, err := r.Read(piece)
		got = append(got, piece[:n]...)
		if err != nil {
			if err != io.EOF || !bytes.Equal(got, sent) {
				t.Fatal("lost or muddled", err, len(got), total)
			}
			return
		}
		if n == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	t.Fatal("the end never came", len(got))
}
