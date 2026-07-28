package transfers

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// waitFor polls the snapshot until the transfer reaches status s.
func waitFor(t *testing.T, m *Manager, id string, s Status) View {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, v := range m.Snapshot() {
			if v.ID == id && v.Status == s {
				return v
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("transfer %s never reached %s: %+v", id, s, m.Snapshot())
	return View{}
}

func TestRetryRunsTheJobAgain(t *testing.T) {
	m := NewManager(1, func([]View) {})

	var runs atomic.Int32
	id := m.Enqueue("upload", "big.tar", "loek/big.tar", 100, func(ctx context.Context, progress func(int64)) error {
		if runs.Add(1) == 1 {
			progress(40)
			return errors.New("connection reset")
		}
		progress(100)
		return nil
	})

	failed := waitFor(t, m, id, StatusFailed)
	if failed.Error != "connection reset" {
		t.Fatalf("error = %q, want %q", failed.Error, "connection reset")
	}

	m.Retry(id)

	done := waitFor(t, m, id, StatusDone)
	if runs.Load() != 2 {
		t.Fatalf("job ran %d times, want 2", runs.Load())
	}
	if done.Done != done.Size {
		t.Fatalf("done = %d, want %d", done.Done, done.Size)
	}
	if done.Error != "" {
		t.Fatalf("error = %q, want it cleared", done.Error)
	}
}

func TestRetryRunsACancelledTransferAgain(t *testing.T) {
	m := NewManager(1, func([]View) {})

	release := make(chan struct{})
	var runs atomic.Int32
	id := m.Enqueue("download", "big.tar", "loek/big.tar", 100, func(ctx context.Context, progress func(int64)) error {
		if runs.Add(1) == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		<-release
		return nil
	})

	waitFor(t, m, id, StatusActive)
	m.Cancel(id)
	waitFor(t, m, id, StatusCancelled)

	m.Retry(id)
	waitFor(t, m, id, StatusActive)
	close(release)
	waitFor(t, m, id, StatusDone)
}

func TestRetryIgnoresTransfersThatAreNotFinished(t *testing.T) {
	m := NewManager(1, func([]View) {})

	var runs atomic.Int32
	id := m.Enqueue("upload", "small.txt", "loek/small.txt", 1, func(ctx context.Context, progress func(int64)) error {
		runs.Add(1)
		return nil
	})
	waitFor(t, m, id, StatusDone)

	// a done transfer must not be re-run, otherwise a stray click in
	// the panel would upload the same file twice
	m.Retry(id)
	time.Sleep(50 * time.Millisecond)
	if runs.Load() != 1 {
		t.Fatalf("job ran %d times, want 1", runs.Load())
	}
}
