// service.go datasource application service: CRUD, per-Purpose credential replacement, connection test tasks,
// capability resolution, identity fingerprinting, and reference-protected deletion (02-datasource-management-prd).
package database

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	"github.com/acorndb/portcullis/backend/internal/tasks"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AdminView is the API response view; credential_status expresses only Presence and never contains secrets.
type AdminView struct {
	ID                    int64           `json:"id"`
	Name                  string          `json:"name"`
	Engine                string          `json:"engine"`
	CompatibilityMode     string          `json:"compatibility_mode"`
	DeploymentKind        string          `json:"deployment_kind"`
	Host                  string          `json:"host"`
	Port                  int             `json:"port"`
	DatabaseName          *string         `json:"database_name"`
	Enabled               bool            `json:"enabled"`
	TestPurpose           string          `json:"test_purpose"`
	CredentialStatus      map[string]bool `json:"credential_status"`
	TLSVerified           bool            `json:"tls_verified"`
	ReferencedByFlowCount int64           `json:"referenced_by_flow_count"`
	Version               int64           `json:"version"`
	CreatedAt             time.Time       `json:"created_at"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

// CredentialInput maps to OpenAPI CredentialWrite (three explicit edit modes):
// password = replace; reuse_credential_purpose pointing to another purpose = reuse;
// equal to its own purpose = keep (copies the existing full credential, valid only when that row already exists).
type CredentialInput struct {
	Purpose  string `json:"purpose"`
	Username string `json:"username"`
	Password *struct {
		Value string `json:"value"`
	} `json:"password"`
	ReuseCredentialPurpose *string `json:"reuse_credential_purpose"`
}

// TLSInput maps to the object form of OpenAPI DatabaseTLSWrite (write-only SecretInput).
type TLSInput struct {
	CAPem *struct {
		Value string `json:"value"`
	} `json:"ca_pem"`
	ClientCertPEM *struct {
		Value string `json:"value"`
	} `json:"client_cert_pem"`
	ClientKeyPEM *struct {
		Value string `json:"value"`
	} `json:"client_key_pem"`
}

// TLSWriteField distinguishes the three states of the tls payload (RCP-20261016-DATASOURCE-TLS-KEEP):
// omitted key = keep existing material and tls_verified (Set=false); explicit null = remove all
// material and revert to plaintext (Set=true, Null=true); object = full replacement (Value != nil,
// replacement object must carry a non-null ca_pem). On create, omitted is equivalent to null (no existing material to keep).
type TLSWriteField struct {
	Set   bool
	Null  bool
	Value *TLSInput
}

// WriteInput maps to OpenAPI DatabaseWrite.
type WriteInput struct {
	Name              string  `json:"name"`
	Engine            string  `json:"engine"`
	CompatibilityMode string  `json:"compatibility_mode"`
	DeploymentKind    string  `json:"deployment_kind"`
	Host              string  `json:"host"`
	Port              int     `json:"port"`
	DatabaseName      *string `json:"database_name"`
	VersionConstraint string  `json:"version_constraint"`
	Enabled           bool    `json:"enabled"`
	// TestPurpose is the connection test purpose (§18.61). nil = default, falling back to
	// review under full-replacement semantics (DatabaseWrite declares default review; omitting resets it).
	TestPurpose *string           `json:"test_purpose"`
	Credentials []CredentialInput `json:"credentials"`
	TLS         TLSWriteField     `json:"tls"`
}

// ActorRef describes the actor initiating a management operation.
type ActorRef struct {
	UserID   int64
	Username string
}

// Service is the datasource application service.
type Service struct {
	db       *gorm.DB
	factory  *Factory
	crypter  *crypto.Crypter
	audit    *auditlog.Recorder
	probeMu  sync.Map // datasource_id -> last probe time (connection test rate limiting)
	lastCaps sync.Map // datasource_id -> cachedCapabilities from the latest successful probe
	// taskDB keeps the async connection-test task queue on its current store
	// until the tasks domain migrates. Nil falls back to db.
	taskDB *gorm.DB
}

// SetTaskDB points the async task queue at its store. Must be called before serving.
func (s *Service) SetTaskDB(db *gorm.DB) { s.taskDB = db }

func (s *Service) taskDBOrDefault() *gorm.DB {
	if s.taskDB != nil {
		return s.taskDB
	}
	return s.db
}

// taskTable returns the physical async-task table in the MySQL metadata store.
func (s *Service) taskTable() string { return "t_async_tasks" }

// checkPendingTaskCapacity enforces the shared queue bound on the task store.
func (s *Service) checkPendingTaskCapacity(ctx context.Context) error {
	limit := tasks.PendingMaximum()
	var count int64
	if err := s.taskDBOrDefault().WithContext(ctx).Raw(
		`select count(*) from (select 1 from `+s.taskTable()+
			` where state in ('queued', 'running') limit ?) pending`, limit,
	).Scan(&count).Error; err != nil {
		return err
	}
	if count >= limit {
		return tasks.ErrQueueFull
	}
	return nil
}

type cachedCapabilities struct {
	purpose  string
	view     CapabilitiesView
	cachedAt time.Time
}

// validateWrite validates a write payload (lengths, enums, unique credential Purposes, mutually exclusive edit modes, and TLS material shape).
func validateWrite(in *WriteInput) error {
	if in.Name == "" || len(in.Name) > 128 || in.Host == "" || len(in.Host) > 253 {
		return bizerr.ErrValidationFailed
	}
	if in.Port < 1 || in.Port > 65535 || len(in.VersionConstraint) > 64 {
		return bizerr.ErrValidationFailed
	}
	if in.DeploymentKind != "native" && in.DeploymentKind != "cloud" {
		return bizerr.ErrValidationFailed
	}
	if !engineModeOK(in.Engine, in.CompatibilityMode) {
		return bizerr.ErrValidationFailed
	}
	if in.TestPurpose != nil && *in.TestPurpose != "review" &&
		*in.TestPurpose != "query" && *in.TestPurpose != "execution" {
		return bizerr.ErrValidationFailed
	}
	if len(in.Credentials) < 1 || len(in.Credentials) > 3 {
		return bizerr.ErrValidationFailed
	}
	seen := map[string]bool{}
	for _, c := range in.Credentials {
		if c.Purpose != "review" && c.Purpose != "query" && c.Purpose != "execution" {
			return bizerr.ErrValidationFailed
		}
		if seen[c.Purpose] {
			return bizerr.ErrValidationFailed
		}
		seen[c.Purpose] = true
		hasPassword := c.Password != nil && c.Password.Value != ""
		hasReuse := c.ReuseCredentialPurpose != nil && *c.ReuseCredentialPurpose != ""
		if hasPassword && hasReuse {
			// Providing both password and reuse_credential_purpose is an ambiguous mode error.
			return bizerr.ErrValidationFailed
		}
		if !hasPassword && !hasReuse {
			// Caller must explicitly choose one of replace, reuse, or keep.
			return bizerr.ErrValidationFailed
		}
		if hasReuse && *c.ReuseCredentialPurpose != "review" &&
			*c.ReuseCredentialPurpose != "query" && *c.ReuseCredentialPurpose != "execution" {
			return bizerr.ErrValidationFailed
		}
		if hasPassword && c.Username == "" {
			// replace: new SecretInput must be accompanied by a username.
			return bizerr.ErrValidationFailed
		}
		if hasReuse && *c.ReuseCredentialPurpose != c.Purpose && c.Username == "" {
			// cross-purpose reuse: the new purpose row carries its own username.
			return bizerr.ErrValidationFailed
		}
		if hasReuse && *c.ReuseCredentialPurpose == c.Purpose && c.Username != "" {
			// keep: copies the existing complete credential (including username), so the request must not supply a username.
			return bizerr.ErrValidationFailed
		}
	}
	return validateTLS(in.TLS.Value)
}

// Replace performs a full replacement of a datasource definition (optimistic lock).
// Before disabling (enabled=false), verifies that no running execution tasks exist for this datasource.
// SEC-0026: changing endpoint-family fields (engine/compatibility_mode/host/port) clears
// identity_fingerprint and probe metadata — fingerprint comparisons for frozen approvals and Query Sessions
// will fail closed (identity_changed), forcing a fresh connection test to rebuild the identity fingerprint
// so approved orders and sessions never silently follow a new target.
func (s *Service) Replace(ctx context.Context, actor ActorRef, id int64, expectVersion int64, in *WriteInput, meta auditMeta) (*AdminView, error) {
	if err := validateWrite(in); err != nil {
		return nil, err
	}
	if err := s.validateTargetEndpoint(ctx, in.Host, in.Port, ptr.Deref(in.DatabaseName)); err != nil {
		return nil, err
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row DatabaseModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return bizerr.ErrNotFound
			}
			return err
		}
		if row.Version != expectVersion {
			return bizerr.ErrVersionConflict
		}
		if row.Enabled && !in.Enabled {
			if err := assertNoRunningTasks(ctx, tx, id); err != nil {
				return err
			}
		}
		updates := map[string]any{
			"name": in.Name, "engine": in.Engine,
			"compatibility_mode": in.CompatibilityMode, "deployment_kind": in.DeploymentKind,
			"host": in.Host, "port": in.Port, "database_name": in.DatabaseName,
			"version_constraint": resolveReplaceVersionConstraint(in, row.VersionConstraint), "enabled": in.Enabled,
			"test_purpose": testPurposeOrDefault(in),
			"version":      gorm.Expr("version + 1"), "updated_at": time.Now().UTC(),
		}
		// Endpoint-family change -> clear frozen identity (SEC-0026: fingerprint material covers
		// engine/host/port, and compatibility_mode determines the wire protocol family so it is treated
		// as an endpoint change as well). Once cleared, TestConnection is the sole path to rebuild the fingerprint.
		if row.Engine != in.Engine || row.CompatibilityMode != in.CompatibilityMode ||
			row.Host != in.Host || row.Port != in.Port {
			updates["identity_fingerprint"] = nil
			updates["metadata"] = []byte("{}")
		}
		if err := tx.Model(&DatabaseModel{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			if dbtx.IsUniqueViolation(err) {
				return bizerr.ErrAlreadyExists
			}
			return err
		}
		if err := s.replaceCredentials(ctx, tx, id, in.Credentials); err != nil {
			return err
		}
		// Replace tri-state dispatch (RCP-20261016): omitted = keep existing material and
		// tls_verified (content unchanged, re-sealed across the new purpose set, R1 High-1);
		// null = explicit removal; object = full replacement.
		switch {
		case !in.TLS.Set:
			return s.keepTLSMaterials(ctx, tx, id, in.Credentials)
		case in.TLS.Null:
			return s.replaceTLSMaterials(ctx, tx, id, in.Credentials, nil)
		default:
			return s.replaceTLSMaterials(ctx, tx, id, in.Credentials, in.TLS.Value)
		}
	})
	if err != nil {
		return nil, err
	}
	s.lastCaps.Delete(id)
	s.auditChange(ctx, actor, "datasource.updated", "replace_datasource", id, "succeeded", meta, nil)
	return s.Get(ctx, id)
}

// runningTaskStates matches execution_attempts active states.
var runningTaskStates = []string{"created", "preflight", "running", "cancelling", "result_unknown"}

type errDatabaseBusy struct{ Count int64 }

// ListFilters holds per-column filters for the admin datasource list (RCP-20261105-ADMIN-LIST-FIELD-FILTERS).
// Zero values mean the filter was omitted; all active filters narrow results via AND and compose with q.
type ListFilters struct {
	Engine            string // mysql|postgresql|tidb|oceanbase|polardb
	CompatibilityMode string // mysql|postgresql
	CredentialMode    string // read_write = has enabled execution credential; read_only = none
	Referenced        *bool  // true = referenced by >= 1 flow stage; false = unreferenced
}

// credentialExecutionExists returns the EXISTS subquery fragment for read_write filtering:
// checks only existence of an enabled execution credential without ever reading secret material.
const credentialExecutionExists = `exists (select 1 from t_database_credentials dc
 where dc.database_id = t_databases.id and dc.enabled = true and dc.purpose = 'execution')`

// workOrderReferenceExists returns the EXISTS subquery fragment for referenced filtering.
const workOrderReferenceExists = `exists (select 1 from t_work_orders wo where wo.primary_database_id = t_databases.id)`

// CapabilitiesView maps to OpenAPI DatabaseCapabilities.
type CapabilitiesView struct {
	DatabaseID          int64           `json:"datasource_id"`
	DetectedVersion     string          `json:"detected_version"`
	IdentityFingerprint string          `json:"identity_fingerprint"`
	Capabilities        map[string]bool `json:"capabilities"`
	CheckedAt           time.Time       `json:"checked_at"`
}

// TestAndCapabilities executes a connection probe, resolves the capability matrix, and persists the identity fingerprint.
// Probe failures return a business error (3010) without updating the fingerprint.
func (s *Service) TestAndCapabilities(ctx context.Context, id int64, purpose string) (*CapabilitiesView, *tasks.AsyncTaskModel, error) {
	if purpose != "review" && purpose != "query" && purpose != "execution" {
		return nil, nil, bizerr.ErrValidationFailed
	}
	if last, ok := s.probeMu.Load(id); ok {
		if t, ok := last.(time.Time); ok && time.Since(t) < testInterval {
			return nil, nil, ErrTestRateLimited
		}
	}
	if err := s.checkPendingTaskCapacity(ctx); err != nil {
		return nil, nil, err
	}
	s.probeMu.Store(id, time.Now())

	now := time.Now().UTC()
	task := tasks.AsyncTaskModel{
		Kind: "admin_connection_test", State: "queued",
		AggregateType: ptr.NonZero("datasource"), AggregateID: ptr.NonZero(id),
		Input:         []byte(`{"purpose":"` + purpose + `"}`),
		ProgressTotal: 1, ProgressUnit: "step", FenceToken: 1,
		Queue: tasks.DefaultQueue, MaxAttempts: tasks.DefaultMaxAttempts,
		NextAttemptAt: now, InputVersion: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.taskDBOrDefault().WithContext(ctx).Table(s.taskTable()).Create(&task).Error; err != nil {
		return nil, nil, err
	}
	finished := false
	finish := func(state string, code *int32, failure *string, resultRef *string) {
		finished = true
		now := time.Now().UTC()
		task.State = state
		task.BusinessErrCode = code
		task.FailureName = failure
		task.ResultRef = resultRef
		task.FinishedAt = &now
		task.UpdatedAt = now
		task.ProgressCompleted = 1
		_ = s.taskDBOrDefault().WithContext(context.WithoutCancel(ctx)).Table(s.taskTable()).
			Where("id = ?", task.ID).
			Updates(map[string]any{
				"state": state, "business_err_code": code, "failure_name": failure,
				"result_ref": resultRef, "finished_at": now, "updated_at": now,
				"progress_completed": 1,
			}).Error
	}
	defer func() {
		if !finished {
			finish("failed", int32Ptr(3010), ptr.NonZero("internal_error"), nil)
		}
	}()

	var ds DatabaseModel
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&ds).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			finish("failed", int32Ptr(1002), ptr.NonZero("resource_not_found"), nil)
			return nil, &task, bizerr.ErrNotFound
		}
		return nil, &task, err
	}
	var cred DatabaseCredentialModel
	probePurposes := []string{purpose}
	if purpose == "review" {
		probePurposes = append(probePurposes, "query")
	} else if purpose == "query" {
		probePurposes = append(probePurposes, "review")
	}
	resolvedPurpose := ""
	var credErr error
	for _, candidate := range probePurposes {
		credErr = s.db.WithContext(ctx).
			Where("database_id = ? and purpose = ? and enabled = true", id, candidate).
			First(&cred).Error
		if credErr == nil {
			resolvedPurpose = candidate
			break
		}
		if !errors.Is(credErr, gorm.ErrRecordNotFound) {
			break
		}
	}
	if resolvedPurpose == "" {
		finish("failed", int32Ptr(3010), ptr.NonZero("credential_missing"), nil)
		// §18.76 supplement (owner ruling: datasource connection test surfaces diagnostic detail along the same path as Provider rejection reasons):
		// failure sentinel carries operator-readable Detail, which errmap attaches to meta.detail for inline display.
		return nil, &task, fmt.Errorf("%w: purpose %s", ErrCredentialMissing, purpose)
	}
	var tlsMat DatabaseTLSMaterialModel
	tlsPurposes := []string{resolvedPurpose}
	if resolvedPurpose != purpose {
		tlsPurposes = append(tlsPurposes, purpose)
	}
	for _, tlsPurpose := range tlsPurposes {
		if err := s.db.WithContext(ctx).
			Where("database_id = ? and purpose = ?", id, tlsPurpose).
			First(&tlsMat).Error; err == nil {
			break
		}
	}

	probe, probeErr := s.factory.Probe(ctx, &ds, &cred, &tlsMat)
	if probeErr != nil {
		finish("failed", int32Ptr(3010), ptr.NonZero("connection_failed"), nil)
		return nil, &task, fmt.Errorf("%w: %v", ErrConnectionFailed{}, probeErr)
	}
	fingerprint, err := s.factory.IdentityFingerprint(&ds, probe.InstanceMarker)
	if err != nil {
		finish("failed", int32Ptr(3010), ptr.NonZero("fingerprint_failed"), nil)
		return nil, &task, err
	}
	target, caps, flavor, tier, notice, err := ResolveCapabilitiesWithProbe(
		ds.Engine, ds.CompatibilityMode, probe.ServerVersion, probe.RawVersionBanner,
	)
	if err != nil {
		finish("failed", int32Ptr(3010), ptr.NonZero("capability_unresolved"), nil)
		return nil, &task, err
	}
	// Persist fingerprint and detected version/flavor (remains stable when database identity is unchanged).
	metadataBytes, resultRefBytes, err := buildProbePayloads(
		target, probe.DurationMS, probe.ServerVersion, flavor, tier, notice,
	)
	if err != nil {
		return nil, &task, err
	}
	if err := s.db.WithContext(ctx).Model(&DatabaseModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"identity_fingerprint": fingerprint,
			"metadata":             metadataBytes,
			"updated_at":           time.Now().UTC(),
		}).Error; err != nil {
		return nil, &task, err
	}
	resultRef := string(resultRefBytes)
	finish("succeeded", nil, nil, ptr.NonZero(resultRef))
	view := CapabilitiesView{
		DatabaseID: id, DetectedVersion: probe.ServerVersion,
		IdentityFingerprint: fingerprint, Capabilities: caps,
		CheckedAt: time.Now().UTC(),
	}
	s.lastCaps.Store(id, cachedCapabilities{
		purpose:  purpose,
		view:     cloneCapabilitiesView(&view),
		cachedAt: time.Now(),
	})
	return &view, &task, nil
}

// TestInterval is the minimum interval between connection tests (429 rate-limit window).
const testInterval = 5 * time.Second

// ErrTestRateLimited indicates connection testing is rate-limited.
var ErrTestRateLimited = errors.New("datasource: connection test rate limited")

// ErrCapacityExhausted indicates the durable async_tasks queue has reached its pending limit.
var ErrCapacityExhausted = tasks.ErrQueueFull

// ErrConnectionFailed indicates a connection probe failure (mapped to 3010 DATABASE_UNAVAILABLE).
type ErrConnectionFailed struct{}

// ErrEndpointForbidden indicates a datasource endpoint failed create/replace address guard checks
// (mapped to declared 1001 VALIDATION_FAILED with safe diagnostic detail and host field metadata).
type ErrEndpointForbidden struct {
	Err error
}

// auditMeta carries request context metadata (isomorphic to identity.RequestMeta to avoid circular imports).
type auditMeta struct {
	RequestID string
}

// ErrTaskNotFound reports an unknown async task.
var ErrTaskNotFound = errors.New("datasource: task not found")

// TaskByID loads an async task by ID.
func (s *Service) TaskByID(ctx context.Context, taskID int64) (*tasks.AsyncTaskModel, error) {
	var task tasks.AsyncTaskModel
	if err := s.taskDBOrDefault().WithContext(ctx).Table(s.taskTable()).Where("id = ?", taskID).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	return &task, nil
}
