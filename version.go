package shared

// Version is set at build time with
// -ldflags "-X github.com/iLert/ilert-kube-agent.Version=<version>" (see Makefile).
var Version = "dev"

// App name
const App = "ilert-kube-agent"
