package commander

import "regexp"

// Set here and not in the HTTP API setup: --run-once uses it without the HTTP API.
var ErrorMatchers = errorMatchers{
	PodNotFound: regexp.MustCompile(`^pods "[^"]*" not found$`),
}

const (
	ErrorPodNotFound = "Pod not found"
)

type errorMatchers struct {
	PodNotFound *regexp.Regexp
}
