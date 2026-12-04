# Contributing to the ilert Kubernetes agent

Thank you for helping improve the ilert Kubernetes agent. This guide explains how to report problems, propose changes and get a pull request merged.

Everyone taking part is expected to follow our [Code of Conduct](CODE_OF_CONDUCT.md).

## Questions and support

For questions about your ilert account or the ilert platform, contact [ilert support](https://docs.ilert.com/knowledge-base/contact). GitHub issues are for bugs and feature requests in this repository.

## Reporting bugs and requesting features

[Open an issue](https://github.com/iLert/ilert-kube-agent/issues/new/choose) and pick the bug report or feature request template. A good bug report names the agent version, the Kubernetes version and distribution, how you installed the agent, and includes the agent logs with keys removed.

Do not report security vulnerabilities in issues. Follow the [security policy](SECURITY.md) instead.

## Development

### Prerequisites

- Go 1.27 or later
- [golangci-lint](https://golangci-lint.run/docs/welcome/install/) v2 (CI uses v2.15.0)
- Docker, to build the image
- Optional: a test cluster, for example [kind](https://kind.sigs.k8s.io) or [k3d](https://k3d.io), with [metrics-server](https://github.com/kubernetes-sigs/metrics-server)

### Build, test and lint

These are the checks CI runs on every pull request:

```sh
make build-local   # build bin/ilert-kube-agent
make test          # unit tests with the race detector
make lint          # golangci-lint
make vulncheck     # govulncheck
docker build .     # container image
```

### Run the agent locally

The agent can run outside the cluster with a kubeconfig. Use an alert source in a test ilert account: the agent sends real alert events.

```sh
env -u KUBECONFIG ILERT_API_KEY=<integration key> \
  go run ./cmd --settings.kubeconfig="$HOME/.kube/config" --settings.log.level=debug
```

The agent reads a `KUBECONFIG` environment variable as base64-encoded kubeconfig content, not as a path, so unset it (as above) and pass the path with `--settings.kubeconfig`.

### Project layout

| Path | Contents |
| --- | --- |
| `cmd/` | Entry point, command-line flags and their defaults |
| `pkg/watcher/` | Pod and node watchers, the alarm logic |
| `pkg/alert/` | Sending events to ilert, with rate limiting |
| `pkg/commander/` | The authenticated HTTP API |
| `pkg/config/` | Configuration loading and validation |
| `deployment/` | Plain Kubernetes manifests |

## Pull requests

1. Fork the repository and create a branch from `master`.
2. Keep each pull request to one topic. Add or update tests for behavior changes, and update the README when configuration or behavior changes.
3. Write commit subjects in the imperative mood with a [Conventional Commits](https://www.conventionalcommits.org) type, for example `fix: validate node thresholds`.
4. Make sure `make test` and `make lint` pass, then open the pull request and fill in the template.

A maintainer reviews every pull request and merges it only after CI has passed.

## Releases

Maintainers release by pushing a `vX.Y.Z` tag on `master`, one tag per push (GitHub starts no workflow for tags when more than three are pushed at once). The release workflow runs CI, publishes the multi-arch image `ilert/ilert-kube-agent` to Docker Hub with provenance and an SBOM, and creates the GitHub release with notes generated from the merged pull requests. Releases publish one at a time. The `latest` image tag and GitHub's latest release go to a release only if its tag is the highest `vX.Y.Z` tag right before it publishes. A tag counts whether or not its release succeeded: delete the tag of a release that failed and will not be retried, or lower releases after it do not get `latest`. To stop a release, cancel its run before you delete the tag: a run whose tag was deleted still publishes.

If a release fails after its image was published, for example while creating the GitHub release, use **Re-run failed jobs**: the image job does not run again. A re-run of the image job stops at its check if the version is already on Docker Hub, for example after the job failed once the image was pushed. Then add any missing image tag (the version, the commit SHA and, for the highest release, `latest`) with `docker buildx imagetools create --tag ilert/ilert-kube-agent:<missing tag> ilert/ilert-kube-agent:<version>`, and create the GitHub release by hand with `gh release create <version> --verify-tag --generate-notes --title <version>`, adding `--latest=false` unless it is the highest release, and `--prerelease` for a pre-release. Do the same when the run is too old to re-run: GitHub allows re-runs for 30 days after the run.

## License

Contributions are licensed under the project's license, the [Apache License 2.0](LICENSE).
