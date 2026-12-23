// service_probe.go holds service domain helpers and operations.
package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
)

// Create creates a datasource (initial creation does not require reachability; connectivity is verified by the test task).
func (s *Service) Create(ctx context.Context, actor ActorRef, in *WriteInput, meta auditMeta) (*AdminView, error) {
	if err := validateWrite(in); err != nil {
		return nil, err
	}
	if err := s.validateTargetEndpoint(ctx, in.Host, in.Port, ptr.Deref(in.DatabaseName)); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	versionConstraint := resolveCreateVersionConstraint(in)
	row := DatabaseModel{
		Name: in.Name, Engine: in.Engine,
		CompatibilityMode: in.CompatibilityMode, DeploymentKind: in.DeploymentKind,
		Host: in.Host, Port: in.Port, DatabaseName: in.DatabaseName,
		VersionConstraint: &versionConstraint, Enabled: in.Enabled,
		TestPurpose: testPurposeOrDefault(in),
		Metadata:    []byte("{}"), Version: 1,
		CreatedByUserID: actor.UserID, CreatedAt: now, UpdatedAt: now,
	}
	err := s.repo.Transaction(ctx, func(tx *databasemodel.Tx) error {
		if err := tx.CreateDatabase(ctx, &row); err != nil {
			if dbtx.IsUniqueViolation(err) {
				return bizerr.ErrAlreadyExists
			}
			return err
		}
		if err := s.replaceCredentials(ctx, tx, row.ID, in.Credentials); err != nil {
			return err
		}
		// Create tri-state: omitted is equivalent to null (no existing material to keep) -> nil;
		// object -> seal across all purposes (validateWrite already enforced ca_pem).
		var tlsObj *TLSInput
		if in.TLS.Set && !in.TLS.Null {
			tlsObj = in.TLS.Value
		}
		return s.replaceTLSMaterials(ctx, tx, row.ID, in.Credentials, tlsObj)
	})
	if err != nil {
		return nil, err
	}
	s.auditChange(ctx, actor, "datasource.created", "create_datasource", row.ID, "succeeded", meta, map[string]any{"engine": row.Engine})
	return s.getView(ctx, &row)
}

func resolveCreateVersionConstraint(in *WriteInput) string {
	vc := strings.TrimSpace(in.VersionConstraint)
	if vc == "" {
		return DefaultVersionConstraint(in.Engine, in.CompatibilityMode)
	}
	return vc
}

func resolveReplaceVersionConstraint(in *WriteInput, existing string) string {
	vc := strings.TrimSpace(in.VersionConstraint)
	if vc != "" {
		return vc
	}
	if prev := strings.TrimSpace(existing); prev != "" {
		return prev
	}
	return DefaultVersionConstraint(in.Engine, in.CompatibilityMode)
}

func (e errDatabaseBusy) Error() string {
	return fmt.Sprintf("datasource: %d running tasks block disable", e.Count)
}

// Delete performs reference-protected deletion: datasources ever referenced by flow templates, snapshots,
// or query capabilities can only be disabled (returning 1107); physical deletion is restricted to zero references.
func (s *Service) Delete(ctx context.Context, actor ActorRef, id int64, expectVersion int64, meta auditMeta) error {
	err := s.repo.Transaction(ctx, func(tx *databasemodel.Tx) error {
		row, err := tx.LockDatabase(ctx, id)
		if err != nil {
			return err
		}
		if row.Version != expectVersion {
			return bizerr.ErrConcurrentModification
		}
		refs, err := tx.CountWorkOrders(ctx, id)
		if err != nil {
			return err
		}
		if refs > 0 {
			return bizerr.ErrReferenced
		}
		// Credentials, TLS materials, and SQL diagnostics data cascade on delete (logical-relations: delete_source).
		return tx.DeleteDatabaseCascade(ctx, id)
	})
	if err == nil {
		s.lastCaps.Delete(id)
		// Audit has its own store; keep it out of the datasource transaction.
		_ = s.audit.Audit(ctx, nil, auditlog.AuditInput{
			EventType: "datasource.deleted", ActorKind: "user",
			ActorID: &actor.UserID, ActorUsername: &actor.Username,
			ResourceType: "datasource", ResourceID: &id,
			Action: "delete_datasource", Outcome: "succeeded",
			RequestID: ptr.NonZero(meta.RequestID),
		})
	}
	return err
}

// Get and List return API views.
func (s *Service) Get(ctx context.Context, id int64) (*AdminView, error) {
	row, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.getView(ctx, row)
}

// StoredTestPurpose returns the persisted connection test purpose of a datasource (§18.61; NOT NULL
// defaulting to review). The capabilities endpoint selects probe credentials using this value (§18.73).
func (s *Service) StoredTestPurpose(ctx context.Context, id int64) (string, error) {
	return s.repo.StoredTestPurpose(ctx, id)
}

// List returns a paginated list of views (search = case-insensitive substring on name/host, §18.73 server-side q;
// filters apply per-column narrowing).
func (s *Service) List(ctx context.Context, limit int, after, search string, filters ListFilters) ([]AdminView, *string, error) {
	if limit < 1 || limit > 200 {
		return nil, nil, bizerr.ErrValidationFailed
	}
	switch filters.Engine {
	case "", "mysql", "postgresql", "tidb", "oceanbase", "polardb":
	default:
		return nil, nil, bizerr.ErrValidationFailed
	}
	switch filters.CompatibilityMode {
	case "", "mysql", "postgresql":
	default:
		return nil, nil, bizerr.ErrValidationFailed
	}
	switch filters.CredentialMode {
	case "", "read_write", "read_only":
	default:
		return nil, nil, bizerr.ErrValidationFailed
	}
	rows, next, err := s.repo.AdminList(ctx, limit, after, search, filters)
	if err != nil {
		return nil, nil, err
	}
	views := make([]AdminView, 0, len(rows))
	for i := range rows {
		v, err := s.getView(ctx, &rows[i])
		if err != nil {
			return nil, nil, err
		}
		views = append(views, *v)
	}
	return views, next, nil
}

func (s *Service) getView(ctx context.Context, row *DatabaseModel) (*AdminView, error) {
	view := AdminView{
		ID: row.ID, Name: row.Name, Engine: row.Engine,
		CompatibilityMode: row.CompatibilityMode, DeploymentKind: row.DeploymentKind,
		Host: row.Host, Port: row.Port, DatabaseName: row.DatabaseName,
		Enabled: row.Enabled, TestPurpose: row.TestPurpose, CredentialStatus: map[string]bool{},
		Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	purposes, err := s.repo.CredentialPurposes(ctx, []int64{row.ID})
	if err != nil {
		return nil, err
	}
	for purpose := range purposes[row.ID] {
		view.CredentialStatus[purpose] = true
	}
	tlsVerified, err := s.repo.TLSVerified(ctx, []int64{row.ID})
	if err != nil {
		return nil, err
	}
	view.TLSVerified = tlsVerified[row.ID]
	refCount, err := s.repo.WorkOrderReferenceCount(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	view.ReferencedByFlowCount = refCount
	return &view, nil
}

// Capabilities returns the capability matrix for a datasource. When a matching
// TestAndCapabilities probe succeeded within the rate-limit window, it serves
// that fresh snapshot directly so the immediate post-test GET /capabilities
// read never collides with the 5-second connection-test rate limit or creates
// a duplicate probe task.
func (s *Service) Capabilities(ctx context.Context, id int64, purpose string) (*CapabilitiesView, error) {
	if purpose != "review" && purpose != "query" && purpose != "execution" {
		return nil, bizerr.ErrValidationFailed
	}
	if raw, ok := s.lastCaps.Load(id); ok {
		if cached, ok := raw.(cachedCapabilities); ok && cached.purpose == purpose && time.Since(cached.cachedAt) < testInterval {
			v := cloneCapabilitiesView(&cached.view)
			return &v, nil
		}
	}
	caps, _, err := s.TestAndCapabilities(ctx, id, purpose)
	return caps, err
}

func (ErrConnectionFailed) Error() string { return "datasource: connection failed" }

func (e ErrEndpointForbidden) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return "datasource: target address forbidden"
}

func (e ErrEndpointForbidden) Unwrap() []error {
	return []error{bizerr.ErrValidationFailed, e.Err}
}

func (s *Service) auditChange(ctx context.Context, actor ActorRef, eventType, action string, resourceID int64, outcome string, meta auditMeta, extra map[string]any) {
	_ = s.audit.Audit(ctx, nil, auditlog.AuditInput{
		EventType: eventType, ActorKind: "user", ActorID: &actor.UserID, ActorUsername: &actor.Username,
		ResourceType: "datasource", ResourceID: &resourceID, Action: action, Outcome: outcome,
		RequestID: ptr.NonZero(meta.RequestID), Metadata: extra,
	})
}

func int32Ptr(i int) *int32 { v := int32(i); return &v }
