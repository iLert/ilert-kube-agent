package watcher

import (
	"reflect"
	"testing"

	"github.com/iLert/ilert-go/v3"
	api "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/iLert/ilert-kube-agent/pkg/config"
)

func TestGetPodLinks(t *testing.T) {
	cfg := &config.Config{}
	cfg.Links.Pods = []config.ConfigLinksSetting{
		{Name: "Logs", Href: "https://logs.example.com/?ns={{pod_namespace}}&pod={{pod_name}}"},
		// Renders to an empty string and is dropped.
		{Name: "Empty", Href: "{{unknown_variable}}"},
	}
	pod := &api.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "shop"}}

	got := getPodLinks(cfg, pod)
	want := []ilert.AlertLink{{Text: "Logs", Href: "https://logs.example.com/?ns=shop&pod=web-0"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("getPodLinks() = %+v, want %+v", got, want)
	}
}

func TestGetNodeLinks(t *testing.T) {
	cfg := &config.Config{}
	cfg.Links.Nodes = []config.ConfigLinksSetting{
		{Name: "Metrics", Href: "https://grafana.example.com/d/nodes?var-node={{node_name}}"},
	}
	node := &api.Node{ObjectMeta: metav1.ObjectMeta{Name: "ip-10-0-0-1"}}

	got := getNodeLinks(cfg, node)
	want := []ilert.AlertLink{{Text: "Metrics", Href: "https://grafana.example.com/d/nodes?var-node=ip-10-0-0-1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("getNodeLinks() = %+v, want %+v", got, want)
	}
}

func TestGetLabel(t *testing.T) {
	pod := &api.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "web"}}}
	if got := getLabel(pod, "app"); got != "web" {
		t.Errorf("getLabel(app) = %q, want %q", got, "web")
	}
	if got := getLabel(pod, "stage"); got != "" {
		t.Errorf("getLabel(stage) = %q, want empty", got)
	}
}
