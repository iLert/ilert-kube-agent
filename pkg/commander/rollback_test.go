package commander

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
)

const testNamespace = "shop"

var baseTime = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func podTemplate(app, image string) corev1.PodTemplateSpec {
	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": app}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: app, Image: image}}},
	}
}

func controlledBy(kind, name string, uid types.UID) []metav1.OwnerReference {
	controller := true
	return []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: kind, Name: name, UID: uid, Controller: &controller}}
}

// replicaSet is one revision of the "web" Deployment, created `createdMinute` minutes after baseTime.
func replicaSet(revision int, image string, createdMinute int, deployment *appsv1.Deployment) *appsv1.ReplicaSet {
	replicas := int32(0) // the API server always defaults it
	template := podTemplate("web", image)
	template.Labels[appsv1.DefaultDeploymentUniqueLabelKey] = "hash-" + strconv.Itoa(revision)
	return &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "web-" + strconv.Itoa(revision),
			Namespace:         testNamespace,
			UID:               types.UID("rs-" + strconv.Itoa(revision)),
			Labels:            map[string]string{"app": "web"},
			Annotations:       map[string]string{revisionAnnotation: strconv.Itoa(revision)},
			CreationTimestamp: metav1.NewTime(baseTime.Add(time.Duration(createdMinute) * time.Minute)),
			OwnerReferences:   controlledBy("Deployment", deployment.Name, deployment.UID),
		},
		Spec: appsv1.ReplicaSetSpec{Replicas: &replicas, Selector: deployment.Spec.Selector, Template: template},
	}
}

func webDeployment(image string) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: testNamespace, UID: "web-uid"},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
			Template: podTemplate("web", image),
		},
	}
}

// controllerRevision is what the StatefulSet and DaemonSet controllers store per revision: a strategic merge patch
// that replaces spec.template.
func controllerRevision(app string, revision int64, image string, createdMinute int, ownerKind string, ownerUID types.UID) *appsv1.ControllerRevision {
	template, _ := json.Marshal(podTemplate(app, image))
	var templateFields map[string]interface{}
	_ = json.Unmarshal(template, &templateFields)
	templateFields["$patch"] = "replace"
	data, _ := json.Marshal(map[string]interface{}{"spec": map[string]interface{}{"template": templateFields}})

	return &appsv1.ControllerRevision{
		ObjectMeta: metav1.ObjectMeta{
			Name:              app + "-" + strconv.FormatInt(revision, 10),
			Namespace:         testNamespace,
			Labels:            map[string]string{"app": app},
			CreationTimestamp: metav1.NewTime(baseTime.Add(time.Duration(createdMinute) * time.Minute)),
			OwnerReferences:   controlledBy(ownerKind, app, ownerUID),
		},
		Data:     runtime.RawExtension{Raw: data},
		Revision: revision,
	}
}

func imageOf(template corev1.PodTemplateSpec) string {
	return template.Spec.Containers[0].Image
}

func TestRollbackDeploymentRestoresThePreviousRevisionNotTheOldest(t *testing.T) {
	deployment := webDeployment("web:v3")
	client := fake.NewSimpleClientset(deployment,
		replicaSet(1, "web:v1", 0, deployment),
		replicaSet(2, "web:v2", 1, deployment),
		replicaSet(3, "web:v3", 2, deployment),
	)

	if _, err := rollbackDeployment(client, testNamespace, "web", 0); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}

	rolledBack, _ := client.AppsV1().Deployments(testNamespace).Get(context.TODO(), "web", metav1.GetOptions{})
	if got := imageOf(rolledBack.Spec.Template); got != "web:v2" {
		t.Fatalf("rolled back to %q, want the previous revision web:v2", got)
	}
}

// After an earlier rollback the Deployment controller reuses an old ReplicaSet and bumps its revision, so creation
// time says nothing about order: only the revision annotation does (what `kubectl rollout undo` reads).
func TestRollbackDeploymentOrdersByRevisionNotCreationTime(t *testing.T) {
	deployment := webDeployment("web:v4")
	client := fake.NewSimpleClientset(deployment,
		replicaSet(3, "web:v1", 0, deployment), // created first, rolled back to once, so revision 3
		replicaSet(2, "web:v2", 1, deployment),
		replicaSet(4, "web:v4", 2, deployment),
	)

	if _, err := rollbackDeployment(client, testNamespace, "web", 0); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}

	rolledBack, _ := client.AppsV1().Deployments(testNamespace).Get(context.TODO(), "web", metav1.GetOptions{})
	if got := imageOf(rolledBack.Spec.Template); got != "web:v1" {
		t.Fatalf("rolled back to %q, want revision 3 (web:v1)", got)
	}
}

func TestRollbackDeploymentDropsThePodTemplateHashLabel(t *testing.T) {
	deployment := webDeployment("web:v2")
	client := fake.NewSimpleClientset(deployment, replicaSet(1, "web:v1", 0, deployment), replicaSet(2, "web:v2", 1, deployment))

	if _, err := rollbackDeployment(client, testNamespace, "web", 0); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}

	rolledBack, _ := client.AppsV1().Deployments(testNamespace).Get(context.TODO(), "web", metav1.GetOptions{})
	if _, found := rolledBack.Spec.Template.Labels[appsv1.DefaultDeploymentUniqueLabelKey]; found {
		t.Fatalf("template labels %v keep %s, which only the ReplicaSet may carry", rolledBack.Spec.Template.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	}
}

func TestRollbackDeploymentFailsWithoutAPreviousRevision(t *testing.T) {
	deployment := webDeployment("web:v1")
	client := fake.NewSimpleClientset(deployment, replicaSet(1, "web:v1", 0, deployment))

	if _, err := rollbackDeployment(client, testNamespace, "web", 0); err == nil {
		t.Fatal("rollback with a single revision succeeded, want an error")
	}
}

func TestRollbackStatefulSetRestoresThePreviousRevision(t *testing.T) {
	statefulSet := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: testNamespace, UID: "db-uid"},
		Spec: appsv1.StatefulSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "db"}},
			Template: podTemplate("db", "db:v3"),
		},
		Status: appsv1.StatefulSetStatus{CurrentRevision: "db-3", UpdateRevision: "db-3"},
	}
	client := fake.NewSimpleClientset(statefulSet,
		controllerRevision("db", 1, "db:v1", 0, "StatefulSet", "db-uid"),
		controllerRevision("db", 2, "db:v2", 1, "StatefulSet", "db-uid"),
		controllerRevision("db", 3, "db:v3", 2, "StatefulSet", "db-uid"),
	)

	if _, err := rollbackStatefulSet(client, testNamespace, "db", 0); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}

	rolledBack, _ := client.AppsV1().StatefulSets(testNamespace).Get(context.TODO(), "db", metav1.GetOptions{})
	if got := imageOf(rolledBack.Spec.Template); got != "db:v2" {
		t.Fatalf("rolled back to %q, want the previous revision db:v2", got)
	}
}

func TestRollbackDaemonSetRestoresThePreviousRevision(t *testing.T) {
	daemonSet := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: testNamespace, UID: "agent-uid"},
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "agent"}},
			Template: podTemplate("agent", "agent:v3"),
		},
	}
	client := fake.NewSimpleClientset(daemonSet,
		controllerRevision("agent", 1, "agent:v1", 0, "DaemonSet", "agent-uid"),
		controllerRevision("agent", 2, "agent:v2", 1, "DaemonSet", "agent-uid"),
		controllerRevision("agent", 3, "agent:v3", 2, "DaemonSet", "agent-uid"),
	)

	if _, err := rollbackDaemonSet(client, testNamespace, "agent", 0); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}

	rolledBack, _ := client.AppsV1().DaemonSets(testNamespace).Get(context.TODO(), "agent", metav1.GetOptions{})
	if got := imageOf(rolledBack.Spec.Template); got != "agent:v2" {
		t.Fatalf("rolled back to %q, want the previous revision agent:v2", got)
	}
}

func TestPreviousControllerRevisionIgnoresRevisionsOfOtherOwners(t *testing.T) {
	revisions := []appsv1.ControllerRevision{
		*controllerRevision("db", 1, "db:v1", 0, "StatefulSet", "db-uid"),
		*controllerRevision("db", 5, "other:v5", 1, "StatefulSet", "other-uid"),
		*controllerRevision("db", 2, "db:v2", 2, "StatefulSet", "db-uid"),
	}
	owner := &metav1.ObjectMeta{UID: "db-uid"}

	previous := previousControllerRevision(owner, revisions)
	if previous == nil || previous.Revision != 1 {
		t.Fatalf("got %v, want revision 1 of the owner", previous)
	}
}
