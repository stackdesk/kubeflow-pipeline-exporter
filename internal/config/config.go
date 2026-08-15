package config

import (
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all exporter runtime configuration, sourced from env vars so
// it drops into a ConfigMap/Deployment without code changes.
type Config struct {
	// KFPEndpoint is the internal ml-pipeline API server address, e.g.
	// http://ml-pipeline.kubeflow.svc.cluster.local:8888
	KFPEndpoint string

	// ListenAddr is where /metrics and /healthz are served.
	ListenAddr string

	// KubeconfigPath is empty when running in-cluster (default).
	KubeconfigPath string

	// StaticNamespaces, if set, skips Profile CRD discovery and scrapes
	// exactly these namespaces. Comma-separated.
	StaticNamespaces []string

	// DiscoverNamespacesViaProfiles controls whether the exporter lists
	// kubeflow.org/v1 Profile objects to find user namespaces.
	DiscoverNamespacesViaProfiles bool

	// IncludeWorkflows toggles Argo Workflow CR scraping (adds RBAC surface).
	IncludeWorkflows bool

	// IncludeResourceMetrics toggles component count & CPU/Memory metrics collection.
	IncludeResourceMetrics bool

	// IncludeInfoMetrics toggles per-object info series (pipeline/run/workflow
	// names). These are convenient for Grafana tables but high-cardinality on
	// large clusters; set false to emit only aggregate counts.
	IncludeInfoMetrics bool

	// HTTPTimeout bounds every call to the KFP API server.
	HTTPTimeout time.Duration

	// PageSize controls pagination page size against the KFP API.
	PageSize int32

	// FallbackNamespace is used when Profile discovery returns nothing
	// (standalone KFP, missing Profile CRD, empty cluster).
	FallbackNamespace string

	// DedupStandalone, when true, detects a cluster-scoped KFP API that
	// returns the same pipelines for every namespace and scrapes it once
	// instead of duplicating series under every Profile.
	DedupStandalone bool
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getBoolEnv(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func getIntEnv(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func Load() Config {
	var staticNS []string
	if raw := os.Getenv("KFP_EXPORTER_NAMESPACES"); raw != "" {
		for _, ns := range strings.Split(raw, ",") {
			ns = strings.TrimSpace(ns)
			if ns != "" {
				staticNS = append(staticNS, ns)
			}
		}
	}

	timeoutSec := getIntEnv("KFP_EXPORTER_HTTP_TIMEOUT_SECONDS", 15)
	endpoint := getEnv("KFP_API_ENDPOINT", "http://ml-pipeline.kubeflow.svc.cluster.local:8888")
	fallback := getEnv("KFP_EXPORTER_FALLBACK_NAMESPACE", "")
	if fallback == "" {
		fallback = namespaceFromKFPEndpoint(endpoint)
	}
	if fallback == "" {
		fallback = "kubeflow"
	}

	return Config{
		KFPEndpoint:                   endpoint,
		ListenAddr:                    getEnv("KFP_EXPORTER_LISTEN_ADDR", ":9146"),
		KubeconfigPath:                os.Getenv("KUBECONFIG"),
		StaticNamespaces:              staticNS,
		DiscoverNamespacesViaProfiles: getBoolEnv("KFP_EXPORTER_DISCOVER_PROFILES", len(staticNS) == 0),
		IncludeWorkflows:              getBoolEnv("KFP_EXPORTER_INCLUDE_WORKFLOWS", true),
		IncludeResourceMetrics:        getBoolEnv("KFP_EXPORTER_INCLUDE_RESOURCE_METRICS", true),
		IncludeInfoMetrics:            getBoolEnv("KFP_EXPORTER_INCLUDE_INFO_METRICS", true),
		HTTPTimeout:                   time.Duration(timeoutSec) * time.Second,
		PageSize:                      int32(getIntEnv("KFP_EXPORTER_PAGE_SIZE", 100)),
		FallbackNamespace:             fallback,
		DedupStandalone:               getBoolEnv("KFP_EXPORTER_DEDUP_STANDALONE", true),
	}
}

// namespaceFromKFPEndpoint reads the namespace from an in-cluster DNS name
// like ml-pipeline.kubeflow.svc.cluster.local. Returns "" if it cannot tell.
func namespaceFromKFPEndpoint(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	parts := strings.Split(u.Hostname(), ".")
	if len(parts) >= 3 && parts[1] != "svc" && parts[1] != "localhost" {
		return parts[1]
	}
	if len(parts) == 2 && parts[1] != "svc" && parts[1] != "localhost" {
		return parts[1]
	}
	return ""
}
