.PHONY: test vet fmt build docker deploy

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

build:
	go build -ldflags="-s -w" -o kfp-exporter .

docker:
	docker build -t kfp-exporter:local .

deploy:
	kubectl apply -k .
	kubectl -n kubeflow rollout status deploy/kfp-exporter

