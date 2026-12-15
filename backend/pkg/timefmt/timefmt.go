// Package timefmt renders wire timestamps consistently across the HTTP surface.
package timefmt

import "time"

// RFC3339 renders t in UTC using the RFC3339 layout shared by every v1 view.
func RFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// RFC3339Ptr renders the pointed-to time, or returns nil when t is nil.
func RFC3339Ptr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := RFC3339(*t)
	return &s
}
