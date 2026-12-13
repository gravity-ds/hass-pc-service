// Package events provides a small in-memory event ring for HA long-polling.
package events

import (
	"sync"
	"time"
)

const maxEvents = 200

// Event is one machine event delivered to Home Assistant.
type Event struct {
	ID        int64          `json:"id"`
	Type      string         `json:"type"`
	Timestamp time.Time      `json:"timestamp"`
	Data      map[string]any `json:"data,omitempty"`
}

// Bus stores the most recent events.
type Bus struct {
	mu     sync.RWMutex
	events []Event
	nextID int64

	subMu sync.RWMutex
	subs  []func(Event)
}

func NewBus() *Bus {
	return &Bus{events: make([]Event, 0, maxEvents), nextID: 1}
}

// Subscribe registers a callback for every event published after this call.
// Callbacks run synchronously on the publisher's goroutine and must not block.
func (b *Bus) Subscribe(fn func(Event)) {
	b.subMu.Lock()
	defer b.subMu.Unlock()
	b.subs = append(b.subs, fn)
}

// Publish appends an event and returns it.
func (b *Bus) Publish(eventType string, data map[string]any) Event {
	b.mu.Lock()
	event := Event{
		ID:        b.nextID,
		Type:      eventType,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
	b.nextID++
	b.events = append(b.events, event)
	if len(b.events) > maxEvents {
		b.events = b.events[len(b.events)-maxEvents:]
	}
	b.mu.Unlock()

	b.subMu.RLock()
	subscribers := b.subs
	b.subMu.RUnlock()
	for _, fn := range subscribers {
		fn(event)
	}
	return event
}

// Latest returns the latest event ID without consuming events.
func (b *Bus) Latest() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.nextID - 1
}

// Since returns events with an ID greater than cursor plus the latest cursor.
func (b *Bus) Since(cursor int64) ([]Event, int64) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	latest := b.nextID - 1
	if cursor >= latest {
		return []Event{}, latest
	}
	out := make([]Event, 0, len(b.events))
	for _, event := range b.events {
		if event.ID > cursor {
			out = append(out, event)
		}
	}
	return out, latest
}
