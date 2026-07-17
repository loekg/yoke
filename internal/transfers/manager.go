package transfers

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusActive    Status = "active"
	StatusDone      Status = "done"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// View is the JSON snapshot of one transfer as sent to the frontend.
type View struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // "upload" or "download"
	Name   string `json:"name"`
	Key    string `json:"key"`
	Size   int64  `json:"size"`
	Done   int64  `json:"done"`
	Status Status `json:"status"`
	Error  string `json:"error"`
}

// Job moves the actual bytes; progress reports the running total of
// bytes transferred so far.
type Job func(ctx context.Context, progress func(done int64)) error

type transfer struct {
	view   View
	cancel context.CancelFunc
}

// Manager runs transfers through a bounded worker pool and pushes
// snapshots of the whole list to the frontend. Progress updates are
// coalesced by a ticker so a fast transfer cannot flood the UI.
type Manager struct {
	mu    sync.Mutex
	order []*transfer
	sem   chan struct{}
	emit  func([]View)
	dirty bool
}

func NewManager(concurrency int, emit func([]View)) *Manager {
	m := &Manager{
		sem:  make(chan struct{}, concurrency),
		emit: emit,
	}
	go m.pump()
	return m
}

func (m *Manager) pump() {
	for range time.Tick(150 * time.Millisecond) {
		m.mu.Lock()
		if !m.dirty {
			m.mu.Unlock()
			continue
		}
		m.dirty = false
		snap := m.snapshotLocked()
		m.mu.Unlock()
		m.emit(snap)
	}
}

func (m *Manager) snapshotLocked() []View {
	snap := make([]View, len(m.order))
	for i, t := range m.order {
		snap[i] = t.view
	}
	return snap
}

func (m *Manager) Snapshot() []View {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *Manager) emitNow() {
	m.mu.Lock()
	m.dirty = false
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.emit(snap)
}

func (m *Manager) Enqueue(kind, name, key string, size int64, job Job) string {
	ctx, cancel := context.WithCancel(context.Background())
	t := &transfer{
		view: View{
			ID:     uuid.NewString(),
			Kind:   kind,
			Name:   name,
			Key:    key,
			Size:   size,
			Status: StatusQueued,
		},
		cancel: cancel,
	}
	m.mu.Lock()
	m.order = append(m.order, t)
	m.mu.Unlock()
	m.emitNow()

	go func() {
		defer cancel()
		select {
		case m.sem <- struct{}{}:
		case <-ctx.Done():
			m.setStatus(t, StatusCancelled, "")
			return
		}
		defer func() { <-m.sem }()

		m.setStatus(t, StatusActive, "")
		err := job(ctx, func(done int64) { m.setProgress(t, done) })
		switch {
		case err == nil:
			m.mu.Lock()
			if t.view.Size > 0 {
				t.view.Done = t.view.Size
			}
			m.mu.Unlock()
			m.setStatus(t, StatusDone, "")
		case ctx.Err() != nil:
			m.setStatus(t, StatusCancelled, "")
		default:
			m.setStatus(t, StatusFailed, err.Error())
		}
	}()
	return t.view.ID
}

func (m *Manager) setStatus(t *transfer, s Status, errMsg string) {
	m.mu.Lock()
	t.view.Status = s
	t.view.Error = errMsg
	m.mu.Unlock()
	m.emitNow()
}

func (m *Manager) setProgress(t *transfer, done int64) {
	m.mu.Lock()
	if t.view.Size > 0 && done > t.view.Size {
		done = t.view.Size
	}
	t.view.Done = done
	m.dirty = true
	m.mu.Unlock()
}

func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	var cancel context.CancelFunc
	for _, t := range m.order {
		if t.view.ID == id {
			cancel = t.cancel
			break
		}
	}
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ClearFinished drops done, failed and cancelled transfers from the list.
func (m *Manager) ClearFinished() {
	m.mu.Lock()
	kept := m.order[:0]
	for _, t := range m.order {
		switch t.view.Status {
		case StatusQueued, StatusActive:
			kept = append(kept, t)
		}
	}
	m.order = kept
	m.mu.Unlock()
	m.emitNow()
}

// Reset cancels everything and empties the list (used on disconnect).
func (m *Manager) Reset() {
	m.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(m.order))
	for _, t := range m.order {
		cancels = append(cancels, t.cancel)
	}
	m.order = nil
	m.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	m.emitNow()
}
