package config

import (
	"strings"
	"testing"
)

func validConfig() *Config {
	cfg := GetDefaultConfig()
	cfg.Settings.APIKey = "test-key"
	return cfg
}

func TestDefaultConfigWithAPIKeyIsValid(t *testing.T) {
	if err := validConfig().validate(); err != nil {
		t.Fatalf("default config with an API key should be valid, got: %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*Config)
		wantErr string
	}{
		{"missing API key", func(c *Config) { c.Settings.APIKey = "" }, "API key is required"},
		{"missing namespace", func(c *Config) { c.Settings.Namespace = "" }, "namespace is required"},
		{"missing election ID", func(c *Config) { c.Settings.ElectionID = "" }, "election ID is required"},
		{"unknown log level", func(c *Config) { c.Settings.Log.Level = "verbose" }, "--settings.log.level"},
		{"lower-case priority", func(c *Config) { c.Alarms.Pods.Waiting.Priority = "low" }, "--alarms.pods.waiting.priority"},
		{"empty node priority", func(c *Config) { c.Alarms.Nodes.Terminate.Priority = "" }, "--alarms.nodes.terminate.priority"},
		{"pod CPU threshold above 100", func(c *Config) { c.Alarms.Pods.Resources.CPU.Threshold = 101 }, "--alarms.pods.resources.cpu.threshold"},
		{"pod restarts threshold 0", func(c *Config) { c.Alarms.Pods.Restarts.Threshold = 0 }, "--alarms.pods.restarts.threshold"},
		{"node CPU threshold 0", func(c *Config) { c.Alarms.Nodes.Resources.CPU.Threshold = 0 }, "--alarms.nodes.resources.cpu.threshold"},
		{"node memory threshold above 100", func(c *Config) { c.Alarms.Nodes.Resources.Memory.Threshold = 150 }, "--alarms.nodes.resources.memory.threshold"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.modify(cfg)
			err := cfg.validate()
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected an error containing %q, got %q", tt.wantErr, err)
			}
		})
	}
}

func TestValidateAcceptsThresholdBounds(t *testing.T) {
	cfg := validConfig()
	cfg.Alarms.Pods.Resources.CPU.Threshold = 1
	cfg.Alarms.Pods.Resources.Memory.Threshold = 100
	cfg.Alarms.Nodes.Resources.CPU.Threshold = 100
	cfg.Alarms.Nodes.Resources.Memory.Threshold = 1
	cfg.Alarms.Pods.Restarts.Threshold = 1
	if err := cfg.validate(); err != nil {
		t.Fatalf("thresholds at the bounds should be valid, got: %v", err)
	}
}
