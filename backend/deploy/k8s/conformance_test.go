// conformance_test.go static conformance suite for K8s manifests (K001 acceptance gate):
// statically assertable items from contract conformance_tests — Secret class isolation, pod security,
// probes, PDB, default-deny NetworkPolicy, singleton Job, and topology spread.
// (Runtime items: pod kill/affinity/claim contention are covered by the in-cluster suite.)
package k8s

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// doc represents a single YAML document (split on ---).
type doc struct {
	Kind   string
	Name   string
	Body   string
	Labels map[string]string
}

// loadManifests reads all YAML files under deploy/k8s and splits documents on ---.
func loadManifests(t *testing.T) []doc {
	if dir := os.Getenv("RELEASE_MANIFEST_DIR"); dir != "" {
		return loadManifestsFrom(t, dir)
	}
	return loadManifestsFrom(t, ".")
}

// manifestFile matches the extension set of kubectl apply -f <dir> (H1):
// .yaml/.yml/.json are all loaded; reading only .yaml would leave unreviewed files in rendered directories.
func manifestFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") ||
		strings.HasSuffix(lower, ".json")
}

// loadManifestsFrom reads the specified directory (allowing release-rendered artifacts to be
// verified via RELEASE_MANIFEST_DIR without modifying tracked source manifests).
func loadManifestsFrom(t *testing.T, dir string) []doc {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read manifests dir: %v", err)
	}
	var docs []doc
	for _, e := range entries {
		if e.IsDir() || !manifestFile(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range strings.Split(string(raw), "\n---") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			// Syntax gate: every manifest document must decode cleanly with the YAML parser (including
			// duplicate key detection); regex assertions run only on valid YAML.
			var node map[string]any
			if err := yaml.Unmarshal([]byte(part), &node); err != nil {
				t.Fatalf("%s: invalid YAML: %v", e.Name(), err)
			}
			d := doc{Body: part, Labels: map[string]string{}}
			if m := regexp.MustCompile(`(?m)^kind: (\w+)`).FindStringSubmatch(part); m != nil {
				d.Kind = m[1]
			}
			if m := regexp.MustCompile(`(?m)^  name: ([\w-]+)`).FindStringSubmatch(part); m != nil {
				d.Name = m[1]
			}
			for _, lm := range regexp.MustCompile(`([a-zA-Z0-9./-]+): ([\w./-]+)`).FindAllStringSubmatch(part, -1) {
				if strings.HasPrefix(lm[1], "app.kubernetes.io/") {
					d.Labels[lm[1]] = lm[2]
				}
			}
			docs = append(docs, d)
		}
	}
	return docs
}

// TestLoadManifestsIncludesKubectlExtensions H1 regression: kubectl apply -f <dir>
// loads .yaml/.yml/.json, so the loader must not inspect only .yaml.
func TestLoadManifestsIncludesKubectlExtensions(t *testing.T) {
	dir := t.TempDir()
	manifest := "apiVersion: v1\nkind: Pod\nmetadata:\n  name: extra\nspec:\n  containers:\n  - name: x\n    image: evil.example/x@sha256:" + strings.Repeat("a", 64) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "extra.yml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	jsonManifest := `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"extra-json"},"spec":{"containers":[{"name":"x","image":"evil.example/x@sha256:` + strings.Repeat("b", 64) + `"}]}}`
	if err := os.WriteFile(filepath.Join(dir, "extra.json"), []byte(jsonManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	docs := loadManifestsFrom(t, dir)
	images := 0
	for _, d := range docs {
		images += len(yamlImages(d.Body))
	}
	if images != 2 {
		t.Fatalf("expected 2 images from .yml+.json, got %d (docs=%d)", images, len(docs))
	}
}

// TestYamlImagesNonStringIsAmbiguous H2 companion: non-string image values must not
// be silently skipped, otherwise null/list/binary forms would slip between the two gates.
func TestYamlImagesNonStringIsAmbiguous(t *testing.T) {
	refs := yamlImages("spec:\n  containers:\n  - image: 123\n")
	if len(refs) != 1 || refs[0] != "\x00ambiguous-image" {
		t.Fatalf("non-string image must be ambiguous, got %#v", refs)
	}
}

func findKind(docs []doc, kind string) []doc {
	var out []doc
	for _, d := range docs {
		if d.Kind == kind {
			out = append(out, d)
		}
	}
	return out
}

func findByName(docs []doc, kind, name string) *doc {
	for i := range docs {
		if docs[i].Kind == kind && strings.Contains(docs[i].Name, name) {
			return &docs[i]
		}
	}
	return nil
}

// TestControlPlaneShape K001 core shape: >= 2 replicas, RollingUpdate
// maxUnavailable=0, PDB minAvailable=1, topology spread, dual ports.
func TestControlPlaneShape(t *testing.T) {
	docs := loadManifests(t)
	dep := findByName(docs, "Deployment", "control-plane")
	if dep == nil {
		t.Fatal("control-plane Deployment missing")
	}
	replicas := -1
	if m := regexp.MustCompile(`(?m)^  replicas: (\d+)`).FindStringSubmatch(dep.Body); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			replicas = n
		}
	}
	if replicas < 2 {
		t.Errorf("replicas must be >= 2, got %d", replicas)
	}
	if !strings.Contains(dep.Body, "maxUnavailable: 0") || !strings.Contains(dep.Body, "maxSurge: 1") {
		t.Error("RollingUpdate maxUnavailable=0/maxSurge=1 missing")
	}
	if !strings.Contains(dep.Body, "topologySpreadConstraints") {
		t.Error("topology spread missing")
	}
	if !strings.Contains(dep.Body, "containerPort: 8080") {
		t.Error("port 8080 missing")
	}
	// Observability descoped (RCP-20260829-OBSERVABILITY-DESCOPE): internal metrics
	// ports/Services must not reappear.
	if strings.Contains(dep.Body, "containerPort: 9090") {
		t.Error("metrics port 9090 must not exist after descope")
	}
	pdb := findByName(docs, "PodDisruptionBudget", "control-plane")
	if pdb == nil || !strings.Contains(pdb.Body, "minAvailable: 1") {
		t.Fatal("PDB minAvailable=1 missing")
	}
	if findByName(docs, "Service", "portcullis-metrics") != nil {
		t.Error("metrics Service must not exist after observability descope")
	}
	// probes: liveness process-only + readiness + startup.
	for _, probe := range []string{"livenessProbe:", "readinessProbe:", "startupProbe:"} {
		if !strings.Contains(dep.Body, probe) {
			t.Errorf("probe %s missing", probe)
		}
	}
	if !strings.Contains(dep.Body, "terminationGracePeriodSeconds: 300") {
		t.Error("termination grace period 300 missing")
	}
}

// TestPodSecurityContract static assertions for all contract pod_security items.
func TestPodSecurityContract(t *testing.T) {
	docs := loadManifests(t)
	for _, dep := range findKind(docs, "Deployment") {
		checkPodSecurity(t, dep.Name, dep.Body)
	}
	for _, job := range findKind(docs, "Job") {
		checkPodSecurity(t, job.Name, job.Body)
	}
}

func checkPodSecurity(t *testing.T, name, body string) {
	t.Helper()
	for _, frag := range []string{
		"runAsNonRoot: true", "runAsUser: 10001", "allowPrivilegeEscalation: false",
		"readOnlyRootFilesystem: true", "seccompProfile:", "RuntimeDefault",
		"automountServiceAccountToken: false",
	} {
		if !strings.Contains(body, frag) {
			t.Errorf("%s: pod security %s missing", name, frag)
		}
	}
	if !strings.Contains(body, "drop: [\"ALL\"]") && !strings.Contains(body, "drop:\n              - ALL") {
		t.Errorf("%s: capabilities drop ALL missing", name)
	}
	if strings.Contains(body, "hostNetwork: true") || strings.Contains(body, "privileged: true") {
		t.Errorf("%s: forbidden host/privileged", name)
	}
}

// TestSecretClassSeparation K001 Secret class separation: the control plane mounts only its
// allowed classes and forbidden classes never appear.
func TestSecretClassSeparation(t *testing.T) {
	docs := loadManifests(t)
	cp := findByName(docs, "Deployment", "control-plane")
	if cp == nil {
		t.Fatal("control-plane missing")
	}
	for _, secret := range []string{"portcullis-payload-keyring", "portcullis-metadata-mysql"} {
		if !strings.Contains(cp.Body, "secretName: "+secret) && !strings.Contains(cp.Body, "name: "+secret) {
			t.Errorf("control-plane missing secret %s", secret)
		}
	}
	for _, forbidden := range []string{"schema-owner", "migrator", "workbench", "legacy-source"} {
		if strings.Contains(cp.Body, forbidden) {
			t.Errorf("control-plane mounts forbidden secret class: %s", forbidden)
		}
	}
}

// TestNetworkPolicyDefaultDeny asserts default deny, allowed surfaces, and cloud metadata deny rules.
func TestNetworkPolicyDefaultDeny(t *testing.T) {
	docs := loadManifests(t)
	deny := findByName(docs, "NetworkPolicy", "default-deny")
	if deny == nil {
		t.Fatal("default deny NetworkPolicy missing")
	}
	if !strings.Contains(deny.Body, `policyTypes: ["Ingress", "Egress"]`) {
		t.Error("default deny must cover both directions")
	}
	// Default-deny document has empty ingress/egress lists.
	if !strings.Contains(deny.Body, "ingress: []") || !strings.Contains(deny.Body, "egress: []") {
		t.Error("default deny lists must be empty")
	}
	cp := findByName(docs, "NetworkPolicy", "control-plane-allowed")
	if cp == nil {
		t.Fatal("control-plane allowed policy missing")
	}
	// Contract control_plane_egress: external egress must use configurable CIDRs (fail-closed
	// TEST-NET placeholder), forbidding 0.0.0.0/0 default open; SMTP egress port must be present.
	if strings.Contains(cp.Body, "cidr: 0.0.0.0/0") {
		t.Error("control-plane egress must not ship 0.0.0.0/0 default-open rule")
	}
	for _, cidr := range []string{"192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24"} {
		if !strings.Contains(cp.Body, "cidr: "+cidr) {
			t.Errorf("fail-closed placeholder CIDR %s missing", cidr)
		}
	}
	for _, port := range []string{"- port: 25", "- port: 465", "- port: 587"} {
		if !strings.Contains(cp.Body, port) {
			t.Errorf("notification SMTP egress port %s missing", strings.TrimPrefix(port, "- "))
		}
	}
	for _, policy := range findKind(docs, "NetworkPolicy") {
		if strings.Contains(policy.Body, "cidr: 0.0.0.0/0") {
			t.Errorf("%s: default-open egress forbidden", policy.Name)
		}
	}
}

// TestRequiredLabels asserts all contract observability.required_labels are present.
func TestRequiredLabels(t *testing.T) {
	docs := loadManifests(t)
	for _, dep := range findKind(docs, "Deployment") {
		for _, l := range []string{"app.kubernetes.io/name", "app.kubernetes.io/instance",
			"app.kubernetes.io/version", "app.kubernetes.io/component"} {
			if _, ok := dep.Labels[l]; !ok {
				t.Errorf("%s: required label %s missing", dep.Name, l)
			}
		}
	}
}

// TestControlPlaneRuntimeContract SEC-0019/SEC-0018: control-plane is runnable directly from repo
// manifests — serve subcommand, environment=production, keyring path env, and the metadata DSN
// sourced from the portcullis-metadata-mysql Secret.
func TestControlPlaneRuntimeContract(t *testing.T) {
	docs := loadManifests(t)
	cp := findByName(docs, "Deployment", "control-plane")
	if cp == nil {
		t.Fatal("control-plane Deployment missing")
	}
	if !strings.Contains(cp.Body, `args: ["serve"]`) {
		t.Error(`control-plane args ["serve"] missing (entrypoint /portcullis requires subcommand)`)
	}
	for _, frag := range []string{
		"- name: PORTCULLIS_ENVIRONMENT", "value: production",
		"- name: PORTCULLIS_KEY_PROVIDER_PATH",
		"value: /var/run/secrets/portcullis/keyring/keyring.json",
	} {
		if !strings.Contains(cp.Body, frag) {
			t.Errorf("control-plane env %s missing", frag)
		}
	}
	for _, frag := range []string{
		"- name: PORTCULLIS_META_MYSQL_DSN",
		"secretKeyRef:", "name: portcullis-metadata-mysql", "key: dsn",
	} {
		if !strings.Contains(cp.Body, frag) {
			t.Errorf("control-plane metadata DSN fragment %s missing", frag)
		}
	}
	if got := strings.Count(cp.Body, "secretKeyRef:"); got != 1 {
		t.Errorf("control-plane must source the metadata DSN with exactly one secretKeyRef, got %d", got)
	}
	// SEC-0009 follow-up review requirement: addrguard dev bypass env is forbidden in production manifests
	// (checked against effective config lines after stripYAMLComments; mentions in comments are unrestricted).
	if strings.Contains(stripYAMLComments(cp.Body), "PORTCULLIS_ALLOW_LOOPBACK_TARGETS") {
		t.Error("control-plane must not carry PORTCULLIS_ALLOW_LOOPBACK_TARGETS (addrguard dev bypass)")
	}
}

// TestSecretVolumeHardening SEC-0017: all Secret volumes in the control plane must set
// defaultMode 0400 (contract file_mode_maximum) and pod securityContext fsGroup 10001
// (kubelet delivers read-only Secret volumes with 0440 mask to runAsUser 10001, and keyring load
// validation accepts 0400/0440 — both settings must appear together).
func TestSecretVolumeHardening(t *testing.T) {
	docs := loadManifests(t)
	for _, name := range []struct{ kind, name string }{
		{"Deployment", "control-plane"},
	} {
		d := findByName(docs, name.kind, name.name)
		if d == nil {
			t.Fatalf("%s %s missing", name.kind, name.name)
		}
		if !strings.Contains(d.Body, "fsGroup: 10001") {
			t.Errorf("%s: pod securityContext fsGroup 10001 missing", name.name)
		}
		lines := strings.Split(d.Body, "\n")
		for i, line := range lines {
			if !strings.Contains(line, "secretName:") {
				continue
			}
			hardened := false
			for j := i + 1; j <= i+2 && j < len(lines); j++ {
				if strings.Contains(lines[j], "defaultMode: 0400") {
					hardened = true
					break
				}
			}
			if !hardened {
				t.Errorf("%s: secret volume at line %d missing defaultMode: 0400", name.name, i+1)
			}
		}
	}
}

func stripYAMLComments(body string) string {
	var b strings.Builder
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

func yamlImages(body string) []string {
	var node any
	if err := yaml.Unmarshal([]byte(body), &node); err != nil {
		return nil
	}
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch typed := v.(type) {
		case map[string]any:
			for key, value := range typed {
				if key == "image" {
					if ref, ok := value.(string); ok {
						out = append(out, ref)
					} else {
						// Consistent with security_audit ambiguous semantics: non-string
						// image values must not be silently skipped.
						out = append(out, "\x00ambiguous-image")
					}
					continue
				}
				walk(value)
			}
		case []any:
			for _, value := range typed {
				walk(value)
			}
		}
	}
	walk(node)
	return out
}

// TestControlPlanePreStopSleep SEC-0051: distroless has no shell, so preStop must not
// use exec; use the native K8s sleep action (PodLifecycleSleepAction, GA since 1.32).
// The contract termination.pre_stop sequence is handled by in-process graceful shutdown on SIGTERM.
func TestControlPlanePreStopSleep(t *testing.T) {
	docs := loadManifests(t)
	cp := findByName(docs, "Deployment", "control-plane")
	if cp == nil {
		t.Fatal("control-plane Deployment missing")
	}
	for _, frag := range []string{"preStop:", "sleep:", "seconds: 5"} {
		if !strings.Contains(cp.Body, frag) {
			t.Errorf("control-plane preStop sleep action %s missing", frag)
		}
	}
	if strings.Contains(cp.Body, "/bin/sh") || strings.Contains(cp.Body, "exec:") {
		t.Error("control-plane preStop must not use exec form (distroless has no shell)")
	}
}

// TestImageDigestPinned SEC-0016 (20261022 fix, conformance portion;
// security_audit.py --release-gate belongs to SUPPLY domain and hard-fails during release):
// all image references (control-plane Deployment) allow only two forms — pinned to a real @sha256:64-hex digest, or the
// sole repo-state placeholder @sha256:REPLACED_BY_RELEASE (rendered to a real digest by the Release
// workflow). Any unrendered ${...} variable, floating tag-only reference, or other placeholder fails
// immediately. Enforcing placeholder rendering is handled by the release workflow --release-gate
// (repo checkouts normally contain the placeholder, so failing on the placeholder here would break
// CI permanently — two-tier gate division: conformance guards shape drift, release-gate guards rendering).
func TestImageDigestPinned(t *testing.T) {
	docs := loadManifests(t)
	digestRe := regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)
	const allowedRepo = "ghcr.io/cookiey/portcullis@sha256:"
	sanctionedPlaceholder := regexp.MustCompile(`^ghcr\.io/cookiey/portcullis@sha256:REPLACED_BY_RELEASE$`)
	for _, tc := range []struct{ kind, name string }{
		{"Deployment", "control-plane"},
	} {
		d := findByName(docs, tc.kind, tc.name)
		if d == nil {
			t.Fatalf("%s %s missing", tc.kind, tc.name)
		}
		images := yamlImages(d.Body)
		if len(images) != 1 {
			t.Fatalf("%s %s: expected exactly 1 image reference, got %d", tc.kind, tc.name, len(images))
		}
		ref := images[0]
		if digestRe.MatchString(ref) && !strings.HasPrefix(ref, allowedRepo) {
			t.Errorf("%s %s: image %q points outside the trusted repository %q", tc.kind, tc.name, ref, strings.TrimSuffix(allowedRepo, "@sha256:"))
			continue
		}
		if digestRe.MatchString(ref) || sanctionedPlaceholder.MatchString(ref) {
			continue
		}
		switch {
		case strings.Contains(ref, "REPLACED_BY_RELEASE"):
			t.Errorf("%s %s: image %q misuses the release placeholder (must be the exact sanctioned form ghcr.io/cookiey/portcullis@sha256:REPLACED_BY_RELEASE)", tc.kind, tc.name, ref)
		case strings.Contains(ref, "${"):
			t.Errorf("%s %s: image %q contains an unrendered variable", tc.kind, tc.name, ref)
		case !strings.Contains(ref, "@sha256:"):
			t.Errorf("%s %s: image %q is a floating tag reference; digest pin required", tc.kind, tc.name, ref)
		default:
			t.Errorf("%s %s: image %q is not a 64-hex sha256 digest pin", tc.kind, tc.name, ref)
		}
	}
}
