package watcher

import (
	"context"

	"github.com/rs/zerolog/log"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"

	"github.com/iLert/ilert-kube-agent/pkg/alert"
	"github.com/iLert/ilert-kube-agent/pkg/config"
	"github.com/iLert/ilert-kube-agent/pkg/logger"
	"github.com/iLert/ilert-kube-agent/pkg/memory"
)

var sharedFactory informers.SharedInformerFactory

// These are the valid reason for the container waiting
const (
	CrashLoopBackOff           = "CrashLoopBackOff"
	ErrImagePull               = "ErrImagePull"
	ImagePullBackOff           = "ImagePullBackOff"
	CreateContainerConfigError = "CreateContainerConfigError"
	InvalidImageName           = "InvalidImageName"
	CreateContainerError       = "CreateContainerError"
)

var containerWaitingReasons = []string{CrashLoopBackOff, ErrImagePull, ImagePullBackOff, CreateContainerConfigError, InvalidImageName, CreateContainerError}

// These are the valid reason for the container terminated
const (
	Terminated         = "Terminated"
	OOMKilled          = "OOMKilled"
	Error              = "Error"
	ContainerCannotRun = "ContainerCannotRun"
	DeadlineExceeded   = "DeadlineExceeded"
	Evicted            = "Evicted"
)

var containerTerminatedReasons = []string{Terminated, OOMKilled, Error, ContainerCannotRun, DeadlineExceeded, Evicted}

// Start starts watcher
func Start(cfg *config.Config) {
	log.Info().Msg("Start watcher")

	if cfg.Alarms.Pods.Enabled {
		memory.SafeGo("pod-informer", func() {
			startPodInformer(cfg)
		})
		memory.SafeGo("pod-checker", func() {
			startPodChecker(cfg)
		})
	}
	if cfg.Alarms.Nodes.Enabled {
		memory.SafeGo("node-informer", func() {
			startNodeInformer(cfg)
		})
		memory.SafeGo("node-checker", func() {
			startNodeChecker(cfg)
		})
	}
}

// Stop Stops watcher
func Stop() {
	log.Info().Msg("Stop watcher")

	stopPodInformer()
	stopPodMetricsChecker()
	stopNodeInformer()
	stopNodeMetricsChecker()

	if sharedFactory != nil {
		log.Info().Msg("Stopping shared informer factory")
		sharedFactory = nil
	}
}

// RunOnce checks the cluster, all pods and all nodes once, e.g. from a CronJob
func RunOnce(cfg *config.Config) {
	log.Info().Msg("Run watcher once")

	cfg.Validate()
	logger.Init(cfg.Settings.Log)

	err := analyzeClusterStatus(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to check cluster status")
		return
	}

	if cfg.Alarms.Pods.Enabled {
		pods, err := cfg.KubeClient.CoreV1().Pods(metav1.NamespaceAll).List(context.TODO(), metav1.ListOptions{})
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to get nodes from apiserver")
		}

		for _, pod := range pods.Items {
			analyzePodStatus(&pod, cfg)
			_ = analyzePodResources(&pod, cfg) // logs its own errors
		}
	}
	if cfg.Alarms.Nodes.Enabled {
		nodes, err := cfg.KubeClient.CoreV1().Nodes().List(context.TODO(), metav1.ListOptions{})
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to get nodes from apiserver")
		}

		log.Debug().Msg("Running nodes resource check")
		for _, node := range nodes.Items {
			analyzeNodeStatus(&node, cfg)
			_ = analyzeNodeResources(&node, cfg) // logs its own errors
		}
	}

	// Exit non-zero when an alert could not be delivered, so a CronJob or
	// script running the agent once sees the failure.
	if failed := alert.FailedDeliveries(); failed > 0 {
		log.Fatal().Int64("failed_deliveries", failed).Msg("Watcher finished, but some alert events could not be delivered")
	}

	log.Info().Msg("Watcher finished")
}
