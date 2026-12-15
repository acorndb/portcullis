// states.go defines the Query session and capability state machines. Any
// undeclared (state, trigger) pair returns an error (fail closed).
package query

import "errors"

// SessionState is the controlled vocabulary for query_sessions.state.
type SessionState string

const (
	SessionActive   SessionState = "active"
	SessionClosed   SessionState = "closed"
	SessionRevoked  SessionState = "revoked"
	SessionExpired  SessionState = "expired"
	SessionUserGone SessionState = "user_deleted"
)

// TerminalSession reports whether s is a terminal Session state.
func TerminalSession(s SessionState) bool { return s != SessionActive }

// SessionTrigger is a state machine trigger on a Session.
type SessionTrigger string

const (
	SessionClose        SessionTrigger = "close"
	SessionGrantRevoked SessionTrigger = "grant_revoked"
	SessionGrantExpired SessionTrigger = "grant_expired"
	SessionUserDeleted  SessionTrigger = "user_deleted"
)

var sessionEdges = map[SessionState]map[SessionTrigger]SessionState{
	SessionActive: {
		SessionClose:        SessionClosed,
		SessionGrantRevoked: SessionRevoked,
		SessionGrantExpired: SessionExpired,
		SessionUserDeleted:  SessionUserGone,
	},
}

// SessionTransition returns the next Session state, or an error for undeclared transitions.
func SessionTransition(s SessionState, t SessionTrigger) (SessionState, error) {
	edges, ok := sessionEdges[s]
	if !ok {
		return "", illegal("query_session", string(s), string(t))
	}
	next, ok := edges[t]
	if !ok {
		return "", illegal("query_session", string(s), string(t))
	}
	return next, nil
}

// AllSessionStates lists all valid Session states.
func AllSessionStates() []SessionState {
	return []SessionState{SessionActive, SessionClosed, SessionRevoked,
		SessionExpired, SessionUserGone}
}

// CapabilityState is the controlled vocabulary for query_session_capabilities.state.
type CapabilityState string

const (
	CapActive      CapabilityState = "active"
	CapUnavailable CapabilityState = "datasource_unavailable"
	CapIdentity    CapabilityState = "identity_changed"
)

// TerminalCapability reports whether s is a terminal capability state (identity_changed is unrecoverable).
func TerminalCapability(s CapabilityState) bool { return s == CapIdentity }

// CapabilityTrigger is a state machine trigger on a session capability row.
type CapabilityTrigger string

// Trigger names align with the state-machines.json event vocabulary
// (datasource_unavailable / same_identity_recovered / different_identity_detected).
const (
	CapDatabaseUnavailable   CapabilityTrigger = "datasource_unavailable"
	CapSameIdentityRecovered CapabilityTrigger = "same_identity_recovered"
	CapDifferentIdentity     CapabilityTrigger = "different_identity_detected"
)

var capabilityEdges = map[CapabilityState]map[CapabilityTrigger]CapabilityState{
	CapActive: {
		CapDatabaseUnavailable: CapUnavailable,
		CapDifferentIdentity:   CapIdentity,
	},
	CapUnavailable: {
		CapSameIdentityRecovered: CapActive,
		CapDifferentIdentity:     CapIdentity,
	},
}

// CapabilityTransition returns the next capability state, or an error for undeclared transitions.
func CapabilityTransition(s CapabilityState, t CapabilityTrigger) (CapabilityState, error) {
	edges, ok := capabilityEdges[s]
	if !ok {
		return "", illegal("query_session_datasource", string(s), string(t))
	}
	next, ok := edges[t]
	if !ok {
		return "", illegal("query_session_datasource", string(s), string(t))
	}
	return next, nil
}

// AllCapabilityStates lists all valid capability states.
func AllCapabilityStates() []CapabilityState {
	return []CapabilityState{CapActive, CapUnavailable, CapIdentity}
}

// StepState is the controlled vocabulary for approval step states (frozen in 000003 CHECK).
type StepState string

const (
	StepPending  StepState = "pending"
	StepActive   StepState = "active"
	StepApproved StepState = "approved"
	StepRejected StepState = "rejected"
	StepInvalid  StepState = "invalid"
)

func illegal(machine, state, trigger string) error {
	return errors.New("query: illegal transition " + machine + " " + state + " x " + trigger)
}
