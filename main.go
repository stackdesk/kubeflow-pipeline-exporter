package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/collector"
	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/config"
	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/k8sclient"
	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/kfpclient"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	logger.Info("starting kfp-exporter",
		"kfp_endpoint", cfg.KFPEndpoint,
		"listen_addr", cfg.ListenAddr,
		"discover_via_profiles", cfg.DiscoverNamespacesViaProfiles,
		"include_workflows", cfg.IncludeWorkflows,
		"include_resource_metrics", cfg.IncludeResourceMetrics,
		"include_info_metrics", cfg.IncludeInfoMetrics,
		"static_namespaces", cfg.StaticNamespaces,
	)

	kfp := kfpclient.New(cfg.KFPEndpoint, cfg.HTTPTimeout, cfg.PageSize)

	var k8s *k8sclient.Client
	if cfg.DiscoverNamespacesViaProfiles || cfg.IncludeWorkflows {
		var err error
		k8s, err = k8sclient.New(cfg.KubeconfigPath)
		if err != nil {
			logger.Error("failed to build kubernetes client; namespace discovery and workflow metrics disabled", "error", err)
			cfg.DiscoverNamespacesViaProfiles = false
			cfg.IncludeWorkflows = false
			k8s = nil
		}
	}

	logger.Info("namespace sources",
		"fallback_namespace", cfg.FallbackNamespace,
		"dedup_standalone", cfg.DedupStandalone,
	)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collector.New(cfg, kfp, k8s, logger))
	// Standard process/go runtime metrics alongside the custom collector.
	reg.MustRegister(prometheus.NewGoCollector())
	reg.MustRegister(prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		ErrorLog:      slogAdapter{logger},
		ErrorHandling: promhttp.ContinueOnError,
	}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>KFP Exporter</title></head>
<body><h1>Kubeflow Pipelines Exporter</h1><p><a href="/metrics">Metrics</a></p></body></html>`))
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("listening", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}

// slogAdapter lets promhttp log through slog instead of the stdlib logger.
type slogAdapter struct{ l *slog.Logger }

func (a slogAdapter) Println(v ...interface{}) {
	a.l.Error("promhttp", "msg", v)
}
