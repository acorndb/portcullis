package realtime

import "strings"

// SplitSubject splits an aggregate subject such as "query-sessions/<uuid>" or
// "flow:<id>" into its prefix and id. The id is empty when no separator exists.
func SplitSubject(subject string) (prefix, id string) {
	if idx := strings.LastIndexByte(subject, '/'); idx >= 0 {
		return subject[:idx], subject[idx+1:]
	}
	if idx := strings.LastIndexByte(subject, ':'); idx >= 0 {
		return subject[:idx], subject[idx+1:]
	}
	return subject, ""
}

// AggregateFromSubject returns the aggregate id encoded in a subject, falling
// back to the whole subject when it carries no id.
func AggregateFromSubject(subject string) string {
	if _, id := SplitSubject(subject); id != "" {
		return id
	}
	return subject
}
