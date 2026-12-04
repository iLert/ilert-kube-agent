package commander

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog/log"
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func FindWorkloadByPodName(clientset *kubernetes.Clientset, namespace, podName string) (*WorkloadInfo, error, bool) {
	pod, err := clientset.CoreV1().Pods(namespace).Get(context.TODO(), podName, metav1.GetOptions{})
	if err != nil {
		log.Error().Err(err).
			Str("pod_name", podName).
			Str("namespace", namespace).
			Msg("failed to get pod")

		if ErrorMatchers.PodNotFound.Match([]byte(err.Error())) {
			return nil, fmt.Errorf("pod not found: %v", err), true
		}

		return nil, fmt.Errorf("failed to get pod: %v", err), false
	}

	for _, owner := range pod.OwnerReferences {
		switch owner.Kind {
		case "ReplicaSet":
			rs, err := clientset.AppsV1().ReplicaSets(namespace).Get(context.TODO(), owner.Name, metav1.GetOptions{})
			if err != nil {
				log.Error().Err(err).
					Str("pod_name", podName).
					Str("namespace", namespace).
					Msg("failed to get replica set")
				continue
			}
			for _, rsOwner := range rs.OwnerReferences {
				if rsOwner.Kind == "Deployment" {
					return &WorkloadInfo{Type: WorkloadTypeDeployment, Name: rsOwner.Name}, nil, false
				}
			}
		case "StatefulSet":
			return &WorkloadInfo{Type: WorkloadTypeStatefulSet, Name: owner.Name}, nil, false
		case "Deployment":
			return &WorkloadInfo{Type: WorkloadTypeDeployment, Name: owner.Name}, nil, false
		case "DaemonSet":
			return &WorkloadInfo{Type: WorkloadTypeDaemonSet, Name: owner.Name}, nil, false
		}
	}

	return nil, fmt.Errorf("could not determine workload type for pod %s", podName), false
}

func getNewPodNameForDeployment(deployment *v1.Deployment, currentRS *v1.ReplicaSet, clientset *kubernetes.Clientset, timeout time.Duration, chPodName chan *string, chError chan error) {
	for start := time.Now(); start.Add(timeout).After(time.Now()); {
		deployment, err := clientset.AppsV1().Deployments(deployment.Namespace).Get(context.TODO(), deployment.Name, metav1.GetOptions{})
		if err != nil {
			log.Error().Err(err).
				Str("deployment_name", deployment.Name).
				Str("namespace", deployment.Namespace).
				Msg("failed to get deployment")
			chPodName <- nil
			chError <- fmt.Errorf("failed to get deployment: %v", err)
			return
		}
		_, _, newRS, err := GetAllReplicaSets(deployment, clientset.AppsV1())
		if err != nil {
			chPodName <- nil
			chError <- err
			return
		}
		if newRS != nil && currentRS != nil && newRS.UID != currentRS.UID {
			log.Info().Str("new pod-template-hash", newRS.Labels["pod-template-hash"]).Str("old pod-template-hash", currentRS.Labels["pod-template-hash"]).Msg("Found new replica set: " + newRS.Name)
			podTemplateHash := newRS.Labels["pod-template-hash"]

			for start.Add(timeout).After(time.Now()) {
				podList, err := clientset.CoreV1().Pods(deployment.Namespace).List(context.TODO(), metav1.ListOptions{LabelSelector: "pod-template-hash=" + podTemplateHash})
				if err != nil {
					log.Warn().Err(err).
						Str("deployment_name", deployment.Name).
						Str("namespace", deployment.Namespace).
						Msg("failed to list pods")
					chPodName <- nil
					chError <- fmt.Errorf("failed to list pods")
					return
				}

				if len(podList.Items) == 0 {
					time.Sleep(time.Second)
					continue
				} else {
					newPodName := podList.Items[0].Name
					log.Info().Interface("newPodName", newPodName).Msg("Found new pod name")
					chPodName <- &newPodName
					chError <- nil
					return
				}
			}
			chPodName <- nil
			chError <- errors.New("timeout before a new replica is found")
			return
		}
		time.Sleep(time.Second)
	}
	chPodName <- nil
	chError <- errors.New("timeout before a new replica is found")
}

// getNewPodNameForStatefulSet sends the name of a pod, in any phase, of the
// stateful set's update revision once it differs from previousUpdateRevision,
// the update revision before the patch. The current revision is no measure:
// while a rollout is in progress it is older than the update revision, whose
// pods would then be taken for new ones.
func getNewPodNameForStatefulSet(statefulSet *v1.StatefulSet, previousUpdateRevision string, clientset *kubernetes.Clientset, timeout time.Duration, chPodName chan *string, chError chan error) {
	for start := time.Now(); start.Add(timeout).After(time.Now()); {
		statefulSet, err := clientset.AppsV1().StatefulSets(statefulSet.Namespace).Get(context.TODO(), statefulSet.Name, metav1.GetOptions{})
		if err != nil {
			log.Error().Err(err).
				Str("statefulset_name", statefulSet.Name).
				Str("namespace", statefulSet.Namespace).
				Msg("failed to get statefulset")
			chPodName <- nil
			chError <- fmt.Errorf("failed to get statefulset: %v", err)
			return
		}
		updateRevision := statefulSet.Status.UpdateRevision
		if updateRevision != previousUpdateRevision {
			log.Info().Str("new controller-revision-hash", updateRevision).Str("old controller-revision-hash", previousUpdateRevision).Msg("Found new replica set: " + statefulSet.Name)
			for start.Add(timeout).After(time.Now()) {
				podList, err := clientset.CoreV1().Pods(statefulSet.Namespace).List(context.TODO(), metav1.ListOptions{LabelSelector: "controller-revision-hash=" + updateRevision})
				if err != nil {
					log.Warn().Err(err).
						Str("statefulset_name", statefulSet.Name).
						Str("namespace", statefulSet.Namespace).
						Msg("failed to list pods")
					chPodName <- nil
					chError <- fmt.Errorf("failed to list pods")
					return
				}

				if len(podList.Items) == 0 {
					time.Sleep(time.Second)
					continue
				} else {
					newPodName := podList.Items[0].Name
					log.Info().Interface("newPodName", newPodName).Msg("Found new pod name")
					chPodName <- &newPodName
					chError <- nil
					return
				}
			}
			chPodName <- nil
			chError <- errors.New("timeout before a new replica is found")
			return
		}
		time.Sleep(time.Second)
	}
	chPodName <- nil
	chError <- errors.New("timeout before a new replica is found")
}

func getRunningPodNameForDeployment(deployment *v1.Deployment, currentRS *v1.ReplicaSet, clientset *kubernetes.Clientset, timeout time.Duration, chPodName chan *string, chError chan error) {
	time.Sleep(timeout)
	podList, err := clientset.CoreV1().Pods(deployment.Namespace).List(context.TODO(), metav1.ListOptions{LabelSelector: "pod-template-hash=" + currentRS.Labels["pod-template-hash"], FieldSelector: "status.phase==Running"})
	if err != nil {
		log.Warn().Err(err).
			Str("deployment_name", deployment.Name).
			Str("namespace", deployment.Namespace).
			Msg("failed to list pods")
		chPodName <- nil
		chError <- fmt.Errorf("failed to list pods")
		return
	}

	if len(podList.Items) == 0 {
		chPodName <- nil
		chError <- errors.New("no running pod found after timeout")
		return
	} else {
		newPodName := podList.Items[0].Name
		log.Info().Interface("newPodName", newPodName).Msg("Found running pod name")
		chPodName <- &newPodName
		chError <- nil
		return
	}
}

func getRunningPodNameForStatefulSet(statefulSet *v1.StatefulSet, currentRevision string, clientset *kubernetes.Clientset, timeout time.Duration, chPodName chan *string, chError chan error) {
	time.Sleep(timeout)
	podList, err := clientset.CoreV1().Pods(statefulSet.Namespace).List(context.TODO(), metav1.ListOptions{LabelSelector: "controller-revision-hash=" + currentRevision})
	if err != nil {
		log.Warn().Err(err).
			Str("statefulset_name", statefulSet.Name).
			Str("namespace", statefulSet.Namespace).
			Msg("failed to list pods")
		chPodName <- nil
		chError <- fmt.Errorf("failed to list pods")
		return
	}

	if len(podList.Items) == 0 {
		chPodName <- nil
		chError <- errors.New("no running pod found after timeout")
		return
	} else {
		newPodName := podList.Items[0].Name
		log.Info().Interface("newPodName", newPodName).Msg("Found running pod name")
		chPodName <- &newPodName
		chError <- nil
		return
	}

}

// getNewPodNameForDaemonSet sends the name of a pod, in any phase, that runs
// the pod template of patched, the daemon set as the patch returned it. The
// pods of the previous template keep running until the controller replaces
// them, so a new pod is recognized by the controller-revision-hash label of
// the newest controller revision. The controller records that revision before
// it marks the patched generation as observed.
func getNewPodNameForDaemonSet(patched *v1.DaemonSet, clientset *kubernetes.Clientset, timeout time.Duration, chPodName chan *string, chError chan error) {
	selector, err := metav1.LabelSelectorAsSelector(patched.Spec.Selector)
	if err != nil {
		chPodName <- nil
		chError <- fmt.Errorf("invalid daemonset selector: %v", err)
		return
	}
	listOptions := metav1.ListOptions{LabelSelector: selector.String()}

	for start := time.Now(); start.Add(timeout).After(time.Now()); time.Sleep(time.Second) {
		daemonSet, err := clientset.AppsV1().DaemonSets(patched.Namespace).Get(context.TODO(), patched.Name, metav1.GetOptions{})
		if err != nil {
			log.Error().Err(err).
				Str("daemonset_name", patched.Name).
				Str("namespace", patched.Namespace).
				Msg("failed to get daemonset")
			chPodName <- nil
			chError <- fmt.Errorf("failed to get daemonset: %v", err)
			return
		}
		if daemonSet.Status.ObservedGeneration < patched.Generation {
			continue
		}

		revisionList, err := clientset.AppsV1().ControllerRevisions(patched.Namespace).List(context.TODO(), listOptions)
		if err != nil {
			chPodName <- nil
			chError <- fmt.Errorf("failed to list controller revisions: %v", err)
			return
		}
		revision := latestControllerRevision(revisionList.Items, daemonSet)
		if revision == nil {
			continue
		}

		podList, err := clientset.CoreV1().Pods(patched.Namespace).List(context.TODO(), listOptions)
		if err != nil {
			log.Warn().Err(err).
				Str("daemonset_name", patched.Name).
				Str("namespace", patched.Namespace).
				Msg("failed to list pods")
			chPodName <- nil
			chError <- fmt.Errorf("failed to list pods")
			return
		}
		hash := revision.Labels[v1.DefaultDaemonSetUniqueLabelKey]
		if pod := podOfRevision(podList.Items, daemonSet, hash); pod != nil {
			newPodName := pod.Name
			log.Info().Str("controller-revision-hash", hash).Interface("newPodName", newPodName).Msg("Found new daemonset pod name")
			chPodName <- &newPodName
			chError <- nil
			return
		}
	}
	chPodName <- nil
	chError <- errors.New("timeout before a new daemonset pod is found")
}

// latestControllerRevision returns the controller revision of owner with the
// highest revision, which holds its current pod template, or nil if there is
// none.
func latestControllerRevision(items []v1.ControllerRevision, owner metav1.Object) *v1.ControllerRevision {
	var latest *v1.ControllerRevision
	for i := range items {
		if metav1.IsControlledBy(&items[i], owner) && (latest == nil || items[i].Revision > latest.Revision) {
			latest = &items[i]
		}
	}
	return latest
}

// podOfRevision returns a pod of owner that has the controller-revision-hash
// hash and is not being deleted, or nil if there is none.
func podOfRevision(pods []corev1.Pod, owner metav1.Object, hash string) *corev1.Pod {
	if hash == "" {
		return nil
	}
	for i := range pods {
		pod := &pods[i]
		if metav1.IsControlledBy(pod, owner) && pod.Labels[v1.DefaultDaemonSetUniqueLabelKey] == hash && pod.DeletionTimestamp == nil {
			return pod
		}
	}
	return nil
}

func getRunningPodNameForDaemonSet(daemonSet *v1.DaemonSet, clientset *kubernetes.Clientset, timeout time.Duration, chPodName chan *string, chError chan error) {
	time.Sleep(timeout)
	selector, err := metav1.LabelSelectorAsSelector(daemonSet.Spec.Selector)
	if err != nil {
		chPodName <- nil
		chError <- fmt.Errorf("invalid daemonset selector: %v", err)
		return
	}

	podList, err := clientset.CoreV1().Pods(daemonSet.Namespace).List(context.TODO(), metav1.ListOptions{
		LabelSelector: selector.String(),
		FieldSelector: "status.phase=Running",
	})
	if err != nil {
		log.Warn().Err(err).
			Str("daemonset_name", daemonSet.Name).
			Str("namespace", daemonSet.Namespace).
			Msg("failed to list pods")
		chPodName <- nil
		chError <- fmt.Errorf("failed to list pods")
		return
	}

	if len(podList.Items) == 0 {
		chPodName <- nil
		chError <- errors.New("no running daemonset pod found after timeout")
		return
	} else {
		newPodName := podList.Items[0].Name
		log.Info().Interface("newPodName", newPodName).Msg("Found running daemonset pod name")
		chPodName <- &newPodName
		chError <- nil
		return
	}
}
