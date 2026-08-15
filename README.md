# Kubeflow Pipeline Exporter (kfp-exporter)

[![CI Status](https://github.com/stackdesk/kubeflow-pipeline-exporter/actions/workflows/ci.yml/badge.svg)](https://github.com/stackdesk/kubeflow-pipeline-exporter/actions/workflows/ci.yml)
[![Docker Publish](https://github.com/stackdesk/kubeflow-pipeline-exporter/actions/workflows/publish.yml/badge.svg)](https://github.com/stackdesk/kubeflow-pipeline-exporter/actions/workflows/publish.yml)
[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://go.dev)
[![Docker Pulls](https://img.shields.io/docker/pulls/stackdesk/kfp-exporter.svg)](https://hub.docker.com/r/stackdesk/kfp-exporter)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](CONTRIBUTING.md)

**Kubeflow Pipeline Exporter** is a Prometheus exporter for **Kubeflow Pipelines (KFP v2 / v2beta1)**. It scrapes the in-cluster `ml-pipeline` REST API and (optionally) Kubernetes Profile / Argo Workflow CRDs, then exposes live metrics on `:9146`.

## What you get

- Pipeline, run, recurring-run, workflow, and profile **counts and names**
- **Total runs present** and **currently running** (same shape as pipeline count)
- Failed pipelines, runs, and recurring jobs **by name**
- CPU / memory requests and limits **per pipeline name per namespace**
- Works on multi-user Kubeflow and standalone KFP without extra env vars

## Deploy

Kubeflow Pipelines v2 must already be running (`ml-pipeline` on port 8888). Deploy the **Kubeflow Pipeline Exporter** with:

```bash
kubectl apply -k .
kubectl -n kubeflow rollout status deploy/kfp-exporter
```

That creates the namespace (if needed), RBAC, the Kubeflow Pipeline Exporter deployment, a Service with Prometheus scrape annotations, and a Grafana dashboard ConfigMap (`grafana_dashboard=1`).

```bash
kubectl -n kubeflow port-forward svc/kfp-exporter 9146:9146
# http://127.0.0.1:9146/metrics  →  kfp_up 1
```

No extra configuration is required:

- Profile CRs present → namespaces are discovered automatically
- No Profiles (standalone KFP) → scrapes `kubeflow`
- Cluster-scoped KFP API (same pipelines in every namespace) → scraped once so Grafana is not duplicated

### Prometheus

The Service is annotated `prometheus.io/scrape=true`. If Prometheus already scrapes those annotations, you are done.

Prometheus Operator (optional):

```bash
kubectl apply -f deploy/servicemonitor.yaml
```

Otherwise:

```yaml
scrape_configs:
  - job_name: kfp-exporter
    scrape_interval: 30s
    scrape_timeout: 25s
    static_configs:
      - targets: ["kfp-exporter.kubeflow.svc.cluster.local:9146"]
```

### Grafana

Import [`dashboards/kfp-exporter.json`](dashboards/kfp-exporter.json) (**Dashboards → Import → Upload**) and pick your Prometheus datasource from the **Prometheus** dropdown. No UID to rewrite.

If Grafana’s sidecar watches ConfigMaps labeled `grafana_dashboard: "1"` (and `searchNamespace: ALL`), `kubectl apply -k .` loads the dashboard for you.

The dashboard includes:

- Overview tiles: profiles, pipelines, **total runs present**, **currently running**, recurring runs, workflows, API health
- Name tables for pipelines, runs, recurring runs, workflows, and profiles
- Failed pipelines / runs / recurring jobs by name
- CPU and memory tables per pipeline (requests and limits)

### Image

CI publishes `stackdesk/kfp-exporter:latest` on push to `main`. Manifests use `stackdesk/kfp-exporter:latest`.

```bash
docker build -t stackdesk/kfp-exporter:latest .
# kind: kind load docker-image stackdesk/kfp-exporter:latest --name <cluster>
kubectl apply -k .
```

The container is Distroless (`gcr.io/distroless/static-debian12:nonroot`), non-root, read-only root filesystem, capabilities dropped.

## Architecture

```
Prometheus  --scrape-->  kfp-exporter :9146/metrics
                              |
              +---------------+---------------+
              |                               |
         ml-pipeline :8888              Kubernetes API
         (pipelines, runs,              (Profiles, Argo Workflows)
          experiments, jobs)
```

The Kubeflow Pipeline Exporter does **not** authenticate to the KFP API. Run it in-cluster next to `ml-pipeline:8888`.

## Exported metrics

### Health and inventory

| Metric | Type | Labels | Description |
|---|---|---|---|
| `kfp_up` | Gauge | — | `1` if the KFP API `healthz` check succeeds. |
| `kfp_namespaces_total` | Gauge | — | Number of discovered Profile / static namespaces. |
| `kfp_profile_info` | Gauge | `profile` | Always `1`. Lists Profile / namespace names. |
| `kfp_pipelines_total` | Gauge | `namespace` | Pipeline count per namespace. |
| `kfp_pipeline_info` | Gauge | `namespace`, `pipeline_id`, `pipeline` | Always `1`. Lists pipeline names. |
| `kfp_pipeline_runs_total` | Gauge | `namespace`, `pipeline` | How many runs used each pipeline (usage). |
| `kfp_pipeline_failed_runs_total` | Gauge | `namespace`, `pipeline` | FAILED / ERROR runs per pipeline name. |
| `kfp_experiments_total` | Gauge | `namespace` | Experiment count. |
| `kfp_runs_total` | Gauge | `namespace`, `state` | Run count by state (`SUCCEEDED`, `FAILED`, `RUNNING`, …). |
| `kfp_runs_present_total` | Gauge | `namespace` | Total runs present (all states). |
| `kfp_runs_running` | Gauge | `namespace` | Runs currently in `RUNNING`. |
| `kfp_run_info` | Gauge | `namespace`, `run_id`, `run`, `state`, `pipeline` | Always `1`. Lists run names. |
| `kfp_recurring_runs_total` | Gauge | `namespace`, `status` | Recurring-run count by status (`ENABLED`, `DISABLED`). |
| `kfp_recurring_run_info` | Gauge | `namespace`, `recurring_run_id`, `recurring_run`, `status`, `pipeline` | Always `1`. Lists recurring-run names. |
| `kfp_recurring_run_failed_runs_total` | Gauge | `namespace`, `recurring_run`, `pipeline` | FAILED / ERROR child runs of each recurring job. |
| `kfp_workflows_total` | Gauge | `namespace`, `phase` | Argo Workflow count by phase. |
| `kfp_workflow_info` | Gauge | `namespace`, `workflow`, `phase`, `run_name` | Always `1`. Lists workflow names. |

Info series (`*_info`) are enabled by default. They are convenient for Grafana tables but **high-cardinality**. Disable them on large clusters with `KFP_EXPORTER_INCLUDE_INFO_METRICS=false`.

### Resource usage (from Argo Workflows)

Attributed to the pipeline that owned the run (`pipeline/runid` label on the Workflow). Parsed from `container`, `script`, `containerSet`, and `podSpecPatch`.

| Metric | Type | Labels | Description |
|---|---|---|---|
| `kfp_pipeline_components_total` | Gauge | `namespace`, `pipeline` | Component / step count. |
| `kfp_pipeline_cpu_requests_cores` | Gauge | `namespace`, `pipeline` | CPU requests (cores). |
| `kfp_pipeline_cpu_limits_cores` | Gauge | `namespace`, `pipeline` | CPU limits (cores). |
| `kfp_pipeline_memory_requests_bytes` | Gauge | `namespace`, `pipeline` | Memory requests. |
| `kfp_pipeline_memory_limits_bytes` | Gauge | `namespace`, `pipeline` | Memory limits. |

### Scrape internals

| Metric | Type | Labels | Description |
|---|---|---|---|
| `kfp_scrape_duration_seconds` | Gauge | `target`, `namespace` | Last scrape latency. Cluster-wide targets use `namespace="_cluster"`. |
| `kfp_scrape_errors_total` | Counter | `target`, `namespace` | Errors in the current collection. |

Standard Go (`go_*`) and process (`process_*`) metrics are also exposed.

## Configuration

| Environment variable | Default | Description |
|---|---|---|
| `KFP_API_ENDPOINT` | `http://ml-pipeline.kubeflow.svc.cluster.local:8888` | KFP API base URL. |
| `KFP_EXPORTER_LISTEN_ADDR` | `:9146` | Listen address for `/metrics` and `/healthz`. |
| `KFP_EXPORTER_DISCOVER_PROFILES` | `true` (unless static namespaces are set) | Discover namespaces from Profile CRs. |
| `KFP_EXPORTER_NAMESPACES` | unset | Comma-separated static namespaces. Disables Profile discovery when set. |
| `KFP_EXPORTER_INCLUDE_WORKFLOWS` | `true` | Query Argo Workflow CRs. |
| `KFP_EXPORTER_INCLUDE_RESOURCE_METRICS` | `true` | CPU / memory / component metrics from workflows. |
| `KFP_EXPORTER_INCLUDE_INFO_METRICS` | `true` | Per-object name series (`*_info`). |
| `KFP_EXPORTER_HTTP_TIMEOUT_SECONDS` | `15` | Per-request KFP API timeout. |
| `KFP_EXPORTER_PAGE_SIZE` | `100` | KFP list pagination size. |
| `KFP_EXPORTER_FALLBACK_NAMESPACE` | namespace from `KFP_API_ENDPOINT`, else `kubeflow` | Used when Profile discovery returns nothing. |
| `KFP_EXPORTER_DEDUP_STANDALONE` | `true` | If the KFP API returns the same pipelines for every namespace, scrape once. |
| `KUBECONFIG` | unset | Kubeconfig path (local development only). |

## Local development

```bash
make test
make build

kubectl -n kubeflow port-forward svc/ml-pipeline 8888:8888
export KUBECONFIG=~/.kube/config
export KFP_API_ENDPOINT=http://localhost:8888
./kfp-exporter
# http://localhost:9146/metrics
```

See [CONTRIBUTING.md](CONTRIBUTING.md).

## PromQL examples

```promql
kfp_up

sum(kfp_pipelines_total)
sum(kfp_runs_present_total)
sum(kfp_runs_running)

kfp_pipeline_info
kfp_run_info{state=~"FAILED|ERROR"}
kfp_pipeline_failed_runs_total > 0
kfp_recurring_run_failed_runs_total > 0

sum by (namespace, pipeline) (kfp_pipeline_cpu_requests_cores)
sum by (namespace, pipeline) (kfp_pipeline_memory_requests_bytes)
```

## Layout

```
kustomization.yaml          # kubectl apply -k .
Dockerfile
main.go
dashboards/kfp-exporter.json
deploy/                     # namespace, RBAC, Deployment/Service, optional ServiceMonitor
internal/collector/         # Prometheus collector
internal/kfpclient/         # KFP v2beta1 REST client
internal/k8sclient/         # Profiles + Argo Workflows
internal/config/            # environment configuration
```

## Notes

- **Standalone KFP** is handled automatically (`KFP_EXPORTER_DEDUP_STANDALONE=true`).
- **Cardinality**: `kfp_run_info` and `kfp_workflow_info` grow with history. Turn off info metrics in Kubeflow Pipeline Exporter on large clusters.
- **Istio / mTLS**: the Kubeflow Pipeline Exporter inherits sidecar injection from the `kubeflow` namespace so it can reach `ml-pipeline:8888`.
- **RBAC**: workflow metrics need `get/list/watch` on `argoproj.io` Workflows. Missing Workflow CRDs are skipped; pipeline/run metrics still work.
