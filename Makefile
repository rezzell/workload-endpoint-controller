VERSION ?= 0.1.0
CHANNELS ?= alpha,stable
DEFAULT_CHANNEL ?= alpha

IMG ?= $(IMAGE_TAG_BASE):v$(VERSION)
OCI_REPOSITORY ?= ghcr.io/rezzell/charts
IMAGE_TAG_BASE ?= ghcr.io/rezzell/workload-endpoint-controller
BUNDLE_IMG ?= $(IMAGE_TAG_BASE)-bundle:v$(VERSION)
CATALOG_IMG ?= $(IMAGE_TAG_BASE)-catalog:v$(VERSION)

BUNDLE_GEN_FLAGS ?= -q --overwrite --version $(VERSION) --channels=$(CHANNELS) --default-channel=$(DEFAULT_CHANNEL)
USE_IMAGE_DIGESTS ?= false
ifeq ($(USE_IMAGE_DIGESTS), true)
BUNDLE_GEN_FLAGS += --use-image-digests
endif

CHART_DIR ?= charts/workload-endpoint-controller
CHART_DIST_DIR ?= dist/charts
CATALOG_DIR ?= catalog
HELM ?= helm

CONTROLLER_GEN = go run -mod=mod sigs.k8s.io/controller-tools/cmd/controller-gen

SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

.PHONY: all
all: build

.PHONY: manifests
manifests:
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate:
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: test
test:
	go test ./...

.PHONY: test-cover
test-cover:
	go test ./... -covermode=atomic -coverprofile=cover.out

.PHONY: build
build:
	go build -o bin/manager main.go

.PHONY: docker-build
docker-build:
	docker build -t $(IMG) .

.PHONY: docker-push
docker-push:
	docker push $(IMG)

.PHONY: install-bundle
install-bundle: kustomize
	$(KUSTOMIZE) build config/default -o dist/install.yaml

##@ Dependencies

LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

KUSTOMIZE ?= $(LOCALBIN)/kustomize
OPERATOR_SDK ?= $(LOCALBIN)/operator-sdk-$(OPERATOR_SDK_VERSION)
OPM ?= $(LOCALBIN)/opm-$(OPM_VERSION)

KUSTOMIZE_VERSION ?= v5.6.0
OPERATOR_SDK_VERSION ?= v1.42.2
OPM_VERSION ?= v1.55.0

GO_INSTALL ?= go install

.PHONY: kustomize
kustomize: $(KUSTOMIZE)
$(LOCALBIN)/kustomize: | $(LOCALBIN)
	$(call go-install-tool,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5,$(KUSTOMIZE_VERSION))

HOST_OS ?= $(shell go env GOOS)
HOST_ARCH ?= $(shell go env GOARCH)

OPERATOR_SDK_VERSION_KEY := $(subst .,_,$(patsubst v%,%,$(OPERATOR_SDK_VERSION)))
OPM_VERSION_KEY := $(subst .,_,$(patsubst v%,%,$(OPM_VERSION)))
OPERATOR_SDK_ASSET ?= operator-sdk_$(HOST_OS)_$(HOST_ARCH)
OPM_ASSET ?= $(HOST_OS)-$(HOST_ARCH)-opm
OPERATOR_SDK_DOWNLOAD_URL ?= https://github.com/operator-framework/operator-sdk/releases/download/$(OPERATOR_SDK_VERSION)/$(OPERATOR_SDK_ASSET)
OPM_DOWNLOAD_URL ?= https://github.com/operator-framework/operator-registry/releases/download/$(OPM_VERSION)/$(OPM_ASSET)

# Hashes from official release checksums:
# - https://github.com/operator-framework/operator-sdk/releases/download/v1.42.2/checksums.txt
# - https://github.com/operator-framework/operator-registry/releases/download/v1.55.0/checksums.txt
OPERATOR_SDK_SHA256_1_42_2_darwin_amd64 ?= 0293b988886b5a2a82b6c141c46293915f0c67cae43cabdb36a0ffdf8af042b6
OPERATOR_SDK_SHA256_1_42_2_darwin_arm64 ?= 8f7c19e35ce6ad4069502fcb66ea89548d0173ff8a02b253b0be4ad4909eeaf6
OPERATOR_SDK_SHA256_1_42_2_linux_amd64 ?= 8847c45ea994ac62b3cd134f77934df2a16a56a39a634eb988e0d1db99d1a413
OPERATOR_SDK_SHA256_1_42_2_linux_arm64 ?= 5fbb4c9f1eb3d8f6e9f870bfb48160842b9b541ce644d602282ef86578fedc1c
OPERATOR_SDK_SHA256_1_42_2_linux_ppc64le ?= 52c2b3198ff24c89382b6e333cd021fe3948024a4db33f3b2e8d269c7a1a116d
OPERATOR_SDK_SHA256_1_42_2_linux_s390x ?= 21cb1c99a7078b0b50ac216a2d414b42b730f5a9f1cc706cbc241f458645a8d1
OPM_SHA256_1_55_0_darwin_amd64 ?= 69d13eab1faf88031ce3cdcc91aa0a430e1e15f3f96294660a0e29cba17751eb
OPM_SHA256_1_55_0_darwin_arm64 ?= 7b8f4e904888f4551289793d0a5c43dfb37985ee1ad6d1b6db2d1859e60d3f37
OPM_SHA256_1_55_0_linux_amd64 ?= eed05ce8d6c21bb4acf4683f270ea7fd69ecf492cb58459c5689575c80800921
OPM_SHA256_1_55_0_linux_arm64 ?= 4048b965d25a96bdaca5c2ca4e45418ba286391f960708e774760c7abfa509ad
OPM_SHA256_1_55_0_linux_ppc64le ?= 03309c998a00251744f80f3e0a2d16704b03c87b01c3a4f04cb4d89cb1d19a71
OPM_SHA256_1_55_0_linux_s390x ?= 8aca290bb243f0095d7e60603e250638725227b6f3ff207c0a3a038fe451c351

OPERATOR_SDK_SHA256 ?= $(OPERATOR_SDK_SHA256_$(OPERATOR_SDK_VERSION_KEY)_$(HOST_OS)_$(HOST_ARCH))
OPM_SHA256 ?= $(OPM_SHA256_$(OPM_VERSION_KEY)_$(HOST_OS)_$(HOST_ARCH))

define download-tool
	@set -e; test -n "$(2)"; \
	tmp=$$(mktemp "$@.XXXXXX"); trap 'rm -f "$$tmp"' EXIT; \
	curl -fsSL --retry 3 "$(1)" -o "$$tmp"; \
	echo "$(2)  $$tmp" | shasum -a 256 -c -; \
	chmod +x "$$tmp"; mv "$$tmp" "$@"
endef

.PHONY: operator-sdk opm
operator-sdk: $(OPERATOR_SDK)
opm: $(OPM)

$(LOCALBIN)/operator-sdk-$(OPERATOR_SDK_VERSION): | $(LOCALBIN)
	$(call download-tool,$(OPERATOR_SDK_DOWNLOAD_URL),$(OPERATOR_SDK_SHA256))

$(LOCALBIN)/opm-$(OPM_VERSION): | $(LOCALBIN)
	$(call download-tool,$(OPM_DOWNLOAD_URL),$(OPM_SHA256))

define go-install-tool
@[ -f "$(1)-$(3)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package}" ;\
rm -f $(1) || true ;\
GOBIN=$(LOCALBIN) $(GO_INSTALL) $${package} ;\
mv $(1) $(1)-$(3) ;\
} ;\
ln -sf $(1)-$(3) $(1)
endef

.PHONY: bundle
bundle: manifests kustomize operator-sdk
	kustomization_path="$(CURDIR)/config/manager/kustomization.yaml"; \
	tmp_file="$$(mktemp)"; \
	cp "$$kustomization_path" "$$tmp_file"; \
	trap 'cp "$$tmp_file" "$$kustomization_path"; rm -f "$$tmp_file"' EXIT; \
	( cd config/manager && $(KUSTOMIZE) edit set image controller=$(IMG) ); \
	$(KUSTOMIZE) build config/manifests | $(OPERATOR_SDK) generate bundle $(BUNDLE_GEN_FLAGS)
	$(OPERATOR_SDK) bundle validate ./bundle

.PHONY: bundle-build
bundle-build:
	docker build -f bundle.Dockerfile -t $(BUNDLE_IMG) .

.PHONY: bundle-push
bundle-push:
	$(MAKE) docker-push IMG=$(BUNDLE_IMG)

.PHONY: catalog
catalog:
	mkdir -p $(CATALOG_DIR)
	printf '%s\n' \
		'schema: olm.package' \
		'name: workload-endpoint-controller' \
		'defaultChannel: alpha' \
		'---' \
		'schema: olm.channel' \
		'package: workload-endpoint-controller' \
		'name: alpha' \
		'entries:' \
		'  - name: workload-endpoint-controller.v$(VERSION)' \
		'---' \
		'schema: olm.channel' \
		'package: workload-endpoint-controller' \
		'name: stable' \
		'entries:' \
		'  - name: workload-endpoint-controller.v$(VERSION)' \
		'---' \
		'schema: olm.bundle' \
		'name: workload-endpoint-controller.v$(VERSION)' \
		'package: workload-endpoint-controller' \
		'image: $(BUNDLE_IMG)' \
		'properties:' \
		'  - type: olm.package' \
		'    value:' \
		'      packageName: workload-endpoint-controller' \
		'      version: $(VERSION)' \
		> $(CATALOG_DIR)/catalog.yaml

.PHONY: catalog-validate
catalog-validate: opm catalog
	$(OPM) validate $(CATALOG_DIR)

.PHONY: catalog-build
catalog-build: catalog-validate
	docker build -f catalog.Dockerfile -t $(CATALOG_IMG) .

.PHONY: catalog-push
catalog-push:
	$(MAKE) docker-push IMG=$(CATALOG_IMG)

.PHONY: helm-lint
helm-lint:
	$(HELM) lint $(CHART_DIR)

.PHONY: helm-package
helm-package: helm-lint
	mkdir -p $(CHART_DIST_DIR)
	$(HELM) package $(CHART_DIR) --destination $(CHART_DIST_DIR) --version $(VERSION) --app-version $(VERSION)

.PHONY: helm-push
helm-push: helm-package
	$(HELM) push "$(CHART_DIST_DIR)/workload-endpoint-controller-$(VERSION).tgz" "oci://$(OCI_REPOSITORY)"

.PHONY: release-dry-run
release-dry-run:
	./hack/release-dry-run.sh $(VERSION)
