package commander

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func TestLatestControllerRevision(t *testing.T) {
	controller := true
	owner := &appsv1.DaemonSet{ObjectMeta: metav1.ObjectMeta{Name: "agent", UID: types.UID("agent-uid")}}
	revision := func(name string, number int64, uid types.UID) appsv1.ControllerRevision {
		return appsv1.ControllerRevision{
			ObjectMeta: metav1.ObjectMeta{
				Name:            name,
				OwnerReferences: []metav1.OwnerReference{{UID: uid, Controller: &controller}},
			},
			Revision: number,
		}
	}
	items := []appsv1.ControllerRevision{
		revision("agent-a", 1, "agent-uid"),
		revision("agent-b", 4, "agent-uid"), // revision 2, rolled back to
		revision("other-c", 9, "other-uid"),
		revision("agent-d", 3, "agent-uid"),
	}

	got := latestControllerRevision(items, owner)
	if got == nil || got.Name != "agent-b" {
		t.Fatalf("latestControllerRevision = %v, want agent-b", got)
	}
	if got := latestControllerRevision(items[2:3], owner); got != nil {
		t.Errorf("without an own revision: got %s, want nil", got.Name)
	}
}

func TestPodOfRevision(t *testing.T) {
	controller := true
	owner := &appsv1.DaemonSet{ObjectMeta: metav1.ObjectMeta{Name: "agent", UID: types.UID("agent-uid")}}
	deleted := metav1.Now()
	pod := func(name, hash string, uid types.UID, deletionTimestamp *metav1.Time) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:              name,
				Labels:            map[string]string{appsv1.DefaultDaemonSetUniqueLabelKey: hash},
				OwnerReferences:   []metav1.OwnerReference{{UID: uid, Controller: &controller}},
				DeletionTimestamp: deletionTimestamp,
			},
		}
	}
	pods := []corev1.Pod{
		pod("agent-old", "aaa", "agent-uid", nil), // previous revision, still running
		pod("other-new", "bbb", "other-uid", nil), // same hash, other owner
		pod("agent-leaving", "bbb", "agent-uid", &deleted),
		pod("agent-new", "bbb", "agent-uid", nil),
	}

	got := podOfRevision(pods, owner, "bbb")
	if got == nil || got.Name != "agent-new" {
		t.Fatalf("podOfRevision = %v, want agent-new", got)
	}
	if got := podOfRevision(pods[:1], owner, "bbb"); got != nil {
		t.Errorf("with only the previous revision: got %s, want nil", got.Name)
	}
	if got := podOfRevision(pods, owner, ""); got != nil {
		t.Errorf("without a hash: got %s, want nil", got.Name)
	}
}
