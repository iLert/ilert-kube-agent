package commander

import (
	"encoding/json"
	"fmt"
	"strconv"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// revisionAnnotation is where the Deployment controller numbers its ReplicaSets.
const revisionAnnotation = "deployment.kubernetes.io/revision"

// previousReplicaSet returns the Deployment's ReplicaSet with the second-highest revision, the one
// `kubectl rollout undo` restores. The order comes from the revision annotation, never from creation time: the
// Deployment controller reuses an old ReplicaSet when a rollout returns to its template and bumps its revision.
func previousReplicaSet(deployment *appsv1.Deployment, replicaSets []appsv1.ReplicaSet) *appsv1.ReplicaSet {
	var latest, previous *appsv1.ReplicaSet
	var latestRevision, previousRevision int64
	for i := range replicaSets {
		rs := &replicaSets[i]
		revision, err := strconv.ParseInt(rs.Annotations[revisionAnnotation], 10, 64)
		if err != nil || !metav1.IsControlledBy(rs, deployment) {
			continue
		}

		if latest == nil || revision > latestRevision {
			previous, previousRevision = latest, latestRevision
			latest, latestRevision = rs, revision
		} else if previous == nil || revision > previousRevision {
			previous, previousRevision = rs, revision
		}
	}

	return previous
}

// previousControllerRevision returns the owner's ControllerRevision with the second-highest revision number, the one
// `kubectl rollout undo` restores for a StatefulSet or DaemonSet.
func previousControllerRevision(owner metav1.Object, revisions []appsv1.ControllerRevision) *appsv1.ControllerRevision {
	var latest, previous *appsv1.ControllerRevision
	for i := range revisions {
		revision := &revisions[i]
		if !metav1.IsControlledBy(revision, owner) {
			continue
		}

		if latest == nil || revision.Revision > latest.Revision {
			previous, latest = latest, revision
		} else if previous == nil || revision.Revision > previous.Revision {
			previous = revision
		}
	}

	return previous
}

// deploymentRollbackPatch is a JSON patch that replaces the Deployment's pod template with the ReplicaSet's, without
// the pod-template-hash label, which belongs to the ReplicaSet only (as `kubectl rollout undo` does). A replace, not a
// merge, so labels and annotations that only the bad revision added do not survive the rollback.
func deploymentRollbackPatch(rs *appsv1.ReplicaSet) ([]byte, error) {
	template := rs.Spec.Template.DeepCopy()
	delete(template.Labels, appsv1.DefaultDeploymentUniqueLabelKey)

	patch, err := json.Marshal([]map[string]interface{}{{"op": "replace", "path": "/spec/template", "value": template}})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal rollback patch: %v", err)
	}

	return patch, nil
}
