package commander

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// --run-once looks up the workloads of pods without setting up the HTTP API.
// A pod that is gone by then is reported as not found, and other errors as
// they are.
func TestFindWorkloadByPodNameWithoutSetup(t *testing.T) {
	for _, status := range []metav1.Status{
		apierrors.NewNotFound(corev1.Resource("pods"), "web-s").Status(),
		apierrors.NewInternalError(errors.New("etcd unavailable")).Status(),
	} {
		status.TypeMeta = metav1.TypeMeta{Kind: "Status", APIVersion: "v1"}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(status.Code))
			_ = json.NewEncoder(w).Encode(status)
		}))
		clientset, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		_, err, isPodNotFound := FindWorkloadByPodName(clientset, "default", "web-s")
		server.Close()
		wantNotFound := status.Reason == metav1.StatusReasonNotFound
		if err == nil || isPodNotFound != wantNotFound {
			t.Errorf("%s: got error %v and pod not found %t, want an error and %t", status.Reason, err, isPodNotFound, wantNotFound)
		}
	}
}
