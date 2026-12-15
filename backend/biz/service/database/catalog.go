// Package database is the application layer for the database domain: the
// MySQL-backed catalog reads (Reader) used by the database-first surfaces and
// the administrative CRUD, credential, probe and connection-test service
// (Service). Both read and write credentials as write-only envelopes from the
// same MySQL metadata store.
package database

import (
	"context"
	"strconv"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
)

// View is the list/detail projection of one database.
type View struct {
	ID                    int64
	Name                  string
	Engine                string
	CompatibilityMode     string
	DeploymentKind        string
	Host                  string
	Port                  int
	DatabaseName          *string
	Enabled               bool
	CredentialStatus      map[string]bool
	TLSVerified           bool
	ReferencedByFlowCount int64
	Version               int64
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type Reader struct {
	repo *databasemodel.Repo
}

func NewReader(repo *databasemodel.Repo) *Reader {
	return &Reader{repo: repo}
}

func (s *Reader) List(ctx context.Context, limit int, after, search string) ([]View, *string, error) {
	if err := validateLimit(limit); err != nil {
		return nil, nil, err
	}
	rows, next, err := s.repo.List(ctx, limit, after, search)
	if err != nil {
		return nil, nil, err
	}
	views, err := s.views(ctx, rows)
	if err != nil {
		return nil, nil, err
	}
	return views, formatCursor(next), nil
}

func (s *Reader) ListScoped(ctx context.Context, ids []int64, search string, limit int, after string) ([]View, *string, error) {
	if err := validateLimit(limit); err != nil {
		return nil, nil, err
	}
	rows, next, err := s.repo.ListScoped(ctx, ids, search, limit, after)
	if err != nil {
		return nil, nil, err
	}
	views, err := s.views(ctx, rows)
	if err != nil {
		return nil, nil, err
	}
	return views, formatCursor(next), nil
}

func (s *Reader) Get(ctx context.Context, id int64) (*View, error) {
	row, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	views, err := s.views(ctx, []databasemodel.DatabaseModel{*row})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, bizerr.ErrNotFound
	}
	return &views[0], nil
}

func (s *Reader) IDsCreatedBy(ctx context.Context, userID int64) ([]int64, error) {
	return s.repo.IDsCreatedBy(ctx, userID)
}

func (s *Reader) views(ctx context.Context, rows []databasemodel.DatabaseModel) ([]View, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	credentials, err := s.repo.CredentialPurposes(ctx, ids)
	if err != nil {
		return nil, err
	}
	tls, err := s.repo.TLSVerified(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		status := credentials[row.ID]
		if status == nil {
			status = map[string]bool{}
		}
		out = append(out, View{
			ID:                    row.ID,
			Name:                  row.Name,
			Engine:                row.Engine,
			CompatibilityMode:     row.CompatibilityMode,
			DeploymentKind:        row.DeploymentKind,
			Host:                  row.Host,
			Port:                  row.Port,
			DatabaseName:          row.DatabaseName,
			Enabled:               row.Enabled,
			CredentialStatus:      status,
			TLSVerified:           tls[row.ID],
			ReferencedByFlowCount: 0,
			Version:               row.Version,
			CreatedAt:             row.CreatedAt,
			UpdatedAt:             row.UpdatedAt,
		})
	}
	return out, nil
}

func validateLimit(limit int) error {
	if limit < 1 || limit > 200 {
		return bizerr.ErrValidationFailed
	}
	return nil
}

func formatCursor(id *int64) *string {
	if id == nil {
		return nil
	}
	c := strconv.FormatInt(*id, 10)
	return &c
}
