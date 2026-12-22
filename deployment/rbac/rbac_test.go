// Package rbac checks the RBAC variants in this folder against what the agent's code calls.
package rbac

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"
)

// readVerbs are the only verbs the read-only variant may grant outside the agent's own leader-election lease.
var readVerbs = []string{"get", "list", "watch"}

// writeCalls are the API calls the write tools make (pkg/commander): delete-pod.go, utils.go,
// patch-workload-by-pod-name.go and rollback-workload-by-pod-name.go. The namespaced Role must grant each one.
var writeCalls = []struct{ group, resource, verb string }{
	{"", "pods", "delete"},
	{"apps", "replicasets", "get"},
	{"apps", "replicasets", "list"},
	{"apps", "deployments", "get"},
	{"apps", "deployments", "patch"},
	{"apps", "statefulsets", "get"},
	{"apps", "statefulsets", "patch"},
	{"apps", "daemonsets", "get"},
	{"apps", "daemonsets", "patch"},
	{"apps", "controllerrevisions", "list"},
}

type manifest struct {
	clusterRoles []rbacv1.ClusterRole
	roles        []rbacv1.Role
	roleBindings []rbacv1.RoleBinding
}

func load(t *testing.T, path string) manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	var m manifest
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		var kind struct{ Kind string }
		if err := yaml.Unmarshal([]byte(doc), &kind); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		switch kind.Kind {
		case "ClusterRole":
			m.clusterRoles = append(m.clusterRoles, decode[rbacv1.ClusterRole](t, doc))
		case "Role":
			m.roles = append(m.roles, decode[rbacv1.Role](t, doc))
		case "RoleBinding":
			m.roleBindings = append(m.roleBindings, decode[rbacv1.RoleBinding](t, doc))
		}
	}
	return m
}

func decode[T any](t *testing.T, doc string) T {
	t.Helper()
	var out T
	if err := yaml.UnmarshalStrict([]byte(doc), &out); err != nil {
		t.Fatalf("decode: %v\n%s", err, doc)
	}
	return out
}

func isLeaderElectionLease(rule rbacv1.PolicyRule) bool {
	return slices.Equal(rule.APIGroups, []string{"coordination.k8s.io"}) && slices.Equal(rule.Resources, []string{"leases"})
}

func grants(rules []rbacv1.PolicyRule, group, resource, verb string) bool {
	return slices.ContainsFunc(rules, func(rule rbacv1.PolicyRule) bool {
		return slices.Contains(rule.APIGroups, group) && slices.Contains(rule.Resources, resource) && slices.Contains(rule.Verbs, verb)
	})
}

func assertReadOnly(t *testing.T, rules []rbacv1.PolicyRule) {
	t.Helper()
	for _, rule := range rules {
		if isLeaderElectionLease(rule) {
			continue
		}
		for _, verb := range rule.Verbs {
			if !slices.Contains(readVerbs, verb) {
				t.Errorf("rule %v grants %q", rule, verb)
			}
		}
	}
}

func TestReadOnlyVariantGrantsNoWriteVerb(t *testing.T) {
	m := load(t, "read-only/20-role.yaml")

	if len(m.clusterRoles) != 1 || len(m.roles) != 0 {
		t.Fatalf("got %d ClusterRoles and %d Roles, want exactly the one ClusterRole", len(m.clusterRoles), len(m.roles))
	}
	assertReadOnly(t, m.clusterRoles[0].Rules)
}

func TestReadOnlyVariantKeepsWhatTheReadToolsAndAlarmsNeed(t *testing.T) {
	rules := load(t, "read-only/20-role.yaml").clusterRoles[0].Rules

	for _, call := range []struct{ group, resource, verb string }{
		{"", "pods", "list"}, {"", "pods", "watch"}, {"", "pods", "get"}, {"", "nodes", "list"},
		{"", "pods/log", "get"}, {"metrics.k8s.io", "nodes", "get"},
	} {
		if !grants(rules, call.group, call.resource, call.verb) {
			t.Errorf("read-only variant does not grant %s %s/%s", call.verb, call.group, call.resource)
		}
	}
}

func TestNamespacedVariantReadsClusterWideLikeTheReadOnlyVariant(t *testing.T) {
	namespaced := load(t, "namespaced/20-role.yaml")
	readOnly := load(t, "read-only/20-role.yaml")

	if len(namespaced.clusterRoles) != 1 {
		t.Fatalf("got %d ClusterRoles, want 1", len(namespaced.clusterRoles))
	}
	if !slices.EqualFunc(namespaced.clusterRoles[0].Rules, readOnly.clusterRoles[0].Rules, func(a, b rbacv1.PolicyRule) bool {
		return slices.Equal(a.APIGroups, b.APIGroups) && slices.Equal(a.Resources, b.Resources) &&
			slices.Equal(a.Verbs, b.Verbs) && slices.Equal(a.ResourceNames, b.ResourceNames)
	}) {
		t.Fatal("the namespaced variant's ClusterRole differs from the read-only one")
	}
}

func TestNamespacedVariantGrantsEveryWriteCallInItsNamespaceOnly(t *testing.T) {
	m := load(t, "namespaced/20-role.yaml")

	if len(m.roles) != 1 || len(m.roleBindings) != 1 {
		t.Fatalf("got %d Roles and %d RoleBindings, want one of each", len(m.roles), len(m.roleBindings))
	}
	role, binding := m.roles[0], m.roleBindings[0]
	for _, call := range writeCalls {
		if !grants(role.Rules, call.group, call.resource, call.verb) {
			t.Errorf("Role does not grant %s %s/%s", call.verb, call.group, call.resource)
		}
	}
	if role.Namespace == "" || binding.Namespace != role.Namespace {
		t.Errorf("Role in %q, RoleBinding in %q: both must name the same namespace", role.Namespace, binding.Namespace)
	}
	if binding.RoleRef.Kind != "Role" || binding.RoleRef.Name != role.Name {
		t.Errorf("RoleBinding refers to %s %q, want Role %q", binding.RoleRef.Kind, binding.RoleRef.Name, role.Name)
	}
}
