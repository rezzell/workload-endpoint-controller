# workload-endpoint-controller Release Scaffold Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add release wiring for operator image, OLM artifacts, and Helm chart publishing so this repo can be released like `certificate-job-operator`.

**Architecture:** Keep the controller source of truth in the existing kustomize overlays, then layer release packaging on top: operator image publishing from `Dockerfile`, OLM bundle/catalog generation from `config/manifests` plus bundle/catalog image manifests, and Helm packaging from a dedicated chart directory. Each release path gets its own workflow and path guard so tags and manual dispatches can publish independently.

**Tech Stack:** Go, kustomize, GitHub Actions, operator-sdk/controller-gen conventions, Helm, OCI registry publishing.

---

### Task 1: Add release metadata and docs

**Files:**
- Create: `PROJECT`
- Create: `RELEASING.md`
- Modify: `README.md`

- [ ] **Step 1: Add the project metadata file**

Create a `PROJECT` file that matches kubebuilder/operator-sdk conventions for this repo:

```yaml
domain: rezzell.com
layout:
- go.kubebuilder.io/v4
plugins:
  manifests.sdk.operatorframework.io/v2: {}
  scorecard.sdk.operatorframework.io/v2: {}
projectName: workload-endpoint-controller
repo: github.com/russell/workload-endpoint-controller
resources:
- api:
    crdVersion: v1
    namespaced: true
  controller: true
  domain: rezzell.com
  group: workload
  kind: InstanceEndpointSet
  path: github.com/russell/workload-endpoint-controller/api/v1alpha1
  version: v1alpha1
version: "3"
```

- [ ] **Step 2: Add a release guide**

Write `RELEASING.md` with:

- tag prefixes `operator-vX.Y.Z`, `olm-vX.Y.Z`, and `helm-vX.Y.Z`
- manual dispatch inputs for each workflow
- path guards and `force_release=true`
- one dry-run example per release path
- the repo-specific note that the operator image builds from `main.go`

- [ ] **Step 3: Update the README release note**

Add a short release section to `README.md` that points to `RELEASING.md` and states that `dist/install.yaml` is for GitOps installs, not the full release path.

- [ ] **Step 4: Verify the docs mention the new paths**

Run:

```bash
rg -n "release|olm|helm|operator-v|olm-v|helm-v|RELEASING" README.md RELEASING.md PROJECT
```

Expected: the new release docs and tag conventions are mentioned exactly once each.

### Task 2: Add OLM packaging inputs

**Files:**
- Create: `config/manifests/kustomization.yaml`
- Create: `config/manifests/bases/workload-endpoint-controller.clusterserviceversion.yaml`
- Create: `bundle.Dockerfile`
- Create: `catalog.Dockerfile`
- Create: `bundle/metadata/annotations.yaml`
- Create: `bundle/tests/scorecard/config.yaml`
- Create: `bundle/manifests/`
- Create: `catalog/`
- Modify: `Makefile`

- [ ] **Step 1: Add the manifests kustomization**

Create `config/manifests/kustomization.yaml` to compose the CSV base from `config/manifests/bases`.

- [ ] **Step 2: Add the CSV base**

Create `config/manifests/bases/workload-endpoint-controller.clusterserviceversion.yaml` with the same shape as the sibling repo’s CSV, but rename:

- package name to `workload-endpoint-controller`
- deployment/image references to `quay.io/rezzell/workload-endpoint-controller`
- namespace to `workload-endpoint-controller`
- CRD and RBAC references to `workload.rezzell.com_instanceendpointsets`

- [ ] **Step 3: Add bundle and catalog Dockerfiles**

Create:

```dockerfile
# bundle.Dockerfile
FROM scratch
LABEL operators.operatorframework.io.bundle.mediatype.v1=registry+v1
LABEL operators.operatorframework.io.bundle.manifests.v1=manifests/
LABEL operators.operatorframework.io.bundle.metadata.v1=metadata/
LABEL operators.operatorframework.io.bundle.package.v1=workload-endpoint-controller
LABEL operators.operatorframework.io.bundle.channels.v1=alpha,stable
LABEL operators.operatorframework.io.bundle.channel.default.v1=alpha
LABEL operators.operatorframework.io.metrics.builder=operator-sdk-v1.42.2
LABEL operators.operatorframework.io.metrics.mediatype.v1=metrics+v1
LABEL operators.operatorframework.io.metrics.project_layout=go.kubebuilder.io/v4
LABEL operators.operatorframework.io.test.mediatype.v1=scorecard+v1
LABEL operators.operatorframework.io.test.config.v1=tests/scorecard/
COPY bundle/manifests /manifests/
COPY bundle/metadata /metadata/
COPY bundle/tests/scorecard /tests/scorecard/
USER 65532:65532
```

```dockerfile
# catalog.Dockerfile
FROM quay.io/operator-framework/opm:v1.55.0
COPY catalog /configs
EXPOSE 50051
USER 65532:65532
ENTRYPOINT ["/bin/opm", "serve", "/configs", "--cache-dir=/tmp/cache"]
```

- [ ] **Step 4: Add bundle metadata and scorecard config**

Add `bundle/metadata/annotations.yaml` and `bundle/tests/scorecard/config.yaml` using the sibling repo as the template, but update names and package references for this repo.

- [ ] **Step 5: Extend the Makefile for OLM**

Add release targets for:

- `bundle`
- `bundle-build`
- `bundle-push`
- `catalog-validate`
- `catalog-build`
- `catalog-push`

Use `IMG ?= quay.io/rezzell/workload-endpoint-controller:latest` as the image input and `IMAGE_TAG_BASE ?= rezzell.com/workload-endpoint-controller` for bundle/catalog naming.

- [ ] **Step 6: Validate generated paths**

Run:

```bash
make manifests
make bundle VERSION=0.1.0 IMG=quay.io/rezzell/workload-endpoint-controller:v0.1.0 IMAGE_TAG_BASE=ghcr.io/russell/workload-endpoint-controller
make catalog-validate VERSION=0.1.0 IMAGE_TAG_BASE=ghcr.io/russell/workload-endpoint-controller
```

Expected: bundle and catalog generation succeed and produce `bundle/` and `catalog/` content.

### Task 3: Add Helm chart packaging

**Files:**
- Create: `charts/workload-endpoint-controller/Chart.yaml`
- Create: `charts/workload-endpoint-controller/values.yaml`
- Create: `charts/workload-endpoint-controller/templates/_helpers.tpl`
- Create: `charts/workload-endpoint-controller/templates/deployment.yaml`
- Create: `charts/workload-endpoint-controller/templates/serviceaccount.yaml`
- Create: `charts/workload-endpoint-controller/templates/rbac.yaml`
- Create: `charts/workload-endpoint-controller/templates/NOTES.txt`
- Create: `charts/workload-endpoint-controller/crds/workload.rezzell.com_instanceendpointsets.yaml`
- Modify: `Makefile`

- [ ] **Step 1: Create the chart metadata**

Add `Chart.yaml` with:

- `name: workload-endpoint-controller`
- `type: application`
- `version: 0.1.0`
- `appVersion: 0.1.0`

- [ ] **Step 2: Create the chart templates**

Create deployment, service account, RBAC, and notes templates by mirroring the sibling chart, but point the deployment at `quay.io/rezzell/workload-endpoint-controller` and the controller name at `workload-endpoint-controller`.

- [ ] **Step 3: Add the CRD to the chart**

Copy `config/crd/bases/workload.rezzell.com_instanceendpointsets.yaml` into `charts/workload-endpoint-controller/crds/`.

- [ ] **Step 4: Add Helm release targets**

Extend `Makefile` with:

- `helm-lint`
- `helm-package`
- `helm-push`

These should default to `charts/workload-endpoint-controller` and an OCI repository under `ghcr.io/<owner>/charts`.

- [ ] **Step 5: Validate the chart**

Run:

```bash
helm lint charts/workload-endpoint-controller
helm package charts/workload-endpoint-controller --destination /tmp
```

Expected: lint passes and the package command emits a `.tgz`.

### Task 4: Add release workflows

**Files:**
- Create: `.github/workflows/release-operator.yml`
- Create: `.github/workflows/release-olm.yml`
- Create: `.github/workflows/release-helm.yml`

- [ ] **Step 1: Add the operator workflow**

Create a workflow triggered by `operator-v*` tags and manual dispatch. It should:

- use `main.go` as the build entrypoint
- detect changes in `Dockerfile`, `main.go`, `api/**`, `internal/**`, `config/**`, `Makefile`, and `PROJECT`
- build/push/sign the operator image to `ghcr.io/<owner>/workload-endpoint-controller:vX.Y.Z`

- [ ] **Step 2: Add the OLM workflow**

Create a workflow triggered by `olm-v*` tags and manual dispatch. It should:

- detect changes in `bundle/**`, `catalog/**`, `config/manifests/**`, `config/manager/**`, `config/rbac/**`, `config/default/**`, `config/crd/**`, `PROJECT`, and `Makefile`
- run `make bundle` and `make catalog-validate`
- build/push/sign bundle and catalog images

- [ ] **Step 3: Add the Helm workflow**

Create a workflow triggered by `helm-v*` tags and manual dispatch. It should:

- detect changes in `charts/**`, `Makefile`, and `README.md`
- run `helm lint`
- package the chart
- optionally push/sign the OCI chart

- [ ] **Step 4: Verify workflow syntax**

Run:

```bash
rg -n "operator-v\\*|olm-v\\*|helm-v\\*" .github/workflows
```

Expected: all three workflows are present and use their own tag prefix.

### Task 5: Generate and verify artifacts

**Files:**
- Modify: generated release outputs under `bundle/`, `catalog/`, and `charts/workload-endpoint-controller/`

- [ ] **Step 1: Generate OLM artifacts**

Run:

```bash
make bundle VERSION=0.1.0 IMG=quay.io/rezzell/workload-endpoint-controller:v0.1.0 IMAGE_TAG_BASE=ghcr.io/russell/workload-endpoint-controller
make catalog-validate VERSION=0.1.0 IMAGE_TAG_BASE=ghcr.io/russell/workload-endpoint-controller
```

- [ ] **Step 2: Package the Helm chart**

Run:

```bash
helm package charts/workload-endpoint-controller --destination /tmp --version 0.1.0 --app-version 0.1.0
```

- [ ] **Step 3: Run repo tests**

Run:

```bash
make test
go test ./...
```

- [ ] **Step 4: Review the generated diff**

Run:

```bash
git diff --stat
```

Expected: only the release scaffold files and generated packaging outputs changed.
