package identity

import (
	"context"
)

// AdminUser is the minimal approver projection other domains freeze into their
// own snapshots (the /api/v1 work-order L2 approval step).
type AdminUser struct {
	ID          int64
	Username    string
	DisplayName string
}

// AdminUsers returns every user eligible to act as an admin approver
// (builtin admin or role=admin), ordered by creation time so the frozen actor
// list is stable between submissions.
func (s *Service) AdminUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.repo.ListAdminUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminUser, 0, len(rows))
	for i := range rows {
		out = append(out, AdminUser{ID: rows[i].ID, Username: rows[i].Username, DisplayName: rows[i].DisplayName})
	}
	return out, nil
}
