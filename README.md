<p align="center">
  <a href="https://www.ilert.com">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/iLert/ilert-kube-agent/HEAD/.github/assets/ilert-logo-dark-mode.svg">
      <img alt="ilert" src="https://raw.githubusercontent.com/iLert/ilert-kube-agent/HEAD/.github/assets/ilert-logo.svg" width="160">
    </picture>
  </a>
</p>

<h1 align="center">ilert Kubernetes agent</h1>

<p align="center">
  Alerts from your Kubernetes clusters in ilert: crashing and failing pods, restart loops, and pods and nodes running out of CPU or memory.
</p>

<p align="center">
  <a href="https://github.com/iLert/ilert-kube-agent/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/iLert/ilert-kube-agent/actions/workflows/ci.yml/badge.svg?branch=master"></a>
  <a href="https://github.com/iLert/ilert-kube-agent/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/iLert/ilert-kube-agent?sort=semver"></a>
  <a href="https://hub.docker.com/r/ilert/ilert-kube-agent"><img alt="Docker pulls" src="https://img.shields.io/docker/pulls/ilert/ilert-kube-agent"></a>
  <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#configuration">Configuration</a> ·
  <a href="https://docs.ilert.com/integrations/inbound-integrations/kubernetes">ilert docs</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

---

The ilert Kubernetes agent runs in your cluster, watches the Kubernetes API and sends alert events to an [ilert Kubernetes alert source](https://docs.ilert.com/integrations/inbound-integrations/kubernetes) when pods or nodes become unhealthy. ilert then routes the alert to the right on-call responder through your escalation policies.

```mermaid
flowchart LR
  subgraph cluster["Your Kubernetes cluster"]
    api["Kubernetes API"] --> agent["ilert Kubernetes agent"]
    metrics["metrics-server"] -.-> agent
  end
  agent -- "alert events" --> ilert["ilert"]
  ilert -- "notifies" --> oncall["On-call responder"]
```

## Features

- **Pod failures**: containers that terminate with `OOMKilled`, `Error` and similar reasons, or wait in `CrashLoopBackOff`, `ImagePullBackOff` and similar states.
- **Restart loops**: containers whose restart count reaches a threshold.
- **Resource pressure**: pods and nodes using more than a set share of their CPU or memory limit or capacity (with [metrics-server](https://github.com/kubernetes-sigs/metrics-server)). Node conditions such as `NotReady` are not checked.
- **Context in alerts**: pod or node details, labels, links you configure, for example to your dashboards, and for failing containers the last lines of the container log.
- **Noise control**: one alert per pod or node, rate-limited events, and optional resolve events for pods and nodes below their CPU and memory thresholds.
- **High availability**: run several replicas; leader election keeps one active.
- **Optional HTTP API** for ilert's AI agent to read pods and logs, delete pods, change workload resources and roll workloads back, protected by a bearer token. Off by default; see [Securing the HTTP API](#securing-the-http-api).

A pod alert in ilert looks like this:

```text
Pod shop/checkout-7d9c terminated - OOMKilled

Name: checkout-7d9c
Namespace: shop
Reason: OOMKilled
Exit code: 137
Started at: 2026-11-30 13:24:13 +0000 UTC
Finished at: 2026-11-30 13:26:27 +0000 UTC
```

## Contents

- [Requirements](#requirements)
- [Install](#install): [Helm](#helm), [Terraform](#terraform), [plain manifests](#plain-manifests),
  [upgrading from v2](#upgrading-from-v2)
- [Configuration](#configuration): [settings](#settings), [alarms](#alarms), [links](#links),
  [other variables and flags](#other-environment-variables-and-flags),
  [alert keys and rate limits](#alert-keys-and-rate-limits)
- [HTTP endpoints](#http-endpoints) and [securing the HTTP API](#securing-the-http-api)
- [Example](#example)
- [Versioning](#versioning)
- [Contributing](#contributing)
- [Support](#support)
- [License](#license)

## Requirements

- A Kubernetes cluster and permission to create a ClusterRole and ClusterRoleBinding (cluster-admin or
  equivalent).
- [metrics-server](https://github.com/kubernetes-sigs/metrics-server) (the `metrics.k8s.io` API) for the CPU and
  memory alarms. The other alarms work without it.
- An ilert alert source of type Kubernetes and its integration key (called `apiKey` below). The
  [Kubernetes integration guide](https://docs.ilert.com/integrations/inbound-integrations/kubernetes) shows how to
  create one.

The image `ilert/ilert-kube-agent` is built for `linux/amd64` and `linux/arm64` from v3.0.0 on (`linux/amd64`
only before).

## Install

Replace `v3.0.0` below with the [latest release](https://github.com/iLert/ilert-kube-agent/releases/latest).
The Helm chart and the Terraform module default to older agent versions, so set the image tag explicitly.

### Helm

```sh
helm repo add ilert https://ilert.github.io/charts/
helm repo update

helm upgrade --install ilert-kube-agent ilert/ilert-kube-agent \
  --namespace kube-system \
  --set image.tag=v3.0.0 \
  --set config.settings.apiKey="<your integration key>"
```

- Keep the release name `ilert-kube-agent`: the chart mounts its config by release name.
- The values of the published chart, version 2.0.1, are in the
  [chart repository](https://github.com/iLert/charts/tree/ilert-kube-agent-2.0.1/charts/ilert-kube-agent). With
  them, all pod and node alarms are on and resources are checked every 30 seconds.
- Change alarms in your own values, as in the [example](#example), not in a copy of the chart's `values.yaml`. In
  that file, `alarms.pods.enabled: false` is overridden by a misindented `enabled: true` further down, and the
  agent ignores the `cpu` and `memory` blocks, which are not under `resources`.
- The chart stores the integration key, and the HTTP API key if set, in plain text in the Deployment and in a
  ConfigMap.
- To enable the HTTP API for ilert's AI agent, add `--set inClusterRoutesEnabled=true` and
  `--set config.settings.httpAuthorizationKey="<key>"`. Always set the key: without one, the chart generates a new
  random key on every install and upgrade, which breaks the connection you configured in ilert.

### Terraform

```hcl
provider "kubernetes" {
  config_path    = "~/.kube/config"
  config_context = "<your cluster context>"
}

module "ilert-kube-agent" {
  source  = "iLert/ilert-kube-agent/kubernetes"
  version = "1.0.0"

  api_key = "<your integration key>"
  image   = "ilert/ilert-kube-agent:v3.0.0"

  # Optional: enables the HTTP API for ilert's AI agent.
  # http_authorization_key = "<key>"
}
```

```sh
terraform init
terraform apply
```

The module's inputs are described in its
[`variables.tf`](https://github.com/iLert/terraform-kubernetes-ilert-kube-agent/blob/v1.0.0/variables.tf). It
passes both keys to the agent as command-line arguments, which are visible in the Deployment.

### Plain manifests

The manifests in [`deployment/standard`](deployment/standard) install the agent into `kube-system` with two
replicas of `ilert/ilert-kube-agent:v3.0.0`, running as a non-root user with a read-only root file system. The
agent can read pods, logs, nodes, their metrics and replica sets, create leases in `kube-system`, and update only
its own leader election lease.

1. Store the integration key in a Secret:

   ```sh
   kubectl create secret generic ilert-kube-agent --namespace kube-system \
     --from-literal=api-key="<your integration key>"
   ```

2. Apply the manifests and check that the pods become ready:

   ```sh
   kubectl apply -f deployment/standard
   kubectl --namespace kube-system get pods -l app=ilert-kube-agent
   ```

To upgrade to a later v3 release, change the image tag in `30-deployment.yaml` and apply again. To enable the
HTTP API, see [Securing the HTTP API](#securing-the-http-api).

### Upgrading from v2

The v2 manifests run the `latest` image with `imagePullPolicy: Always`. `latest` moves to v3.0.0, so their pods
run v3.0.0 after their next restart. v3.0.0 works with the v2 manifests, but switch to the v3 manifests, which pin
the version and narrow the permissions:

1. Create the Secret as in step 1 above. The v3 manifests read the integration key from it, and their pods do not
   start without it.
2. If you use the HTTP API, add its key to the Secret and apply `deployment/standard/http-api`, as described in
   [Securing the HTTP API](#securing-the-http-api). The v3 base ClusterRole no longer allows deleting pods or
   changing workloads.
3. Apply the manifests as in step 2 above. If the key was set in the deployment other than through the applied
   file, for example with `kubectl set env`, this fails because `valueFrom` "may not be specified when `value` is
   not empty". Then delete the deployment with `kubectl -n kube-system delete deployment ilert-kube-agent` and
   apply again.
4. Delete the RoleBinding `ilert-kube-agent-psp` of the v2 manifests, which `kubectl apply` leaves in place. It
   refers to a PodSecurityPolicy ClusterRole that the manifests never created, and it is in the namespace that was
   the default when you applied them, usually `default`:

   ```sh
   kubectl get rolebindings --all-namespaces --field-selector metadata.name=ilert-kube-agent-psp
   kubectl delete rolebinding ilert-kube-agent-psp --namespace default
   ```

The Helm chart and the Terraform module set an older image tag, so `latest` does not change them; to upgrade, set
the image tag as shown above. All changes in v3.0.0 are described in
[pull request #24](https://github.com/iLert/ilert-kube-agent/pull/24).

## Configuration

The agent reads its configuration from, highest priority first:

1. the environment variables `ILERT_API_KEY`, `HTTP_AUTHORIZATION_KEY`, `NAMESPACE` and `LOG_LEVEL`,
2. command-line flags, `--<key>` (for example `--settings.checkInterval=30s`),
3. environment variables `ILERT_<KEY>`: the key in upper case with dots replaced by underscores (for example
   `ILERT_SETTINGS_CHECKINTERVAL=30s`, `ILERT_ALARMS_PODS_RESTARTS_THRESHOLD=5`),
4. a YAML config file passed with `--config=<path>`; [`config.yaml`](config.yaml) is an annotated example,
5. the defaults below.

Keys marked "config file only" have no flag, and an `ILERT_<KEY>` variable only overrides them when the config
file sets them.

### Settings

| Key | Default | Description |
| --- | --- | --- |
| `settings.apiKey` | none, required | Integration key of the ilert Kubernetes alert source. Separate several keys with commas to send every event to each alert source. Also `ILERT_API_KEY`. |
| `settings.httpAuthorizationKey` | empty | Bearer token for the [HTTP API](#http-endpoints). While empty, the API answers every request with 403. Also `HTTP_AUTHORIZATION_KEY`. |
| `settings.kubeconfig` | empty | Path to a kubeconfig. Only needed outside the cluster; inside, the pod's service account is used. |
| `settings.master` | empty | Address of the Kubernetes API server. Overrides the kubeconfig. Only needed outside the cluster. |
| `settings.insecure` | `false` | Skip TLS certificate verification of the API server. Only for a kubeconfig or `settings.master` without a CA certificate; with one, as inside the cluster, the agent exits at startup. |
| `settings.namespace` | `kube-system` | Namespace of the leader election lease. Also `NAMESPACE`; the manifests set it to the pod's namespace. |
| `settings.electionID` | `ilert-kube-agent` | Name of the leader election lease. The RBAC rules in `deployment/standard` only allow this name. |
| `settings.port` | `9092` | Port of the HTTP server (health check, metrics, API). |
| `settings.checkInterval` | `15s` | How often pod and node CPU and memory usage is checked (Go duration). |
| `settings.log.level` | `info` | `debug`, `info`, `warn`, `error` or `fatal`. Also `LOG_LEVEL`. |
| `settings.log.json` | `false` | Write JSON logs instead of plain text. |

### Alarms

Priorities are `HIGH` or `LOW`.

| Key | Default | Description |
| --- | --- | --- |
| `alarms.cluster.enabled` | `true` | Alert when the agent cannot list nodes through the API server. Only checked in `--run-once` mode, which exits with status 1 without an alert when `/healthz` fails. |
| `alarms.cluster.priority` | `HIGH` | Not used: cluster alerts are always sent with priority `HIGH`. |
| `alarms.pods.enabled` | `true` | Enable all pod alarms. |
| `alarms.pods.sendResolveEvents` | `false` | Config file only. Send resolve events for pods below their CPU and memory thresholds (see below). |
| `alarms.pods.terminate.enabled` | `true` | Alert when a container terminated with `Terminated`, `OOMKilled`, `Error`, `ContainerCannotRun`, `DeadlineExceeded` or `Evicted` (see below for the last two). |
| `alarms.pods.terminate.priority` | `HIGH` | Priority of pod terminate alerts. |
| `alarms.pods.terminate.excludedReasons` | empty | Config file only. Termination reasons from the list above that do not alert, for example `["OOMKilled"]`. |
| `alarms.pods.waiting.enabled` | `true` | Alert when a container is waiting with `CrashLoopBackOff`, `ErrImagePull`, `ImagePullBackOff`, `CreateContainerConfigError`, `InvalidImageName` or `CreateContainerError`. |
| `alarms.pods.waiting.priority` | `LOW` | Priority of pod waiting alerts. |
| `alarms.pods.restarts.enabled` | `true` | Alert when a container's restart count reaches the threshold. |
| `alarms.pods.restarts.priority` | `LOW` | Priority of pod restart alerts. |
| `alarms.pods.restarts.threshold` | `10` | Restart count that alerts (1 to 1000000). |
| `alarms.pods.resources.enabled` | `true` | Enable pod CPU and memory alarms (needs metrics-server). |
| `alarms.pods.resources.cpu.enabled` | `true` | Alert when a container's CPU usage reaches the threshold of its CPU limit. Containers without a limit are skipped. |
| `alarms.pods.resources.cpu.priority` | `LOW` | Priority of pod CPU alerts. |
| `alarms.pods.resources.cpu.threshold` | `90` | Percentage of the CPU limit (1 to 100). |
| `alarms.pods.resources.memory.enabled` | `true` | Alert when a container's memory usage reaches the threshold of its memory limit. Containers without a limit are skipped. |
| `alarms.pods.resources.memory.priority` | `LOW` | Priority of pod memory alerts. |
| `alarms.pods.resources.memory.threshold` | `90` | Percentage of the memory limit (1 to 100). |
| `alarms.nodes.enabled` | `true` | Enable all node alarms. |
| `alarms.nodes.sendResolveEvents` | `false` | Config file only. Send resolve events for nodes below their CPU and memory thresholds (see below). |
| `alarms.nodes.terminate.enabled` | `true` | Alert when a node's `status.phase` is `Terminated`. Kubernetes never sets this deprecated field, so this alarm does not fire. |
| `alarms.nodes.terminate.priority` | `HIGH` | Priority of node terminate alerts. |
| `alarms.nodes.resources.enabled` | `true` | Enable node CPU and memory alarms (needs metrics-server). |
| `alarms.nodes.resources.cpu.enabled` | `true` | Alert when a node's CPU usage reaches the threshold of its capacity. |
| `alarms.nodes.resources.cpu.priority` | `LOW` | Priority of node CPU alerts. |
| `alarms.nodes.resources.cpu.threshold` | `90` | Percentage of the node's CPU capacity (1 to 100). |
| `alarms.nodes.resources.memory.enabled` | `true` | Alert when a node's memory usage reaches the threshold of its capacity. |
| `alarms.nodes.resources.memory.priority` | `LOW` | Priority of node memory alerts. |
| `alarms.nodes.resources.memory.threshold` | `90` | Percentage of the node's memory capacity (1 to 100). |

- **Resolve events**: with `sendResolveEvents`, the agent sends a resolve event on every check for each pod
  whose containers are all below their CPU and memory thresholds, or each node below its thresholds, whether or
  not it had an alert. The [rate limits](#alert-keys-and-rate-limits) allow one per pod or node every 30 minutes.
  A pod has one alert key, so this also resolves its open terminate, waiting and restart alerts.
- **Evicted pods**: Kubernetes sets `Evicted` and `DeadlineExceeded` as the reason of the pod, not of its
  containers, which end with `Error`. So evicted pods and pods past their `activeDeadlineSeconds` alert as
  `Error`, and evicted pods cannot be excluded on their own with `excludedReasons`.

### Links

Pod and node alerts can link to your own tools, for example to their logs in your dashboards.

| Key or variable | Default | Description |
| --- | --- | --- |
| `links.pods` | empty | Config file only. Links added to pod alerts: a list of `name` and `href`. `href` is a [mustache](https://mustache.github.io/) template with `{{pod_name}}` and `{{pod_namespace}}`. |
| `links.nodes` | empty | Config file only. Links added to node alerts, as above, with `{{node_name}}`. |
| `ILERT_LINKS_PODS_<NAME>`, `ILERT_LINKS_NODES_<NAME>` | none | Add a pod or node link. The value is the `href` template; the link text is `<NAME>` with underscores as spaces, in title case (`ILERT_LINKS_PODS_POD_LOGS` becomes "Pod Logs"). Added to the links from the config file. |

### Other environment variables and flags

| Variable | Default | Description |
| --- | --- | --- |
| `KUBECONFIG` | none | Base64-encoded kubeconfig content (not a path). The agent writes it to `/tmp/kubeconfig` and uses it instead of `settings.kubeconfig`. |
| `REDIS_ENABLED` | none | `true` keeps the alert rate-limit counters in Redis instead of in memory. |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD` | `localhost`, `6379`, empty | Redis connection, used when `REDIS_ENABLED=true`. |
| `MEMORY_LIMIT_MB` | from the cgroup | Memory limit for the agent's check of its own memory use (see below). |

The agent checks its own memory use against `MEMORY_LIMIT_MB` or the cgroup's limit. From 70% of the limit, it
forces garbage collection, and from 85%, it also skips the pod and node resource checks. Without a limit from the
cgroup or this variable, the agent does not check.

Flags besides the configuration keys:

- `--config=<path>`: the YAML config file.
- `--run-once`: check the cluster, all pods and all nodes once, then exit. There is no leader election and no
  HTTP server. The exit status is 1 when the cluster check fails or an alert event could not be delivered.
- `--version` and `--help`.

### Alert keys and rate limits

- Each pod or node alert uses the pod (`<namespace>/<name>`) or node name as its alert key.
- Per alert key and API key, the agent sends at most one alert event per minute and at most one resolve event per
  30 minutes.
- An alert event lifts the resolve limit, so the next check after an alert can resolve it.

## HTTP endpoints

The agent listens on `settings.port` (default `9092`), over plain HTTP:

- `GET /api/health` returns `{"ok":true}`; the manifests use it for the startup, liveness and readiness probes.
- `GET /metrics` serves Prometheus metrics, including `ilert_alerts_created_count`, the number of alert events
  delivered to ilert.

The other endpoints form the HTTP API for ilert's AI agent:

- They need `Authorization: Bearer <settings.httpAuthorizationKey>`. They answer `403` while no key is
  configured, `401` without the header and `403` with a wrong key.
- `{name}` is a pod name, and `namespace` is required except for listing pods (`400` without it).

| Endpoint | Query parameters | Response |
| --- | --- | --- |
| `GET /api/pods` | `namespace` (optional; all namespaces without it) | Name, namespace, phase and container states of each pod. |
| `GET /api/pods/{name}` | `namespace` | The pod object. |
| `GET /api/pods/{name}/logs` | `namespace`, `limit` (lines, 10 to 500, default 100), `previous=true` (the previous container) | The last log lines, as text. Only for pods with one container: there is no container parameter, and for other pods the endpoint answers `500`. |
| `DELETE /api/pods/{name}` | `namespace`, `gracePeriodSeconds`, `propagationPolicy` (`Orphan`, `Background` or `Foreground`) | `{}` |
| `PATCH /api/workloads/{name}` | `namespace`, `waitTimeout` (seconds to wait for a new pod, 0 to 10, default 4) | `{"newPodName": ...}`: a pod with the new resources, possibly still starting (with only `replicas` changed, an existing pod), or `null` if there was none in time. |
| `PATCH /api/workloads/{name}/rollback` | `namespace`, `waitTimeout` | `{"newPodName": ...}`: a pod of the revision rolled back to, or `null` as above. |

Changing and rolling back workloads:

- `PATCH /api/workloads/{name}` changes the deployment, stateful set or daemon set that owns the pod. Its JSON body
  sets at least one of `cpuLimit`, `memoryLimit`, `cpuRequest`, `memoryRequest` (Kubernetes quantities such as
  `"500m"` or `"512Mi"`, applied to every container) and `replicas`.
- Daemon sets ignore `replicas`, and a body with only `replicas` fails for them with `500`.
- Request bodies are limited to 128 bytes (`413` above).
- The rollback endpoint returns the workload to its previous revision, the one `kubectl rollout undo` picks.
  Unlike kubectl, it also changes a paused deployment, which rolls back when it is resumed.

A `null` `newPodName` does not mean that the change failed:

- Stateful sets, daemon sets without `maxSurge`, and deployments with the `Recreate` strategy start a new pod only
  after the old one has terminated, which can take longer than `waitTimeout`.
- With the `OnDelete` update strategy, stateful sets and daemon sets replace a pod only when it is deleted.

Errors:

- Missing or malformed parameters and bodies are a `400`, and a missing pod is a `404`.
- Other failures, including values that Kubernetes rejects, such as an invalid quantity, are a `500`.
- The logs endpoint is lenient: a `limit` that is not a number from 10 to 500 means 100, and a `previous` other
  than `true` means the current container.

### Securing the HTTP API

The HTTP API is off until `settings.httpAuthorizationKey` is set. Anyone with the key can, in every namespace,
read pod specs (including environment variable values) and container logs, delete pods, change the resources and
replica count of deployments, stateful sets and daemon sets, and roll them back. Treat the key like cluster
credentials, and only enable the API if you use ilert's AI agent.

- **Key**: generate a long random key, for example with `openssl rand -hex 32`, and keep it in a Secret. With
  the plain manifests, add it to the Secret as `http-authorization-key`:

  ```sh
  kubectl --namespace kube-system patch secret ilert-kube-agent --type merge \
    -p '{"stringData":{"http-authorization-key":"<key>"}}'
  ```

  Then uncomment `HTTP_AUTHORIZATION_KEY` in `30-deployment.yaml`, and apply it together with the extra
  permissions the API needs: `kubectl apply -f deployment/standard -f deployment/standard/http-api`.
- **TLS**: ilert's AI agent connects to an HTTPS URL that you register in ilert. The agent itself serves plain
  HTTP, so expose it only through an ingress or load balancer that terminates TLS, and route only `/api/` paths so
  that `/metrics` stays internal.
- **Service**: the Terraform module creates a Service you can use for this. The plain manifests have none, and the
  Service of the Helm chart 2.0.1 reaches no pod: it targets the port name `http`, and the pod's port is named
  `http-metrics`. In those cases, point the ingress at a Service such as:

  ```yaml
  apiVersion: v1
  kind: Service
  metadata:
    name: ilert-kube-agent-api
    namespace: kube-system
  spec:
    selector:
      app: ilert-kube-agent
    ports:
      - name: http
        port: 9092
        targetPort: 9092
  ```

- **Restricting sources**: limit client IP addresses at the ingress if you can; ilert support can tell you whether
  fixed source addresses are available. Allow traffic to the agent's port only from the ingress controller, and
  from Prometheus if it scrapes the agent, with a NetworkPolicy such as the following. Traffic from the pod's own
  node, such as the kubelet's probes, is always allowed.

  ```yaml
  apiVersion: networking.k8s.io/v1
  kind: NetworkPolicy
  metadata:
    name: ilert-kube-agent
    namespace: kube-system
  spec:
    podSelector:
      matchLabels:
        app: ilert-kube-agent
    policyTypes: [Ingress]
    ingress:
      - from:
          - namespaceSelector:
              matchLabels:
                kubernetes.io/metadata.name: ingress-nginx # your ingress controller's namespace
          - namespaceSelector:
              matchLabels:
                kubernetes.io/metadata.name: monitoring # Prometheus' namespace; remove if nothing scrapes the agent
        ports:
          - port: 9092
  ```

- **Rotation**: put the new key in the Secret, restart the agent (`kubectl --namespace kube-system rollout
  restart deployment ilert-kube-agent`), which reads the key at startup, and update the key in ilert.

The Helm chart 2.0.1 and the Terraform module 1.0.0 do not grant every permission the API uses:

- With the chart, changing daemon sets and rolling back stateful sets and daemon sets fail.
- With the module, changing and rolling back any workload fails.

## Example

Helm values that enable all pod and node alarms and add a log link to pod alerts:

```yaml
# values.yaml
image:
  tag: v3.0.0

config:
  settings:
    apiKey: "<your integration key>"
  alarms:
    pods:
      enabled: true
      resources:
        enabled: true
        cpu:
          enabled: true
        memory:
          enabled: true
    nodes:
      resources:
        enabled: true
        cpu:
          enabled: true
        memory:
          enabled: true
  links:
    pods:
      - name: Logs
        href: "https://grafana.example.com/explore?namespace={{pod_namespace}}&pod={{pod_name}}"
```

```sh
helm upgrade --install ilert-kube-agent ilert/ilert-kube-agent --namespace kube-system -f values.yaml
```

The same settings work without Helm as a config file: put the contents of the `config` block (`settings`,
`alarms`, `links`) in a file and start the agent with `--config=<file>`.

## Versioning

Releases follow [semantic versioning](https://semver.org/). Each release is a `vMAJOR.MINOR.PATCH` git tag with
release notes on the [releases page](https://github.com/iLert/ilert-kube-agent/releases). Images are on
[Docker Hub](https://hub.docker.com/r/ilert/ilert-kube-agent) as `ilert/ilert-kube-agent`, tagged with:

- the release tag, for example `v3.0.0`,
- the full commit SHA,
- `latest`, for the highest version that is not a pre-release, so a fix released for an older version does not
  move `latest`.

Pin a release tag rather than `latest`, or pin the digest as well:
`ilert/ilert-kube-agent:v3.0.0@sha256:<digest>`. Images from v3.0.0 on carry SLSA provenance and an SBOM; view
them with `docker buildx imagetools inspect ilert/ilert-kube-agent:v3.0.0 --format '{{ json .Provenance }}'`
(or `.SBOM`).

## Contributing

Bug reports, feature requests and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for how to build and test the agent, and the [Code of Conduct](CODE_OF_CONDUCT.md).

## Support

- **Bugs and feature requests**: [GitHub issues](https://github.com/iLert/ilert-kube-agent/issues/new/choose).
- **ilert customers**: [support@ilert.com](mailto:support@ilert.com), see [contact options](https://docs.ilert.com/knowledge-base/contact).
- **Security vulnerabilities**: please report them privately, as described in [SECURITY.md](SECURITY.md).

## License

Licensed under the [Apache License, Version 2.0](LICENSE).
