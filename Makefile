IMG ?= quay.io/rezzell/workload-endpoint-controller:latest
CONTROLLER_GEN = go run -mod=mod sigs.k8s.io/controller-tools/cmd/controller-gen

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
install-bundle:
	oc kustomize config/default > dist/install.yaml
