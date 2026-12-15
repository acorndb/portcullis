// states_test.go tests the Query domain state machine transition matrices (frozen copy of state-machines.json).
package query

import "testing"

func TestSessionTransitions(t *testing.T) {
	ok := []struct {
		from SessionState
		trig SessionTrigger
		want SessionState
	}{
		{SessionActive, SessionClose, SessionClosed},
		{SessionActive, SessionGrantRevoked, SessionRevoked},
		{SessionActive, SessionGrantExpired, SessionExpired},
		{SessionActive, SessionUserDeleted, SessionUserGone},
	}
	for _, c := range ok {
		got, err := SessionTransition(c.from, c.trig)
		if err != nil || got != c.want {
			t.Errorf("SessionTransition(%s,%s) = %v,%v; want %s", c.from, c.trig, got, err, c.want)
		}
	}
	if _, err := SessionTransition(SessionClosed, SessionClose); err == nil {
		t.Error("terminal session close accepted")
	}
}

func TestCapabilityTransitions(t *testing.T) {
	ok := []struct {
		from CapabilityState
		trig CapabilityTrigger
		want CapabilityState
	}{
		{CapActive, CapDatabaseUnavailable, CapUnavailable},
		{CapUnavailable, CapSameIdentityRecovered, CapActive},
		{CapActive, CapDifferentIdentity, CapIdentity},
		{CapUnavailable, CapDifferentIdentity, CapIdentity},
	}
	for _, c := range ok {
		got, err := CapabilityTransition(c.from, c.trig)
		if err != nil || got != c.want {
			t.Errorf("CapabilityTransition(%s,%s) = %v,%v; want %s", c.from, c.trig, got, err, c.want)
		}
	}
	// identity_changed is terminal and unrecoverable.
	if _, err := CapabilityTransition(CapIdentity, CapSameIdentityRecovered); err == nil {
		t.Error("identity_changed is recoverable")
	}
	if !TerminalCapability(CapIdentity) || TerminalCapability(CapUnavailable) {
		t.Error("capability terminality misclassified")
	}
}
