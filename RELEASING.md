# Releasing

This repository supports independent release pipelines for:
- Operator image
- OLM bundle/catalog
- Helm chart

You can release any component without releasing the others.

## Versioning and Tags

Tag prefixes map directly to a component release workflow:

- `operator-vX.Y.Z` -> `.github/workflows/release-operator.yml`
- `olm-vX.Y.Z` -> `.github/workflows/release-olm.yml`
- `helm-vX.Y.Z` -> `.github/workflows/release-helm.yml`

Examples:

```bash
git tag operator-v0.1.0
git push origin operator-v0.1.0

git tag olm-v0.1.0
git push origin olm-v0.1.0

git tag helm-v0.1.0
git push origin helm-v0.1.0
```

## Manual Dispatch

All release workflows also support `workflow_dispatch`.

Required/common inputs:
- `version`: semantic version without prefix, for example `0.1.0`
- `push_artifacts`: when `false`, builds/validates without pushing/signing
- `force_release`: bypass component path guards when you intentionally want to release without matching file changes

Component-specific inputs:

- Operator release:
  - `image_repository` (default: `<owner>/workload-endpoint-controller`)

- OLM release:
  - `operator_image` (optional override)
  - `image_tag_base` (default: `ghcr.io/<owner>/workload-endpoint-controller`)

- Helm release:
  - `chart_dir` (default: `charts/workload-endpoint-controller`)
  - `oci_repository` (default: `ghcr.io/<owner>/charts`)

## Path Guards

Each release workflow contains a path guard that auto-skips publishing when no relevant files changed in the tagged commit.

- Operator guard paths include code + runtime/manifests used by the manager image.
- OLM guard paths include bundle/catalog/OLM and generated operator manifest inputs.
- Helm guard paths include `charts/**` and supporting release metadata files.

To bypass path guards, set `force_release=true` in manual dispatch.

## Dry-Run Releases

Before first publish, execute one dry run for each release workflow with:

- `push_artifacts=false`
- `force_release=true` (only if the path guard would otherwise skip)

This validates version parsing, build/scan steps, chart packaging, and generated OLM content without publishing.

You can trigger the three dry-run workflows locally with:

```bash
./hack/release-dry-run.sh 0.1.0
```

Recommended preflight:

```bash
make manifests
make test
make helm-lint
make bundle VERSION=0.1.0 IMG=ghcr.io/<owner>/workload-endpoint-controller:v0.1.0
make catalog-validate VERSION=0.1.0
```

## Typical Flows

### 1) Operator image only

Use when controller code/runtime changed but OLM and chart should not be published.

```bash
git tag operator-vX.Y.Z
git push origin operator-vX.Y.Z
```

### 2) OLM only

Use when CSV/bundle/catalog content changed.

```bash
git tag olm-vX.Y.Z
git push origin olm-vX.Y.Z
```

### 3) Helm only

Use when Helm templates/values/docs changed for non-OLM users.

```bash
git tag helm-vX.Y.Z
git push origin helm-vX.Y.Z
```
