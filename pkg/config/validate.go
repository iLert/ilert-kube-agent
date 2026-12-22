package config

import (
	"errors"
	"fmt"

	"github.com/rs/zerolog/log"
)

// Validate analyze config values and throws an error if some problem found
func (cfg *Config) Validate() {
	if err := cfg.validate(); err != nil {
		log.Fatal().Msg(err.Error())
	}
}

func (cfg *Config) validate() error {
	if cfg.Settings.ElectionID == "" {
		return errors.New("election ID is required")
	}

	if cfg.Settings.Namespace == "" {
		return errors.New("namespace is required: use the --settings.namespace flag or the NAMESPACE env var")
	}

	if cfg.Settings.APIKey == "" {
		return errors.New("ilert API key is required: use the --settings.apiKey flag or the ILERT_API_KEY env var")
	}

	switch cfg.Settings.Log.Level {
	case "debug", "info", "warn", "error", "fatal":
	default:
		return fmt.Errorf("invalid --settings.log.level value %q (debug, info, warn, error, fatal)", cfg.Settings.Log.Level)
	}

	priorities := []struct {
		value string
		flag  string
	}{
		{cfg.Alarms.Pods.Terminate.Priority, "--alarms.pods.terminate.priority"},
		{cfg.Alarms.Pods.Waiting.Priority, "--alarms.pods.waiting.priority"},
		{cfg.Alarms.Pods.Restarts.Priority, "--alarms.pods.restarts.priority"},
		{cfg.Alarms.Pods.Resources.CPU.Priority, "--alarms.pods.resources.cpu.priority"},
		{cfg.Alarms.Pods.Resources.Memory.Priority, "--alarms.pods.resources.memory.priority"},
		{cfg.Alarms.Nodes.Terminate.Priority, "--alarms.nodes.terminate.priority"},
		{cfg.Alarms.Nodes.Resources.CPU.Priority, "--alarms.nodes.resources.cpu.priority"},
		{cfg.Alarms.Nodes.Resources.Memory.Priority, "--alarms.nodes.resources.memory.priority"},
	}
	for _, p := range priorities {
		if err := checkPriority(p.value, p.flag); err != nil {
			return err
		}
	}

	thresholds := []struct {
		value    int32
		min, max int32
		flag     string
	}{
		{cfg.Alarms.Pods.Resources.CPU.Threshold, 1, 100, "--alarms.pods.resources.cpu.threshold"},
		{cfg.Alarms.Pods.Resources.Memory.Threshold, 1, 100, "--alarms.pods.resources.memory.threshold"},
		{cfg.Alarms.Pods.Restarts.Threshold, 1, 1000000, "--alarms.pods.restarts.threshold"},
		{cfg.Alarms.Nodes.Resources.CPU.Threshold, 1, 100, "--alarms.nodes.resources.cpu.threshold"},
		{cfg.Alarms.Nodes.Resources.Memory.Threshold, 1, 100, "--alarms.nodes.resources.memory.threshold"},
	}
	for _, t := range thresholds {
		if err := checkThreshold(t.value, t.min, t.max, t.flag); err != nil {
			return err
		}
	}

	return nil
}

func checkPriority(priority string, flag string) error {
	if priority != "HIGH" && priority != "LOW" {
		return fmt.Errorf("invalid %s value %q (HIGH or LOW)", flag, priority)
	}
	return nil
}

func checkThreshold(threshold int32, min int32, max int32, flag string) error {
	if threshold < min || threshold > max {
		return fmt.Errorf("invalid %s value %d (min=%d max=%d)", flag, threshold, min, max)
	}
	return nil
}
