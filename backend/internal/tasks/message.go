// message.go defines the stream message format. Messages carry only the task id and routing hints;
// the payload stays in async_tasks so Redis never holds SQL text or credentials.
package tasks

import (
	"errors"
	"fmt"
	"strconv"
)

const messageVersion = 1

// TaskMessage is the immutable stream envelope for one delivery attempt.
type TaskMessage struct {
	Version int
	TaskID  string
	Kind    string
	Queue   string
	Attempt int
}

// Values renders the message as Redis stream field/value pairs.
func (m TaskMessage) Values() map[string]any {
	return map[string]any{
		"v":       strconv.Itoa(m.Version),
		"task_id": m.TaskID,
		"kind":    m.Kind,
		"queue":   m.Queue,
		"attempt": strconv.Itoa(m.Attempt),
	}
}

// DecodeTaskMessage parses a stream entry; unknown versions are rejected so rolling upgrades never
// misinterpret an envelope written by a newer producer.
func DecodeTaskMessage(msg StreamMessage) (TaskMessage, error) {
	version := msg.Values["v"]
	if version == "" {
		return TaskMessage{}, errors.New("tasks: message missing version")
	}
	v, err := strconv.Atoi(version)
	if err != nil || v < 1 {
		return TaskMessage{}, fmt.Errorf("tasks: invalid message version %q", version)
	}
	if v > messageVersion {
		return TaskMessage{}, fmt.Errorf("tasks: unsupported message version %d", v)
	}
	taskID := msg.Values["task_id"]
	if taskID == "" {
		return TaskMessage{}, errors.New("tasks: message missing task_id")
	}
	kind := msg.Values["kind"]
	if kind == "" {
		return TaskMessage{}, errors.New("tasks: message missing kind")
	}
	attempt, _ := strconv.Atoi(msg.Values["attempt"])
	return TaskMessage{
		Version: v, TaskID: taskID, Kind: kind,
		Queue: msg.Values["queue"], Attempt: attempt,
	}, nil
}
