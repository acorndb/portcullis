package errors

import (
	stderrors "errors"
	"fmt"
	"sort"
	"strings"
)

// Coded is implemented by error types that carry a numeric contract code and its
// symbolic name, so transport layers can map them uniformly without per-domain adapters.
type Coded interface {
	error
	BizCode() int
	BizName() string
	BizMessage() string
	BizMeta() map[string]any
}

// Entry is one record of the business error catalog.
type Entry struct {
	Code         int
	Name         string
	Message      string
	Retryability string // never | safe | contextual
	Domain       string // common | identity | review | execution | query | migration | assistant | diagnostics
}

// CodedError is the canonical coded error. Fields mirror a catalog entry so
// callers can also construct ad-hoc coded errors without a catalog lookup.
type CodedError struct {
	Code    int
	Name    string
	Message string
	Meta    map[string]any
	Detail  string
	Fields  map[string][]string
}

var _ Coded = (*CodedError)(nil)

func (e *CodedError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return e.Name
	}
	return e.Name + ": " + e.Message
}

func (e *CodedError) BizCode() int { return e.Code }
func (e *CodedError) BizName() string {
	if base, _, ok := strings.Cut(e.Name, ":"); ok {
		return base
	}
	return e.Name
}
func (e *CodedError) BizMessage() string { return e.Message }
func (e *CodedError) BizMeta() map[string]any {
	if len(e.Meta) == 0 && e.Detail == "" && len(e.Fields) == 0 {
		return nil
	}
	meta := make(map[string]any, len(e.Meta)+2)
	for k, v := range e.Meta {
		meta[k] = v
	}
	if e.Detail != "" {
		meta["detail"] = e.Detail
	}
	if len(e.Fields) > 0 {
		meta["fields"] = e.Fields
	}
	return meta
}

// WithMeta attaches metadata and returns the receiver for chaining.
func (e *CodedError) WithMeta(meta map[string]any) *CodedError {
	e.Meta = meta
	return e
}

// WithMessage overrides the catalog message.
func (e *CodedError) WithMessage(msg string) *CodedError {
	e.Message = msg
	return e
}

// WithDetail attaches a sanitized operator-facing detail (meta.detail).
func (e *CodedError) WithDetail(detail string) *CodedError {
	e.Detail = detail
	return e
}

// WithFields attaches field-level validation causes (meta.fields).
func (e *CodedError) WithFields(fields map[string][]string) *CodedError {
	e.Fields = fields
	return e
}

// Lookup returns the catalog entry for a code.
func Lookup(code int) (Entry, bool) {
	entry, ok := catalog[code]
	return entry, ok
}

// New returns a coded error for a catalog code. Unknown codes keep the numeric
// code with a neutral name so they still surface as coded errors instead of panics.
func New(code int) *CodedError {
	entry, ok := catalog[code]
	if !ok {
		entry = Entry{Code: code, Name: "UNKNOWN_ERROR", Message: "Unknown business error"}
	}
	return &CodedError{Code: entry.Code, Name: entry.Name, Message: entry.Message}
}

// Shared sentinels. Messages come from the catalog; ErrReferenced carries the
// management-surface copy used when deletion is refused because dependents exist.
var (
	ErrValidationFailed = New(CodeValidationFailed)
	ErrNotFound         = New(CodeResourceNotFound)
	ErrVersionConflict  = New(CodeVersionConflict)
	// ErrConcurrentModification is used by operations with a C1004-only profile:
	// operation-error-profiles declares only CONCURRENT_MODIFICATION (and not VERSION_CONFLICT)
	// for delete/submit/decide/lifecycle/execution/query commands
	// (allowed_errors_are_exhaustive), so If-Match mismatches must surface as 1004.
	ErrConcurrentModification = New(CodeConcurrentModification)
	ErrAlreadyExists          = New(CodeResourceAlreadyExists)
	ErrReferenced             = New(CodeResourceReferenced).WithMessage("Resource is referenced and can only be disabled")
	ErrStateTransition        = New(CodeInvalidStateTransition)
	// ErrInvalidCredentials indicates invalid login credentials (uniform message without leaking account existence).
	ErrInvalidCredentials = New(CodeInvalidCredentials)
	// ErrPasswordManagedByIdentitySource indicates the account is bound to an LDAP/OIDC identity source,
	// so its password cannot be changed via self-service in this system.
	ErrPasswordManagedByIdentitySource = New(CodePasswordManagedByIdentitySource)
)

// Resolve returns the Coded error carried by err, if any.
func Resolve(err error) (Coded, bool) {
	if err == nil {
		return nil, false
	}
	var coded Coded
	if stderrors.As(err, &coded) {
		return coded, true
	}
	return nil, false
}

// AdminLockedError indicates the built-in admin account is locked.
type AdminLockedError struct{}

func (AdminLockedError) Error() string           { return "bizerr: admin password locked" }
func (AdminLockedError) BizCode() int            { return CodeAdminPasswordLocked }
func (AdminLockedError) BizName() string         { return entryOf(CodeAdminPasswordLocked).Name }
func (AdminLockedError) BizMessage() string      { return entryOf(CodeAdminPasswordLocked).Message }
func (AdminLockedError) BizMeta() map[string]any { return nil }

// AdminImmutableError indicates an attempt to delete, demote, or impersonate the sole built-in admin.
type AdminImmutableError struct{}

func (AdminImmutableError) Error() string           { return "bizerr: builtin admin immutable" }
func (AdminImmutableError) BizCode() int            { return CodeAdminImmutable }
func (AdminImmutableError) BizName() string         { return entryOf(CodeAdminImmutable).Name }
func (AdminImmutableError) BizMessage() string      { return entryOf(CodeAdminImmutable).Message }
func (AdminImmutableError) BizMeta() map[string]any { return nil }

// ActiveOrdersError indicates the user is still the submitter of non-terminal change orders.
type ActiveOrdersError struct{ Count int64 }

func (e ActiveOrdersError) Error() string {
	return fmt.Sprintf("bizerr: user has %d active orders", e.Count)
}

func (ActiveOrdersError) BizCode() int    { return CodeUserHasActiveOrders }
func (ActiveOrdersError) BizName() string { return entryOf(CodeUserHasActiveOrders).Name }
func (ActiveOrdersError) BizMessage() string {
	return entryOf(CodeUserHasActiveOrders).Message
}
func (e ActiveOrdersError) BizMeta() map[string]any {
	return map[string]any{"active_order_count": e.Count}
}

func entryOf(code int) Entry {
	entry, _ := Lookup(code)
	return entry
}

// VersionedError attaches the expected optimistic-lock version.
type VersionedError struct {
	Err     error
	Version int64
}

func (e *VersionedError) Error() string { return e.Err.Error() }
func (e *VersionedError) Unwrap() error { return e.Err }

// AllEntries returns every catalog entry sorted by code.
func AllEntries() []Entry {
	out := make([]Entry, 0, len(catalog))
	for _, e := range catalog {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}
