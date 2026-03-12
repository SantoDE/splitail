KO_DOCKER_REPO ?= docker.io/santode

.PHONY: build build-local apply test

## build: build and push image to KO_DOCKER_REPO
build:
	KO_DOCKER_REPO=$(KO_DOCKER_REPO) ko build --base-import-paths .

## build-local: build image and load into local Docker daemon (no push)
build-local:
	KO_DOCKER_REPO=$(KO_DOCKER_REPO) ko build --base-import-paths --local .

## apply: build, push, and apply k8s manifests via kubectl
apply:
	KO_DOCKER_REPO=$(KO_DOCKER_REPO) ko apply -f k8s/

## test: run all unit tests
test:
	CGO_ENABLED=0 go test ./...

## cover: run tests with coverage report
cover:
	CGO_ENABLED=0 go test -coverprofile=coverage.out ./...
