# Contributing to kfp-exporter

Thanks for taking the time to contribute.

## Development

Requirements:

- Go 1.25 or later (CI and the Docker image use Go 1.26.6)
- `kubectl` and a cluster with Kubeflow Pipelines v2 if you want to test end-to-end

```bash
make test
make vet
make build
```

To run against a cluster from your laptop:

```bash
kubectl -n kubeflow port-forward svc/ml-pipeline 8888:8888
export KUBECONFIG=~/.kube/config
export KFP_API_ENDPOINT=http://localhost:8888
./kfp-exporter
```

Install into a cluster from this repo:

```bash
make docker   # optional local image
kubectl apply -k .
```

## Pull requests

1. Fork the repository and create a branch from `main`.
2. Keep changes focused. Include tests when you change parsing, namespace resolution, or collection logic.
3. Run `make test` and `make vet` before opening the PR.
4. If you add a metric, update the table in `README.md` and the Grafana dashboard in `dashboards/kfp-exporter.json`. Panels must use the `${datasource}` variable (not a hard-coded Prometheus UID).

## Code style

- Match the existing package layout (`internal/config`, `internal/kfpclient`, `internal/k8sclient`, `internal/collector`).
- Prefer small, documented types for KFP JSON fields we actually use. Do not import the full KFP SDK.
- Info metrics (`*_info`) are optional and high-cardinality. Gate new per-object series behind `KFP_EXPORTER_INCLUDE_INFO_METRICS`.
- Scrape duration/error series must include both `target` and `namespace` labels so Prometheus does not reject duplicate samples.
- Namespace discovery must fall back to `KFP_EXPORTER_FALLBACK_NAMESPACE` when Profile CRs are missing, and must not duplicate series on standalone KFP.

## Reporting issues

Use GitHub Issues. Include:

- kfp-exporter version / image tag
- Kubeflow Pipelines version
- Whether you are on multi-user Kubeflow or standalone Pipelines
- Relevant log lines from the exporter pod
