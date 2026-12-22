package config

import (
	"reflect"
	"testing"
)

func TestLinksFromEnv(t *testing.T) {
	environ := []string{
		"PATH=/usr/bin",
		"ILERT_LINKS_PODS_METRICS=https://grafana.example.com/d/pods?var-pod={{pod_name}}",
		"ILERT_LINKS_PODS_LOG_SEARCH=https://logs.example.com/?q=a=b",
		"ILERT_LINKS_NODES_NODE_DASHBOARD=https://grafana.example.com/d/nodes?var-node={{node_name}}",
		"ILERT_API_KEY=not-a-link",
	}

	pods, nodes := linksFromEnv(environ)

	wantPods := []ConfigLinksSetting{
		{Name: "Metrics", Href: "https://grafana.example.com/d/pods?var-pod={{pod_name}}"},
		// Only the first "=" separates the name from the value.
		{Name: "Log Search", Href: "https://logs.example.com/?q=a=b"},
	}
	wantNodes := []ConfigLinksSetting{
		{Name: "Node Dashboard", Href: "https://grafana.example.com/d/nodes?var-node={{node_name}}"},
	}
	if !reflect.DeepEqual(pods, wantPods) {
		t.Errorf("pod links = %+v, want %+v", pods, wantPods)
	}
	if !reflect.DeepEqual(nodes, wantNodes) {
		t.Errorf("node links = %+v, want %+v", nodes, wantNodes)
	}
}

func TestLinksFromEnvWithoutLinks(t *testing.T) {
	pods, nodes := linksFromEnv([]string{"HOME=/root", "ILERT_LINKS=x"})
	if len(pods) != 0 || len(nodes) != 0 {
		t.Fatalf("expected no links, got pods=%+v nodes=%+v", pods, nodes)
	}
}
