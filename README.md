# workload-endpoint-controller

`workload-endpoint-controller` reconciles per-instance OpenShift Routes and
Services for `StatefulSet` and `DaemonSet` workloads from
`InstanceEndpointSet` custom resources.

## Core behavior

- Generates one external host per managed index: `<index>.<baseHost>`
- Supports strategies:
  - `StaticCount`
  - `FollowNodes` (DaemonSet only)
- Cleans up stale generated resources when desired index set shrinks
- Labels every generated object with:
  - `app.kubernetes.io/managed-by=workload-endpoint-controller`
  - `workload.rezzell.com/instance-endpoint-set=<name>`

## Quickstart

```bash
make manifests
make fmt
make test
make build
make install-bundle
```

`dist/install.yaml` is the bundle consumed by GitOps repos.

For operator, OLM, and Helm release workflows, see [RELEASING.md](/Users/russell/src/workload-endpoint-controller/RELEASING.md).
