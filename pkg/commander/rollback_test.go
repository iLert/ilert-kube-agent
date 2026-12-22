package commander

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func TestPreviousRevision(t *testing.T) {
	tests := []struct {
		revisions []int64
		want      int
	}{
		{nil, -1},
		{[]int64{3}, -1},
		{[]int64{1, 2, 3}, 1},
		{[]int64{3, 1, 2}, 2},
		{[]int64{4, 2, 3}, 2}, // revision 1 was rolled back to and became 4
		{[]int64{5, 5}, -1},
	}
	for _, tt := range tests {
		if got := previousRevision(tt.revisions); got != tt.want {
			t.Errorf("previousRevision(%v) = %d, want %d", tt.revisions, got, tt.want)
		}
	}
}

func TestFindPreviousControllerRevision(t *testing.T) {
	controller := true
	owner := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "web", UID: types.UID("web-uid")}}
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
		revision("web-1", 1, "web-uid"),
		revision("web-3", 3, "web-uid"),
		revision("other-9", 9, "other-uid"),
		revision("web-2", 2, "web-uid"),
	}

	got := findPreviousControllerRevision(items, owner)
	if got == nil || got.Name != "web-2" {
		t.Fatalf("findPreviousControllerRevision = %v, want web-2", got)
	}
	if got := findPreviousControllerRevision(items[1:3], owner); got != nil {
		t.Errorf("with a single own revision: got %s, want nil", got.Name)
	}
}
