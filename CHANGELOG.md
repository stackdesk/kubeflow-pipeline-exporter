# Changelog

All notable changes to `kfp-exporter` will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [v1.1.0] - 2026-08-15

### 🚀 Release Highlights

Release **v1.1.0** of **Kubeflow Pipeline Exporter (`kfp-exporter`)** updates the default container image registry to `stackdesk/kfp-exporter`, updates GitHub Actions CI/CD publishing workflows, and expands project documentation.

### 🛠️ Changes & Improvements
- **Container Registry Update**: Switched image registry target to `stackdesk/kfp-exporter:latest` in Kubernetes Deployment manifests (`deploy/deployment.yaml`), build scripts, and project documentation.
- **CI/CD Workflow**: Updated GitHub Actions publish workflow (`.github/workflows/publish.yml`) to automatically push tags and `latest` images to Docker Hub repository `stackdesk/kfp-exporter`.
- **Documentation**: Standardized usage of **Kubeflow Pipeline Exporter** name across `README.md`, architecture descriptions, and deployment guides.

---

## [v1.0.0] - 2026-08-15

### 🚀 Release Highlights

Initial stable production release of **Kubeflow Pipeline Exporter (`kfp-exporter`)** — a dedicated Prometheus metrics exporter for **Kubeflow Pipelines (v2 / v2beta1)**.

`kfp-exporter` scrapes the in-cluster `ml-pipeline` REST API (`:8888`) alongside Kubernetes `Profile` and `Argo Workflow` Custom Resource Definitions (CRDs), exposing real-time metrics on `:9146/metrics`.

---

### ✨ Features & Capabilities

#### 📊 Pipeline & Run Metrics
- **Inventory & Health Tracking**: Real-time monitoring of API availability (`kfp_up`), total discovered namespaces (`kfp_namespaces_total`), and registered pipeline count (`kfp_pipelines_total`).
- **Run Execution Telemetry**: Detailed run breakdowns by status state (`SUCCEEDED`, `FAILED`, `RUNNING`, `PENDING`, `CANCELED`, etc.), active running counts (`kfp_runs_running`), and total runs present (`kfp_runs_present_total`).
- **Failure Monitoring**: Aggregated counts of failed or errored pipeline runs per pipeline name (`kfp_pipeline_failed_runs_total`).
- **Recurring Runs / Scheduled Jobs**: Tracks active/disabled recurring jobs (`kfp_recurring_runs_total`) and failed child runs per recurring schedule (`kfp_recurring_run_failed_runs_total`).
- **Metadata Info Series**: High-level metadata gauges for listing profiles (`kfp_profile_info`), pipelines (`kfp_pipeline_info`), runs (`kfp_run_info`), recurring runs (`kfp_recurring_run_info`), and workflows (`kfp_workflow_info`).

#### ⚡ Argo Workflows & Resource Usage Tracking
- **Phase Monitoring**: Argo Workflow resource counts by phase (`kfp_workflows_total`).
- **Resource Requests & Limits**: Attributes CPU cores (`kfp_pipeline_cpu_requests_cores`, `kfp_pipeline_cpu_limits_cores`) and Memory bytes (`kfp_pipeline_memory_requests_bytes`, `kfp_pipeline_memory_limits_bytes`) per pipeline per namespace parsed directly from workflow pod specs.
- **Component Steps**: Tracks step and component task counts per pipeline (`kfp_pipeline_components_total`).

#### 🔍 Auto-Discovery & Single-Tenant Deduplication
- **Dynamic Profile Discovery**: Automatically discovers user namespaces via `kubeflow.org/v1` Profile CRDs without hardcoded configuration.
- **Standalone KFP Support**: Automatically detects cluster-scoped or standalone KFP endpoints, deduplicating scraped metrics across namespaces (`KFP_EXPORTER_DEDUP_STANDALONE=true`).
- **Static Namespace Override**: Supports static namespace filtering via `KFP_EXPORTER_NAMESPACES`.

#### 🔒 Security & Deployment
- **Distroless Containerization**: Multi-stage build producing static Go binary packaged on `gcr.io/distroless/static-debian12:nonroot`.
- **Hardened Security Context**: Enforces non-root user execution (`runAsNonRoot: true`), read-only root filesystem (`readOnlyRootFilesystem: true`), and drops all Linux capabilities (`drop: ["ALL"]`).
- **Observability Assets**: Includes ready-to-use Grafana Dashboard (`dashboards/kfp-exporter.json`), Kustomize manifest (`kustomization.yaml`), and Prometheus Operator ServiceMonitor (`deploy/servicemonitor.yaml`).

---

### 📋 Exported Metrics Summary

| Metric Name | Type | Key Labels | Description |
|---|---|---|---|
| `kfp_up` | Gauge | — | `1` if KFP API `healthz` check succeeds. |
| `kfp_namespaces_total` | Gauge | — | Number of discovered Profile / static namespaces. |
| `kfp_profile_info` | Gauge | `profile` | Profile / namespace metadata (value: `1`). |
| `kfp_pipelines_total` | Gauge | `namespace` | Registered pipeline count per namespace. |
| `kfp_pipeline_info` | Gauge | `namespace`, `pipeline_id`, `pipeline` | Pipeline name metadata (value: `1`). |
| `kfp_pipeline_runs_total` | Gauge | `namespace`, `pipeline` | Total run usage per pipeline. |
| `kfp_pipeline_failed_runs_total` | Gauge | `namespace`, `pipeline` | Failed/Error runs per pipeline. |
| `kfp_experiments_total` | Gauge | `namespace` | Experiment count per namespace. |
| `kfp_runs_total` | Gauge | `namespace`, `state` | Run count by state. |
| `kfp_runs_present_total` | Gauge | `namespace` | Total runs present (all states). |
| `kfp_runs_running` | Gauge | `namespace` | Runs currently in `RUNNING` state. |
| `kfp_run_info` | Gauge | `namespace`, `run_id`, `run`, `state`, `pipeline` | Run metadata (value: `1`). |
| `kfp_recurring_runs_total` | Gauge | `namespace`, `status` | Recurring run count by status. |
| `kfp_recurring_run_info` | Gauge | `namespace`, `recurring_run_id`, `recurring_run`, `status`, `pipeline` | Recurring run metadata (value: `1`). |
| `kfp_recurring_run_failed_runs_total` | Gauge | `namespace`, `recurring_run`, `pipeline` | Failed child runs of recurring jobs. |
| `kfp_workflows_total` | Gauge | `namespace`, `phase` | Argo Workflow count by phase. |
| `kfp_workflow_info` | Gauge | `namespace`, `workflow`, `phase`, `run_name` | Workflow metadata (value: `1`). |
| `kfp_pipeline_components_total` | Gauge | `namespace`, `pipeline` | Step/component count per pipeline. |
| `kfp_pipeline_cpu_requests_cores` | Gauge | `namespace`, `pipeline` | CPU requests in cores. |
| `kfp_pipeline_cpu_limits_cores` | Gauge | `namespace`, `pipeline` | CPU limits in cores. |
| `kfp_pipeline_memory_requests_bytes` | Gauge | `namespace`, `pipeline` | Memory requests in bytes. |
| `kfp_pipeline_memory_limits_bytes` | Gauge | `namespace`, `pipeline` | Memory limits in bytes. |
| `kfp_scrape_duration_seconds` | Gauge | `target`, `namespace` | Last scrape duration in seconds. |
| `kfp_scrape_errors_total` | Counter | `target`, `namespace` | Total errors encountered during scrape. |

---

### ⚙️ Configuration Reference

| Environment Variable | Default Value | Description |
|---|---|---|
| `KFP_API_ENDPOINT` | `http://ml-pipeline.kubeflow.svc.cluster.local:8888` | Base URL of Kubeflow Pipelines REST API. |
| `KFP_EXPORTER_LISTEN_ADDR` | `:9146` | HTTP server listen address (`/metrics`, `/healthz`). |
| `KFP_EXPORTER_DISCOVER_PROFILES` | `true` | Enables auto-discovery via Profile CRs. |
| `KFP_EXPORTER_NAMESPACES` | *unset* | Comma-separated static namespace list. Disables Profile discovery if set. |
| `KFP_EXPORTER_INCLUDE_WORKFLOWS` | `true` | Enables querying Argo Workflow CRs. |
| `KFP_EXPORTER_INCLUDE_RESOURCE_METRICS` | `true` | Enables extraction of CPU/Memory requests & limits from workflows. |
| `KFP_EXPORTER_INCLUDE_INFO_METRICS` | `true` | Enables high-cardinality `*_info` metadata series. |
| `KFP_EXPORTER_HTTP_TIMEOUT_SECONDS` | `15` | Timeout for KFP API HTTP requests. |
| `KFP_EXPORTER_PAGE_SIZE` | `100` | Pagination page size for KFP API list requests. |
| `KFP_EXPORTER_FALLBACK_NAMESPACE` | `kubeflow` | Fallback namespace when Profile discovery returns empty. |
| `KFP_EXPORTER_DEDUP_STANDALONE` | `true` | Scrapes cluster-scoped KFP APIs once to prevent metric duplication. |

---

### 🚀 Quick Deployment

```bash
# Apply deployment, RBAC, service, and Grafana dashboard configmap
kubectl apply -k .

# Verify rollout status
kubectl -n kubeflow rollout status deploy/kfp-exporter

# Test endpoint via port-forwarding
kubectl -n kubeflow port-forward svc/kfp-exporter 9146:9146
curl http://127.0.0.1:9146/metrics
```
