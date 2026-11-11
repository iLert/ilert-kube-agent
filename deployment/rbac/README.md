# Choosing the agent's permissions

ilert can call the agent's write tools (delete a pod, change CPU or memory, scale, roll back) only when its Kubernetes
role allows them. Kubernetes enforces the role, so it holds whatever the caller sends.

| Variant | File | Reads | Writes |
|---|---|---|---|
| Full (default) | `deployment/standard/20-role.yaml` | cluster-wide | cluster-wide: delete pods, patch/update Deployments and StatefulSets |
| Read-only | `deployment/rbac/read-only/20-role.yaml` | cluster-wide | none |
| Namespaced | `deployment/rbac/namespaced/20-role.yaml` | cluster-wide | only in the namespaces you list |

Each variant replaces `deployment/standard/20-role.yaml`; the service account and the deployment stay the same:

```sh
kubectl apply -f deployment/standard/10-service-account.yaml \
              -f deployment/rbac/read-only/20-role.yaml \
              -f deployment/standard/30-deployment.yaml
```

All variants name their ClusterRole `ilert-kube-agent`, so applying another variant's file switches an installed
agent. When you move away from the namespaced variant, delete its Roles and RoleBindings
(`ilert-kube-agent-write`) too; applying another file does not remove them.

## Read-only

Pods, nodes, pod logs and metrics: everything the alarms and the read tools (`list_pods`, `describe_pod`,
`fetch_pod_logs`, `fetch_previous_pod_logs`) use. A write tool fails with 403 Forbidden. The agent still writes its own leader-election lease.

## Namespaced

The read-only ClusterRole, plus a Role and RoleBinding named `ilert-kube-agent-write` that grant the write tools in one
namespace. Copy both once per namespace the agent may change and set `namespace` in each copy; the file ships with
`my-app` as a placeholder. A write tool called for a pod in any other namespace fails with 403 Forbidden.

The Role grants what the write tools call:

| Tool | Needs |
|---|---|
| `delete_pod` | `delete` pods |
| every workload tool, to find the pod's workload | `get`, `list` replicasets |
| `patch_cpu_workload_by_pod`, `patch_memory_workload_by_pod`, `scale_workload_by_pod`, `rollback_workload_by_pod` | `get`, `patch` deployments, statefulsets, daemonsets |
| `rollback_workload_by_pod` on a StatefulSet or DaemonSet | `list` controllerrevisions |

## Known gaps

- The full default role does not grant daemonsets or controllerrevisions, so with it, DaemonSet changes and
  StatefulSet or DaemonSet rollbacks fail with 403 Forbidden. The namespaced Role grants them.
- The Helm chart and the Terraform module do not offer these variants yet; with them, apply a variant's file over the
  role they create.
- The variants leave out the default role's `ilert-kube-agent-psp` RoleBinding: PodSecurityPolicy was removed in
  Kubernetes 1.25.
