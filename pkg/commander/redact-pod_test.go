package commander

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func secretSecretRef() *corev1.EnvVarSource {
	return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: "db"},
		Key:                  "password",
	}}
}

// agentPod looks like the kube-agent's own pod as the Terraform module deploys it: keys passed as flags, plus an app
// container with literal env values, an init container and kubectl's last-applied manifest.
func agentPod() *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "checkout-7d9f",
			Namespace: "shop",
			Annotations: map[string]string{
				lastAppliedAnnotation: `{"spec":{"containers":[{"env":[{"name":"DB_PASSWORD","value":"hunter2"}]}]}}`,
				"team":                "payments",
			},
			ManagedFields: []metav1.ManagedFieldsEntry{{Manager: "kubectl"}},
		},
		Spec: corev1.PodSpec{
			InitContainers: []corev1.Container{{
				Name: "migrate",
				Env:  []corev1.EnvVar{{Name: "DATABASE_URL", Value: "postgres://app:hunter2@db/app"}},
			}},
			Containers: []corev1.Container{
				{
					Name:    "ilert-kube-agent",
					Command: []string{"/bin/ilert-kube-agent"},
					Args: []string{
						"--settings.apiKey=il1api123",
						"--settings.httpAuthorizationKey=s3cr3t",
						"--settings.port=9092",
						"--config=/etc/ilert-kube-agent/config.yaml",
					},
				},
				{
					Name: "app",
					Args: []string{"--db-password", "hunter2", "--verbose"},
					Env: []corev1.EnvVar{
						{Name: "LOG_LEVEL", Value: "info"},
						{Name: "DB_PASSWORD", ValueFrom: secretSecretRef()},
					},
				},
			},
		},
	}
}

func TestRedactPodReplacesLiteralEnvValuesAndKeepsNamesAndReferences(t *testing.T) {
	redacted := redactPod(agentPod())

	want := []corev1.EnvVar{
		{Name: "LOG_LEVEL", Value: RedactedValue},
		{Name: "DB_PASSWORD", ValueFrom: secretSecretRef()},
	}
	if got := redacted.Spec.Containers[1].Env; !reflect.DeepEqual(got, want) {
		t.Fatalf("env = %+v, want %+v", got, want)
	}
	if got := redacted.Spec.InitContainers[0].Env[0].Value; got != RedactedValue {
		t.Fatalf("init container env value = %q, want it redacted", got)
	}
}

func TestRedactPodReplacesSecretFlagValuesAndKeepsTheOtherArgs(t *testing.T) {
	redacted := redactPod(agentPod())

	wantAgentArgs := []string{
		"--settings.apiKey=" + RedactedValue,
		"--settings.httpAuthorizationKey=" + RedactedValue,
		"--settings.port=9092",
		"--config=/etc/ilert-kube-agent/config.yaml",
	}
	if got := redacted.Spec.Containers[0].Args; !reflect.DeepEqual(got, wantAgentArgs) {
		t.Fatalf("agent args = %v, want %v", got, wantAgentArgs)
	}

	wantAppArgs := []string{"--db-password", RedactedValue, "--verbose"}
	if got := redacted.Spec.Containers[1].Args; !reflect.DeepEqual(got, wantAppArgs) {
		t.Fatalf("app args = %v, want %v", got, wantAppArgs)
	}
}

func TestRedactPodReplacesTheLastAppliedManifestAndDropsManagedFields(t *testing.T) {
	redacted := redactPod(agentPod())

	wantAnnotations := map[string]string{lastAppliedAnnotation: RedactedValue, "team": "payments"}
	if !reflect.DeepEqual(redacted.Annotations, wantAnnotations) {
		t.Fatalf("annotations = %v, want %v", redacted.Annotations, wantAnnotations)
	}
	if redacted.ManagedFields != nil {
		t.Fatalf("managed fields = %v, want none", redacted.ManagedFields)
	}
}

func TestRedactPodLeavesTheOriginalPodUntouched(t *testing.T) {
	pod := agentPod()
	redactPod(pod)

	if !reflect.DeepEqual(pod, agentPod()) {
		t.Fatal("redactPod changed the pod it was given")
	}
}
