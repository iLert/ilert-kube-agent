# ilert-kube-agent

[![Build Status](https://github.com/iLert/ilert-kube-agent/workflows/docker-release/badge.svg)](https://github.com/iLert/ilert-kube-agent/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/iLert/ilert-kube-agent)](https://goreportcard.com/report/github.com/iLert/ilert-kube-agent) [![GoDoc](https://godoc.org/github.com/iLert/ilert-kube-agent?status.svg)](https://godoc.org/github.com/iLert/ilert-kube-agent)
[![Docker Pulls](https://img.shields.io/docker/pulls/ilert/ilert-kube-agent.svg?maxAge=604800)](https://hub.docker.com/r/ilert/ilert-kube-agent)

ilert-kube-agent is a service that listens to the Kubernetes API
server and generates alerts about the health state of the pods and the nodes.

<sub>Node alert example:</sup>
![Node alert example](img/slack_node_cpu_alert.png)

<sub>Pod alert example:</sup>
![Pod alert example](img/slack_pod_cpu_alert.png)

## Configuration

### API Key Configuration

The iLert kube agent requires an API key to send alerts to iLert. You can configure a single API key or multiple API keys separated by commas.

**Single API Key:**
```yaml
settings:
  apiKey: "your-single-api-key-here"
```

**Multiple API Keys:**
```yaml
settings:
  apiKey: "api-key-1,api-key-2,api-key-3"
```

When multiple API keys are provided, the agent will send alerts to all configured iLert alert sources. This is useful for:
- Sending alerts to multiple teams or environments
- Redundancy and failover scenarios
- Different alert routing based on API key configuration

**Environment Variable:**
You can also set the API key using the `ILERT_API_KEY` environment variable:
```bash
export ILERT_API_KEY="api-key-1,api-key-2,api-key-3"
```

## Usage

Simply build and run ilert-kube-agent to get Kubernetes cluster alarms.
| Flag | Description |
| ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--alarms.cluster.enabled` | Enables cluster alarms. Triggers an alarm if any cluster problem occurred e.g. API server not available [Default: true] |
| `--alarms.pods.terminate.enabled` | Enables terminate pod alarms. Triggers an alarm if any pod terminated e.g. Terminated, OOMKilled, Error, ContainerCannotRun, DeadlineExceeded, Evicted [Default: true] |
| `--alarms.pods.waiting.enabled` | Enables waiting pod alarms. Triggers an alarm if any pod in waiting status e.g. CrashLoopBackOff, ErrImagePull, ImagePullBackOff, CreateContainerConfigError, InvalidImageName, CreateContainerError [Default: true] |
| `--alarms.pods.restarts.enabled` | Enables restarts pod alarms. Triggers an alarm if any pod restarts count reached threshold [Default: true] |
| `--alarms.pods.resources.cpu.enabled` | Enables pod CPU resource alarms. Triggers an alarm if any pod reaches CPU limit [Default: true] |
| `--alarms.pods.resources.memory.enabled` | Enables pod CPU resource alarms. Triggers an alarm if any pod reaches memory limit [Default: true] |
| `--alarms.nodes.terminate.enabled` | Enables terminate node alarms. Triggers an alarm if any node terminated. [Default: true] |
| `--alarms.nodes.resources.cpu.enabled` | Enables node CPU resource alarms. Triggers an alarm if any node reaches CPU limit [Default: true] |
| `--alarms.nodes.resources.memory.enabled` | Enables node CPU resource alarms. Triggers an alarm if any node reaches memory limit [Default: true] |

## Deployment

**Note:** Google Kubernetes Engine (GKE) Users - GKE has strict role permissions that will prevent the kube-state-metrics roles and role bindings from being created. To work around this, you can give your GCP identity the cluster-admin role by running the following one-liner:

```sh
kubectl create clusterrolebinding cluster-admin-binding --clusterrole=cluster-admin --user=$(gcloud info --format='value(config.account)')
```

### Helm Deployment (recommended)

```sh
helm repo add ilert https://ilert.github.io/charts/
helm repo update

helm upgrade --install --namespace kube-systems \
    ilert-kube-agent ilert/ilert-kube-agent \
    --set config.settings.apiKey="<YOUR KEY HERE>" \
    --set inClusterRoutesEnabled=true \
    --set config.settings.httpAuthorizationKey="<HTTP AUTHORIZATION HERE>"
```

**Note:** In-cluster HTTP routes are only functional when both `inClusterRoutesEnabled` is `true` and `config.settings.httpAuthorizationKey` is set. If `config.settings.httpAuthorizationKey` is not given, a random alphanumeric string with 64 characters will be generated.

**Multiple API Keys:** To use multiple API keys, separate them with commas:
```sh
helm upgrade --install --namespace kube-systems \
    ilert-kube-agent ilert/ilert-kube-agent \
    --set config.settings.apiKey="key1,key2,key3" \
    --set inClusterRoutesEnabled=true \
    --set config.settings.httpAuthorizationKey="<HTTP AUTHORIZATION HERE>"
```

### Terraform Deployment (recommended)

- Define module:

```hcl
module "ilert-kube-agent" {
  source  = "iLert/ilert-kube-agent/kubernetes"
  replicas = 2
  api_key = "<YOUR KEY HERE>"
  http_authorization_key = "<HTTP AUTHORIZATION HERE>"
}
```

**Multiple API Keys:** To use multiple API keys, separate them with commas:
```hcl
module "ilert-kube-agent" {
  source  = "iLert/ilert-kube-agent/kubernetes"
  replicas = 2
  api_key = "key1,key2,key3"
  http_authorization_key = "<HTTP AUTHORIZATION HERE>"
}
```

- Apply changes

```sh
terraform init
terraform apply
```

**Note:** In-cluster HTTP routes are only functional when the `http_authorization_key` is set.


### Lambda Deployment

Follow [this guide](deployment/lambda/README.md) please.

### Raw YAML Deployment

To deploy this project, you can simply run `kubectl apply -f deployment/standard` and a
Kubernetes service and deployment will be created.

### Permissions

The default role lets ilert's write tools delete pods and patch Deployments and StatefulSets in every namespace.
Two variants restrict that, and Kubernetes enforces them:

- **Read-only** (`deployment/rbac/read-only/20-role.yaml`): alarms and read tools only; every write tool is refused.
- **Namespaced** (`deployment/rbac/namespaced/20-role.yaml`): reads everywhere, writes only in the namespaces you
  list.

See [deployment/rbac/README.md](deployment/rbac/README.md) for how to apply them and what each write tool needs.

## Getting help

We are happy to respond to [GitHub issues][issues] as well.

[issues]: https://github.com/iLert/ilert-kube-agent/issues/new

<br>

#### License

<sup>
Licensed under <a href="LICENSE">Apache License, Version
2.0</a>
</sup>

<br>

<sub>
Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in ilert-kube-agent by you, as defined in the Apache-2.0 license, shall be dual licensed as above, without any additional terms or conditions.
</sub>
