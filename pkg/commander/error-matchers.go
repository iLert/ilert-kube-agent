package commander

import "regexp"

// ErrorMatchers needs no setup: --run-once looks up the workloads of pods
// without setting up the HTTP API.
var ErrorMatchers = errorMatchers{
	PodNotFound: regexp.MustCompile(`^pods "[^"]*" not found$`), // pods "web-s" not found
}

const (
	ErrorPodNotFound = "Pod not found"
)

type errorMatchers struct {
	PodNotFound *regexp.Regexp
}
