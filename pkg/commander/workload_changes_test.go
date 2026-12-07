package commander

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// The fake clientset has no controllers, so each test simulates the one that reacts to the patch,
// after controllerDelay, so that the agent first sees the workload unchanged, as in a cluster.

const testNamespace = "default"

const controllerDelay = 200 * time.Millisecond

var isController = true

func ownedBy(kind, name string, uid types.UID) []metav1.OwnerReference {
	return []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: kind, Name: name, UID: uid, Controller: &isController}}
}

func podTemplate(app, image string) corev1.PodTemplateSpec {
	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": app}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: app, Image: image}}},
	}
}

func testPod(name, app string, labels map[string]string, owner []metav1.OwnerReference, phase corev1.PodPhase) *corev1.Pod {
	podLabels := map[string]string{"app": app}
	for k, v := range labels {
		podLabels[k] = v
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testNamespace, Labels: podLabels, OwnerReferences: owner},
		Status:     corev1.PodStatus{Phase: phase},
	}
}

func controllerRevision(t *testing.T, kind, owner string, uid types.UID, revision int64, hash string, template corev1.PodTemplateSpec) *appsv1.ControllerRevision {
	t.Helper()
	raw, err := json.Marshal(template)
	if err != nil {
		t.Fatal(err)
	}
	var templatePatch map[string]interface{}
	if err := json.Unmarshal(raw, &templatePatch); err != nil {
		t.Fatal(err)
	}
	templatePatch["$patch"] = "replace"
	data, err := json.Marshal(map[string]interface{}{"spec": map[string]interface{}{"template": templatePatch}})
	if err != nil {
		t.Fatal(err)
	}
	return &appsv1.ControllerRevision{
		ObjectMeta: metav1.ObjectMeta{
			Name:            fmt.Sprintf("%s-%d", owner, revision),
			Namespace:       testNamespace,
			Labels:          map[string]string{"app": owner, appsv1.ControllerRevisionHashLabelKey: hash},
			OwnerReferences: ownedBy(kind, owner, uid),
		},
		Data:     runtime.RawExtension{Raw: data},
		Revision: revision,
	}
}

// afterPatch raises the generation of a patched object, as the API server does, and runs controller
// with a copy of it after controllerDelay. The returned function waits for controller to return.
func afterPatch(t *testing.T, clientset *fake.Clientset, resource string, controller func(patched runtime.Object)) (wait func()) {
	t.Helper()
	var wg sync.WaitGroup
	clientset.PrependReactor("patch", resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
		handled, obj, err := k8stesting.ObjectReaction(clientset.Tracker())(action)
		if !handled || err != nil {
			return handled, obj, err
		}
		accessor, err := meta.Accessor(obj)
		if err != nil {
			return true, nil, err
		}
		accessor.SetGeneration(accessor.GetGeneration() + 1)
		if err := clientset.Tracker().Update(action.GetResource(), obj, action.GetNamespace()); err != nil {
			return true, nil, err
		}
		patched := obj.DeepCopyObject()
		wg.Go(func() {
			time.Sleep(controllerDelay)
			controller(patched)
		})
		return true, obj, nil
	})
	return wg.Wait
}

func TestRollbackDeployment(t *testing.T) {
	for _, paused := range []bool{false, true} {
		t.Run(fmt.Sprintf("paused=%t", paused), func(t *testing.T) {
			t.Parallel()
			created := metav1.NewTime(time.Now().Add(-time.Hour))
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: testNamespace, UID: "web-uid", Generation: 3},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
					Template: podTemplate("web", "web:3"),
					Paused:   paused,
				},
			}
			replicaSet := func(name string, revision int, replicas int32, owner []metav1.OwnerReference) *appsv1.ReplicaSet {
				hash := fmt.Sprintf("hash%d", revision)
				template := podTemplate("web", fmt.Sprintf("web:%d", revision))
				template.Labels[appsv1.DefaultDeploymentUniqueLabelKey] = hash
				return &appsv1.ReplicaSet{
					ObjectMeta: metav1.ObjectMeta{
						Name:              name,
						Namespace:         testNamespace,
						UID:               types.UID(name + "-uid"),
						Labels:            map[string]string{"app": "web", appsv1.DefaultDeploymentUniqueLabelKey: hash},
						Annotations:       map[string]string{deploymentRevisionAnnotation: fmt.Sprint(revision)},
						OwnerReferences:   owner,
						CreationTimestamp: metav1.NewTime(created.Add(time.Duration(revision) * time.Minute)),
					},
					Spec: appsv1.ReplicaSetSpec{
						Replicas: &replicas,
						Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web", appsv1.DefaultDeploymentUniqueLabelKey: hash}},
						Template: template,
					},
				}
			}
			owner := ownedBy("Deployment", "web", "web-uid")
			clientset := fake.NewClientset(
				deployment,
				replicaSet("web-1", 1, 0, owner),
				replicaSet("web-2", 2, 0, owner),
				replicaSet("web-3", 3, 1, owner),
				replicaSet("other-9", 9, 1, ownedBy("Deployment", "other", "other-uid")), // same labels, other owner
				testPod("web-3-aaaaa", "web", map[string]string{appsv1.DefaultDeploymentUniqueLabelKey: "hash3"}, ownedBy("ReplicaSet", "web-3", "web-3-uid"), corev1.PodRunning),
			)
			wait := afterPatch(t, clientset, "deployments", func(runtime.Object) {
				if paused {
					return // the deployment controller does not roll out a paused deployment
				}
				pod := testPod("web-2-bbbbb", "web", map[string]string{appsv1.DefaultDeploymentUniqueLabelKey: "hash2"}, ownedBy("ReplicaSet", "web-2", "web-2-uid"), corev1.PodPending)
				if _, err := clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod, metav1.CreateOptions{}); err != nil {
					t.Error(err)
				}
			})

			waitTimeout := 3 * time.Second
			if paused {
				waitTimeout = 500 * time.Millisecond
			}
			newPodName, err := rollbackDeployment(clientset, testNamespace, "web", waitTimeout)
			wait()
			if err != nil {
				t.Fatalf("rollbackDeployment: %v", err)
			}

			got, err := clientset.AppsV1().Deployments(testNamespace).Get(context.TODO(), "web", metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			// Revision 2's template, without the pod-template-hash label of its replica set.
			if want := podTemplate("web", "web:2"); !apiequality.Semantic.DeepEqual(got.Spec.Template, want) {
				t.Errorf("pod template after the rollback: %s, want revision 2's: %s", describeTemplate(got.Spec.Template), describeTemplate(want))
			}
			if paused {
				if newPodName != nil {
					t.Errorf("newPodName = %q, want null: a paused deployment starts no pod", *newPodName)
				}
			} else if newPodName == nil || *newPodName != "web-2-bbbbb" {
				t.Errorf("newPodName = %v, want web-2-bbbbb", printable(newPodName))
			}
		})
	}
}

// A rollback during a stuck rollout: web-1 runs revision 3 and crash-loops, web-0 still runs revision 2.
func TestRollbackStatefulSet(t *testing.T) {
	statefulSet := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: testNamespace, UID: "web-uid", Generation: 3},
		Spec: appsv1.StatefulSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
			Template: podTemplate("web", "web:3"),
		},
		Status: appsv1.StatefulSetStatus{ObservedGeneration: 3, CurrentRevision: "web-hash2", UpdateRevision: "web-hash3"},
	}
	owner := ownedBy("StatefulSet", "web", "web-uid")
	clientset := fake.NewClientset(
		statefulSet,
		controllerRevision(t, "StatefulSet", "web", "web-uid", 1, "web-hash1", podTemplate("web", "web:1")),
		controllerRevision(t, "StatefulSet", "web", "web-uid", 2, "web-hash2", podTemplate("web", "web:2")),
		controllerRevision(t, "StatefulSet", "web", "web-uid", 3, "web-hash3", podTemplate("web", "web:3")),
		testPod("web-0", "web", map[string]string{appsv1.ControllerRevisionHashLabelKey: "web-hash2"}, owner, corev1.PodRunning),
		testPod("web-1", "web", map[string]string{appsv1.ControllerRevisionHashLabelKey: "web-hash3"}, owner, corev1.PodRunning),
	)
	wait := afterPatch(t, clientset, "statefulsets", func(patched runtime.Object) {
		// The template is revision 2's again, which becomes the update revision.
		updated := patched.(*appsv1.StatefulSet)
		updated.Status.ObservedGeneration = updated.Generation
		updated.Status.UpdateRevision = "web-hash2"
		if _, err := clientset.AppsV1().StatefulSets(testNamespace).Update(context.TODO(), updated, metav1.UpdateOptions{}); err != nil {
			t.Error(err)
		}
	})

	newPodName, err := rollbackStatefulSet(clientset, testNamespace, "web", 3*time.Second)
	wait()
	if err != nil {
		t.Fatalf("rollbackStatefulSet: %v", err)
	}

	got, err := clientset.AppsV1().StatefulSets(testNamespace).Get(context.TODO(), "web", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := podTemplate("web", "web:2"); !apiequality.Semantic.DeepEqual(got.Spec.Template, want) {
		t.Errorf("pod template after the rollback: %s, want revision 2's: %s", describeTemplate(got.Spec.Template), describeTemplate(want))
	}
	// web-0 runs revision 2; web-1, the crash-looping pod of revision 3, is not new.
	if newPodName == nil || *newPodName != "web-0" {
		t.Errorf("newPodName = %v, want web-0, a pod of revision 2", printable(newPodName))
	}
}

func TestDaemonSetNewPodName(t *testing.T) {
	tests := []struct {
		name   string
		change func(clientset *fake.Clientset, waitTimeout time.Duration) (*string, error)
		// Whether the controller makes revision 2, whose template it is again, the newest, or adds revision 4.
		reusesRevision2 bool
		startsPod       bool
		waitTimeout     time.Duration
		want            *string
	}{
		{
			name: "rollback",
			change: func(clientset *fake.Clientset, waitTimeout time.Duration) (*string, error) {
				return rollbackDaemonSet(clientset, testNamespace, "agent", waitTimeout)
			},
			reusesRevision2: true,
			startsPod:       true,
			waitTimeout:     3 * time.Second,
			want:            ptr("agent-bbbbb"),
		},
		{
			name: "resources change",
			change: func(clientset *fake.Clientset, waitTimeout time.Duration) (*string, error) {
				resources := SetOnlyCPULimit("200m")
				return setDaemonSetResources(clientset, testNamespace, "agent", &resources, waitTimeout)
			},
			startsPod:   true,
			waitTimeout: 3 * time.Second,
			want:        ptr("agent-bbbbb"),
		},
		{
			// Without maxSurge, the new pod starts only after the old one has
			// terminated, which can take longer than waitTimeout.
			name: "rollback, no new pod within waitTimeout",
			change: func(clientset *fake.Clientset, waitTimeout time.Duration) (*string, error) {
				return rollbackDaemonSet(clientset, testNamespace, "agent", waitTimeout)
			},
			reusesRevision2: true,
			waitTimeout:     1500 * time.Millisecond,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			daemonSet := &appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: testNamespace, UID: "agent-uid", Generation: 3},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "agent"}},
					Template: podTemplate("agent", "agent:3"),
				},
				Status: appsv1.DaemonSetStatus{ObservedGeneration: 3},
			}
			owner := ownedBy("DaemonSet", "agent", "agent-uid")
			clientset := fake.NewClientset(
				daemonSet,
				controllerRevision(t, "DaemonSet", "agent", "agent-uid", 1, "hash1", podTemplate("agent", "agent:1")),
				controllerRevision(t, "DaemonSet", "agent", "agent-uid", 2, "hash2", podTemplate("agent", "agent:2")),
				controllerRevision(t, "DaemonSet", "agent", "agent-uid", 3, "hash3", podTemplate("agent", "agent:3")),
				// The old pod keeps running until the controller replaces it.
				testPod("agent-aaaaa", "agent", map[string]string{appsv1.DefaultDaemonSetUniqueLabelKey: "hash3"}, owner, corev1.PodRunning),
			)
			wait := afterPatch(t, clientset, "daemonsets", func(patched runtime.Object) {
				ctx := context.TODO()
				revisions := clientset.AppsV1().ControllerRevisions(testNamespace)
				hash := "hash4"
				if tt.reusesRevision2 {
					hash = "hash2"
					revision, err := revisions.Get(ctx, "agent-2", metav1.GetOptions{})
					if err != nil {
						t.Error(err)
						return
					}
					revision.Revision = 4
					if _, err := revisions.Update(ctx, revision, metav1.UpdateOptions{}); err != nil {
						t.Error(err)
						return
					}
				} else {
					updated := patched.(*appsv1.DaemonSet)
					if _, err := revisions.Create(ctx, controllerRevision(t, "DaemonSet", "agent", "agent-uid", 4, hash, updated.Spec.Template), metav1.CreateOptions{}); err != nil {
						t.Error(err)
						return
					}
				}
				// The controller records the revision before it observes the generation.
				updated := patched.(*appsv1.DaemonSet)
				updated.Status.ObservedGeneration = updated.Generation
				if _, err := clientset.AppsV1().DaemonSets(testNamespace).Update(ctx, updated, metav1.UpdateOptions{}); err != nil {
					t.Error(err)
					return
				}
				if tt.startsPod {
					pod := testPod("agent-bbbbb", "agent", map[string]string{appsv1.DefaultDaemonSetUniqueLabelKey: hash}, owner, corev1.PodPending)
					if _, err := clientset.CoreV1().Pods(testNamespace).Create(ctx, pod, metav1.CreateOptions{}); err != nil {
						t.Error(err)
					}
				}
			})

			newPodName, err := tt.change(clientset, tt.waitTimeout)
			wait()
			if err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if printable(newPodName) != printable(tt.want) {
				t.Errorf("newPodName = %v, want %v", printable(newPodName), printable(tt.want))
			}
			if tt.reusesRevision2 {
				got, err := clientset.AppsV1().DaemonSets(testNamespace).Get(context.TODO(), "agent", metav1.GetOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if want := podTemplate("agent", "agent:2"); !apiequality.Semantic.DeepEqual(got.Spec.Template, want) {
					t.Errorf("pod template after the rollback: %s, want revision 2's: %s", describeTemplate(got.Spec.Template), describeTemplate(want))
				}
			}
		})
	}
}

func describeTemplate(template corev1.PodTemplateSpec) string {
	var images []string
	for _, container := range template.Spec.Containers {
		images = append(images, container.Image)
	}
	return fmt.Sprintf("labels %v, images %v", template.Labels, images)
}

func ptr(s string) *string { return &s }

func printable(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

func TestReplicasOnlyChange(t *testing.T) {
	replicas := int64(2)
	resources := Resources{Replicas: &replicas}

	t.Run("adds no resource patch to a container without resources", func(t *testing.T) {
		container := corev1.Container{Name: "app", Image: "app:1"}
		if patches := createContainerResourcePatches(0, &container, &resources); patches != nil {
			t.Errorf("patches = %v, want none", patches)
		}
	})

	t.Run("fails for a daemon set", func(t *testing.T) {
		clientset := fake.NewClientset(&appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: testNamespace},
			Spec:       appsv1.DaemonSetSpec{Template: podTemplate("agent", "agent:1")},
		})
		if _, err := setDaemonSetResources(clientset, testNamespace, "agent", &resources, time.Second); err == nil {
			t.Error("err = nil, want an error")
		}
	})

	t.Run("answers null for a deployment without a replica set for its template", func(t *testing.T) {
		clientset := fake.NewClientset(&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: testNamespace, UID: "app-uid"},
			Spec: appsv1.DeploymentSpec{
				Paused:   true,
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "app"}},
				Template: podTemplate("app", "app:2"),
			},
		})
		newPodName, err := setDeploymentResources(clientset, testNamespace, "app", &resources, time.Second)
		if err != nil || newPodName != nil {
			t.Errorf("setDeploymentResources = %v, %v, want null, nil", printable(newPodName), err)
		}
	})
}
