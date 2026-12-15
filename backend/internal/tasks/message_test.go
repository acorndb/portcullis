package tasks

import (
	"testing"
	"time"
)

func TestTaskMessageRoundTrip(t *testing.T) {
	msg := TaskMessage{Version: messageVersion, TaskID: "t1", Kind: KindSQLGrouping, Queue: "general", Attempt: 3}
	decoded, err := DecodeTaskMessage(StreamMessage{ID: "1-0", Values: toStringMap(msg.Values())})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.TaskID != msg.TaskID || decoded.Kind != msg.Kind || decoded.Queue != msg.Queue || decoded.Attempt != msg.Attempt {
		t.Fatalf("decoded = %+v, want %+v", decoded, msg)
	}
}

func TestDecodeTaskMessageRejectsInvalid(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]string
	}{
		{"missing version", map[string]string{"task_id": "t1", "kind": "k"}},
		{"missing task", map[string]string{"v": "1", "kind": "k"}},
		{"missing kind", map[string]string{"v": "1", "task_id": "t1"}},
		{"future version", map[string]string{"v": "9", "task_id": "t1", "kind": "k"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeTaskMessage(StreamMessage{Values: tc.values}); err == nil {
				t.Fatalf("expected error, got nil")
			}
		})
	}
}

func TestBackoff(t *testing.T) {
	base := 2 * time.Second
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 2 * time.Second},
		{1, 2 * time.Second},
		{2, 4 * time.Second},
		{3, 8 * time.Second},
		{10, 128 * time.Second},
		{100, 128 * time.Second},
	}
	for _, tc := range cases {
		if got := Backoff(base, tc.attempt); got != tc.want {
			t.Fatalf("Backoff(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestTerminalState(t *testing.T) {
	for _, state := range []string{"succeeded", "failed", "cancelled", "dead_letter"} {
		if !terminalState(state) {
			t.Fatalf("terminalState(%q) = false", state)
		}
	}
	for _, state := range []string{"queued", "running"} {
		if terminalState(state) {
			t.Fatalf("terminalState(%q) = true", state)
		}
	}
}

func toStringMap(values map[string]any) map[string]string {
	out := make(map[string]string, len(values))
	for k, v := range values {
		out[k], _ = v.(string)
	}
	return out
}
