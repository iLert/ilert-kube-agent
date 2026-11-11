package commander

import (
	"regexp"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// RedactedValue replaces secret material in a pod the agent returns.
const RedactedValue = "[redacted by ilert-kube-agent]"

// lastAppliedAnnotation holds the whole manifest kubectl last applied, literal env values and args included.
const lastAppliedAnnotation = "kubectl.kubernetes.io/last-applied-configuration"

// secretFlag matches a command-line flag whose name suggests a secret, such as --settings.apiKey or --db-password.
// Over-matching (--sort-key) only hides a value; under-matching would hand a credential to the model.
var secretFlag = regexp.MustCompile(`(?i)^-{1,2}[a-z0-9_.-]*(password|passwd|pwd|secret|token|key|credential|auth)[a-z0-9_.-]*$`)

// redactPod returns a copy of the pod without the secret material it commonly carries, so that describing a pod
// does not hand credentials to whoever reads the answer (for ilert: the LLM). It replaces:
//   - every literal env var value (names and valueFrom references stay; they explain the configuration),
//   - the value of every secret-named flag in command and args, as --flag=value or as --flag value,
//   - the last-applied-configuration annotation, a copy of the manifest with all of the above.
//
// Managed fields are dropped: they only list field paths, at a size that crowds out the useful parts.
func redactPod(pod *corev1.Pod) *corev1.Pod {
	redacted := pod.DeepCopy()
	for i := range redacted.Spec.InitContainers {
		redactContainer(&redacted.Spec.InitContainers[i].Env, redacted.Spec.InitContainers[i].Command, redacted.Spec.InitContainers[i].Args)
	}
	for i := range redacted.Spec.Containers {
		redactContainer(&redacted.Spec.Containers[i].Env, redacted.Spec.Containers[i].Command, redacted.Spec.Containers[i].Args)
	}
	for i := range redacted.Spec.EphemeralContainers {
		common := &redacted.Spec.EphemeralContainers[i].EphemeralContainerCommon
		redactContainer(&common.Env, common.Command, common.Args)
	}

	if _, found := redacted.Annotations[lastAppliedAnnotation]; found {
		redacted.Annotations[lastAppliedAnnotation] = RedactedValue
	}
	redacted.ManagedFields = nil

	return redacted
}

func redactContainer(env *[]corev1.EnvVar, command, args []string) {
	for i := range *env {
		if (*env)[i].Value != "" {
			(*env)[i].Value = RedactedValue
		}
	}
	redactSecretFlags(command)
	redactSecretFlags(args)
}

// redactSecretFlags replaces, in place, the value of each secret-named flag.
func redactSecretFlags(args []string) {
	for i, arg := range args {
		name, _, hasValue := strings.Cut(arg, "=")
		if !secretFlag.MatchString(name) {
			continue
		}

		if hasValue {
			args[i] = name + "=" + RedactedValue
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			args[i+1] = RedactedValue
		}
	}
}
