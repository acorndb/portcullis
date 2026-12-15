package authorization

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	session "github.com/acorndb/portcullis/backend/internal/session"
)

// actor_deny_matrix: for every operation, iterate through all actor classes;
// only the minimum class combinations declared by the rule are allowed, and all others are denied (default deny).
func TestActorDenyMatrix(t *testing.T) {
	anonymous := (*session.Identity)(nil)
	normal := &session.Identity{UserID: 1, Username: "alice", IsBuiltinAdmin: false}
	admin := &session.Identity{UserID: 1, Username: "admin", IsBuiltinAdmin: true}

	actors := map[string]*session.Identity{
		"anonymous":     anonymous,
		"authenticated": normal,
		"builtin_admin": admin,
	}
	adminOps := []string{
		"listUsers", "createUser", "updateUser", "resetUserPassword", "deleteUser", "getUserDeletionImpact",
		"listFlows", "createFlow", "getFlow", "replaceFlow", "deleteFlow",
		"listAdminDatabases", "createAdminDatabase", "getAdminDatabase", "replaceAdminDatabase", "deleteAdminDatabase",
		"testAdminDatabaseConnection", "getAdminDatabaseCapabilities",
		"listPermissionGroups", "createPermissionGroup", "getPermissionGroup", "replacePermissionGroup", "deletePermissionGroup",
		"listIdentityProviders", "createIdentityProvider", "getIdentityProvider", "replaceIdentityProvider",
		"deleteIdentityProvider", "testIdentityProviderConnection",
	}
	// admin_surface_cases: management surface allows only builtin_admin.
	for _, op := range adminOps {
		for name, actor := range actors {
			want := name == "builtin_admin"
			if got := Decide(op, actor); got != want {
				t.Fatalf("%s by %s: decide=%v want=%v", op, name, got, want)
			}
		}
	}
	// Authentication entry points allow all classes (anonymous-authentication rule:
	// callable by both anonymous and authenticated_user).
	for _, op := range []string{"login", "register", "listAuthenticationProviders", "loginWithLdap", "startOidcLogin", "finishOidcLogin"} {
		for name, actor := range actors {
			if got := Decide(op, actor); !got {
				t.Fatalf("%s by %s: decide=%v want=true", op, name, got)
			}
		}
	}
	// Authenticated operations: deny anonymous, allow all others.
	for _, op := range []string{"logout", "getCurrentUser", "listCurrentUserFlows", "streamDomainEvents"} {
		for name, actor := range actors {
			want := name != "anonymous"
			if got := Decide(op, actor); got != want {
				t.Fatalf("%s by %s: decide=%v want=%v", op, name, got, want)
			}
		}
	}
}

// Unclassified operations default to deny (runtime defense for unclassified_operation: build_failure semantics).
func TestDefaultDenyUnclassified(t *testing.T) {
	admin := &session.Identity{UserID: 2, Username: "admin", IsBuiltinAdmin: true}
	for _, op := range []string{"revealOrderSql", "decideChangeOrder", "executeSelect", "totally-unknown"} {
		if Decide(op, admin) {
			t.Fatalf("unclassified op %q allowed", op)
		}
	}
}

// admin_is_not_business_override: admin class does not imply eligibility for business operations;
// business operations absent from the B3 policy table are denied (extended by subsequent Packages per frozen actor rules).
func TestAdminIsNotBusinessOverride(t *testing.T) {
	admin := &session.Identity{UserID: 2, Username: "admin", IsBuiltinAdmin: true}
	if Decide("decideChangeOrder", admin) {
		t.Fatal("admin must not decide business approvals by identity alone")
	}
}

func TestClassify(t *testing.T) {
	if Classify(nil) != ActorAnonymous {
		t.Fatal("nil identity must classify anonymous")
	}
	if Classify(&session.Identity{UserID: 3}) != ActorAuthenticated {
		t.Fatal("normal user must classify authenticated")
	}
	if Classify(&session.Identity{UserID: 3, IsBuiltinAdmin: true}) != ActorBuiltinAdmin {
		t.Fatal("builtin admin must classify builtin_admin")
	}
	if Classify(&session.Identity{UserID: 3, Role: "admin"}) != ActorBuiltinAdmin {
		t.Fatal("role=admin user must classify builtin_admin")
	}
}

func TestIsBusinessRelationshipOperationAllowlist(t *testing.T) {
	registered := []string{
		"listChangeDrafts", "runDraftReview", "getTask",
		"submitChangeDraft", "decideChangeOrder", "revealOrderSql",
		"executeSelect",
		"sendAssistantMessage", "submitAssistantSqlDraftOrder",
	}
	admin := &session.Identity{UserID: 2, Username: "admin", IsBuiltinAdmin: true}
	for _, op := range registered {
		if !IsBusinessRelationshipOperation(op) {
			t.Fatalf("expected %q in business-relationship allowlist", op)
		}
		// Must remain denied by Decide so admin identity alone grants no management override.
		if Decide(op, admin) {
			t.Fatalf("expected Decide(%q, admin) == false", op)
		}
	}
	for _, nonBusiness := range []string{"", "totally-unknown", "createUser", "replaceFlow", "getMyDashboard"} {
		if IsBusinessRelationshipOperation(nonBusiness) {
			t.Fatalf("expected %q NOT in business-relationship allowlist", nonBusiness)
		}
	}
}

func TestKnownOperationsCountAndDisjointFromBusinessOps(t *testing.T) {
	known := KnownOperations()
	if len(known) != 130 {
		t.Fatalf("expected 130 classified policy operations, got %d", len(known))
	}
	for op := range known {
		if IsBusinessRelationshipOperation(op) {
			t.Fatalf("operation %q cannot belong to both static policy and business-relationship allowlist", op)
		}
	}
}

func TestDatabaseDiagnosticsOperationClasses(t *testing.T) {
	user := &session.Identity{UserID: 1, Username: "alice"}
	admin := &session.Identity{UserID: 4, Username: "root", IsBuiltinAdmin: true}

	for _, op := range []string{
		"getDatabaseDiagnosticStatus", "getDatabaseDiagnosticsOverview",
		"getDatabaseDiagnosticStatement",
	} {
		if !Decide(op, user) || !Decide(op, admin) {
			t.Fatalf("authenticated operation %q must allow users and admins", op)
		}
	}
	for _, op := range []string{
		"getDatabaseDiagnosticConfig", "updateDatabaseDiagnosticConfig",
		"triggerDatabaseDiagnosticSnapshot", "confirmDatabaseDiagnosticOrderLink",
	} {
		if Decide(op, user) {
			t.Fatalf("admin operation %q must deny a regular user", op)
		}
		if !Decide(op, admin) {
			t.Fatalf("admin operation %q must allow the builtin admin", op)
		}
	}
}

func TestPolicyMatchesAuthorizationPolicyContract(t *testing.T) {
	contractPath := filepath.Join("..", "..", "..", "idl", "contracts", "authorization-policy.json")
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read %s: %v", contractPath, err)
	}
	var doc struct {
		Rules []struct {
			ID         string   `json:"id"`
			Actors     []string `json:"actors"`
			Operations []string `json:"operations"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", contractPath, err)
	}

	unmountedOfflineOps := map[string]bool{
		"listLegacyMigrationRuns":         true,
		"getLegacyMigrationRun":           true,
		"confirmLegacyMigrationCandidate": true,
		"approveLegacyMigrationRun":       true,
	}
	known := KnownOperations()
	for _, rule := range doc.Rules {
		switch rule.ID {
		case "anonymous-authentication":
			for _, op := range rule.Operations {
				req, ok := known[op]
				if !ok || req.MinClass != ActorAnonymous || req.Exact {
					t.Fatalf("rule %s op %q missing or misclassified in policy.go: %+v", rule.ID, op, req)
				}
			}
		case "authenticated-session", "current-user-flow-catalog":
			for _, op := range rule.Operations {
				req, ok := known[op]
				if !ok || req.MinClass != ActorAuthenticated || req.Exact {
					t.Fatalf("rule %s op %q missing or misclassified in policy.go: %+v", rule.ID, op, req)
				}
			}
		case "builtin-admin-management":
			for _, op := range rule.Operations {
				if unmountedOfflineOps[op] {
					continue
				}
				req, ok := known[op]
				if !ok || req.MinClass != ActorBuiltinAdmin || !req.Exact {
					t.Fatalf("rule %s op %q missing or misclassified in policy.go: %+v", rule.ID, op, req)
				}
			}
		default:
			for _, op := range rule.Operations {
				if !IsBusinessRelationshipOperation(op) {
					t.Fatalf("business rule %s op %q missing from businessRelationshipOps", rule.ID, op)
				}
			}
		}
	}
}
