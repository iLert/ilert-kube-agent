package memory

import "testing"

// Without a memory limit, as with the Helm chart's defaults, the monitor must
// not report pressure: under critical pressure the pod and node resource
// checks are skipped.
func TestMonitorWithoutLimit(t *testing.T) {
	m := NewMonitor(0)
	if m.enabled {
		t.Error("a monitor without a limit is enabled")
	}
	m.checkMemory()
	if m.IsUnderPressure() {
		t.Errorf("a monitor without a limit reports pressure level %q", m.GetPressureLevel())
	}
}

func TestMonitorWithLimit(t *testing.T) {
	m := NewMonitor(1) // 1 MB, less than any Go program uses
	m.checkMemory()
	if !m.IsUnderPressure() || m.GetPressureLevel() != "emergency" {
		t.Errorf("got pressure level %q, want emergency", m.GetPressureLevel())
	}
}
