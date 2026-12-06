package events

import "testing"

func TestSince(t *testing.T) {
	bus := NewBus()
	bus.Publish("agent_started", nil)
	bus.Publish("paired", map[string]any{"client": "HA"})

	events, cursor := bus.Since(0)
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
	if cursor != 2 {
		t.Fatalf("cursor = %d, want 2", cursor)
	}
	events, cursor = bus.Since(2)
	if len(events) != 0 || cursor != 2 {
		t.Fatalf("after cursor: %d events, cursor %d", len(events), cursor)
	}
	bus.Publish("action", nil)
	events, cursor = bus.Since(2)
	if len(events) != 1 || events[0].Type != "action" || cursor != 3 {
		t.Fatalf("unexpected events: %#v cursor %d", events, cursor)
	}
}
