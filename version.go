package shared

// Version is the agent version. Builds set it from the git tag with
// -ldflags "-X github.com/iLert/ilert-kube-agent.Version=<tag>" (see Makefile);
// "dev" means the binary was built without that flag.
var Version = "dev"

// App name
const App = "ilert-kube-agent"
