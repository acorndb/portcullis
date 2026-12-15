package settings

import (
	"context"
	"time"
)

// TimezoneName returns the active IANA timezone identifier for general.system_timezone.
func (s *Service) TimezoneName(ctx context.Context) string {
	return s.repo.TimezoneName(ctx)
}

// TimezoneLocation returns the active *time.Location for general.system_timezone.
func (s *Service) TimezoneLocation(ctx context.Context) *time.Location {
	return s.repo.TimezoneLocation(ctx)
}
