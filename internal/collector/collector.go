package collector

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/config"
	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/k8sclient"
	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/kfpclient"
)

const namespace = "kfp" // metric name prefix: kfp_*

// Collector implements prometheus.Collector. Each scrape of /metrics
// triggers a live fetch against the KFP API server and (optionally) the
// Kubernetes API, so metrics always reflect current state. For very large
// installations, consider wrapping this in a caching layer that refreshes
// on a fixed interval instead of per-scrape.
type Collector struct {
	cfg    config.Config
	kfp    *kfpclient.Client
	k8s    *k8sclient.Client // nil if namespace discovery / workflows disabled
	logger *slog.Logger

	// descriptors
	up                          *prometheus.Desc
	scrapeDuration              *prometheus.Desc
	scrapeErrors                *prometheus.Desc
	namespacesTotal             *prometheus.Desc
	profileInfo                 *prometheus.Desc
	pipelinesTotal              *prometheus.Desc
	experimentsTotal            *prometheus.Desc
	runsTotal                   *prometheus.Desc
	runsPresentTotal            *prometheus.Desc
	runsRunning                 *prometheus.Desc
	runInfo                     *prometheus.Desc
	recurringRunTotal           *prometheus.Desc
	recurringRunInfo            *prometheus.Desc
	recurringRunFailedRunsTotal *prometheus.Desc
	pipelineInfo                *prometheus.Desc
	pipelineRunsTotal           *prometheus.Desc
	pipelineFailedRunsTotal     *prometheus.Desc
	workflowsTotal              *prometheus.Desc
	workflowInfo                *prometheus.Desc
	pipelineComponentsTotal     *prometheus.Desc
	pipelineCPURequestsCores    *prometheus.Desc
	pipelineCPULimitsCores      *prometheus.Desc
	pipelineMemoryRequestsBytes *prometheus.Desc
	pipelineMemoryLimitsBytes   *prometheus.Desc
}

func New(cfg config.Config, kfp *kfpclient.Client, k8s *k8sclient.Client, logger *slog.Logger) *Collector {
	return &Collector{
		cfg:    cfg,
		kfp:    kfp,
		k8s:    k8s,
		logger: logger,

		up: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "up"),
			"Whether the KFP API server responded successfully to healthz (1) or not (0).",
			nil, nil,
		),
		scrapeDuration: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "scrape", "duration_seconds"),
			"Duration of the last scrape against a given target. Cluster-wide targets use namespace=_cluster.",
			[]string{"target", "namespace"}, nil,
		),
		scrapeErrors: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "scrape", "errors_total"),
			"Number of errors encountered while scraping a given target during this collection. Cluster-wide targets use namespace=_cluster.",
			[]string{"target", "namespace"}, nil,
		),
		namespacesTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "namespaces_total"),
			"Number of Kubeflow user/profile namespaces discovered.",
			nil, nil,
		),
		profileInfo: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "profile", "info"),
			"Kubeflow profile/namespace metadata; value is always 1. Use to list profile names.",
			[]string{"profile"}, nil,
		),
		pipelinesTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "pipelines_total"),
			"Number of pipelines registered, per namespace.",
			[]string{"namespace"}, nil,
		),
		experimentsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "experiments_total"),
			"Number of experiments, per namespace.",
			[]string{"namespace"}, nil,
		),
		pipelineInfo: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "info"),
			"Pipeline metadata; value is always 1. Use to list pipeline names per namespace.",
			[]string{"namespace", "pipeline_id", "pipeline"}, nil,
		),
		pipelineRunsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "runs_total"),
			"Number of runs that used a given pipeline (usage), per namespace and pipeline.",
			[]string{"namespace", "pipeline"}, nil,
		),
		pipelineFailedRunsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "failed_runs_total"),
			"Number of FAILED or ERROR runs for a given pipeline, per namespace.",
			[]string{"namespace", "pipeline"}, nil,
		),
		runsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "runs_total"),
			"Number of pipeline runs, per namespace and state (SUCCEEDED, FAILED, RUNNING, PENDING, CANCELED, ...).",
			[]string{"namespace", "state"}, nil,
		),
		runsPresentTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "runs", "present_total"),
			"Total number of pipeline runs present (all states), per namespace.",
			[]string{"namespace"}, nil,
		),
		runsRunning: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "runs", "running"),
			"Number of pipeline runs currently in RUNNING state, per namespace.",
			[]string{"namespace"}, nil,
		),
		runInfo: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "run", "info"),
			"Pipeline run metadata; value is always 1. Use to list run names per namespace.",
			[]string{"namespace", "run_id", "run", "state", "pipeline"}, nil,
		),
		recurringRunTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "recurring_runs_total"),
			"Number of recurring runs (jobs), per namespace and status (ENABLED, DISABLED).",
			[]string{"namespace", "status"}, nil,
		),
		recurringRunInfo: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "recurring_run", "info"),
			"Recurring run (job) metadata; value is always 1. Use to list recurring run names per namespace.",
			[]string{"namespace", "recurring_run_id", "recurring_run", "status", "pipeline"}, nil,
		),
		recurringRunFailedRunsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "recurring_run", "failed_runs_total"),
			"Number of FAILED or ERROR child runs spawned by a recurring run, per namespace.",
			[]string{"namespace", "recurring_run", "pipeline"}, nil,
		),
		workflowsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "workflows_total"),
			"Number of Argo Workflow custom resources backing pipeline runs, per namespace and phase.",
			[]string{"namespace", "phase"}, nil,
		),
		workflowInfo: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "workflow", "info"),
			"Argo Workflow metadata; value is always 1. Use to list workflow names per namespace.",
			[]string{"namespace", "workflow", "phase", "run_name"}, nil,
		),
		pipelineComponentsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "components_total"),
			"Total number of pipeline component tasks/steps across workflows, per namespace and pipeline.",
			[]string{"namespace", "pipeline"}, nil,
		),
		pipelineCPURequestsCores: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "cpu_requests_cores"),
			"Total CPU requests in cores for pipeline container executions, per namespace and pipeline.",
			[]string{"namespace", "pipeline"}, nil,
		),
		pipelineCPULimitsCores: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "cpu_limits_cores"),
			"Total CPU limits in cores for pipeline container executions, per namespace and pipeline.",
			[]string{"namespace", "pipeline"}, nil,
		),
		pipelineMemoryRequestsBytes: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "memory_requests_bytes"),
			"Total memory requests in bytes for pipeline container executions, per namespace and pipeline.",
			[]string{"namespace", "pipeline"}, nil,
		),
		pipelineMemoryLimitsBytes: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "pipeline", "memory_limits_bytes"),
			"Total memory limits in bytes for pipeline container executions, per namespace and pipeline.",
			[]string{"namespace", "pipeline"}, nil,
		),
	}
}

func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.up
	ch <- c.scrapeDuration
	ch <- c.scrapeErrors
	ch <- c.namespacesTotal
	ch <- c.profileInfo
	ch <- c.pipelinesTotal
	ch <- c.experimentsTotal
	ch <- c.pipelineInfo
	ch <- c.pipelineRunsTotal
	ch <- c.pipelineFailedRunsTotal
	ch <- c.runsTotal
	ch <- c.runsPresentTotal
	ch <- c.runsRunning
	ch <- c.runInfo
	ch <- c.recurringRunTotal
	ch <- c.recurringRunInfo
	ch <- c.recurringRunFailedRunsTotal
	ch <- c.workflowsTotal
	ch <- c.workflowInfo
	ch <- c.pipelineComponentsTotal
	ch <- c.pipelineCPURequestsCores
	ch <- c.pipelineCPULimitsCores
	ch <- c.pipelineMemoryRequestsBytes
	ch <- c.pipelineMemoryLimitsBytes
}

func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), c.cfg.HTTPTimeout*3)
	defer cancel()

	// --- KFP API health ---
	upVal := 1.0
	if err := c.kfp.Healthy(); err != nil {
		upVal = 0.0
		c.logger.Warn("kfp healthz check failed", "error", err)
		c.observeError(ch, "healthz", "_cluster")
	}
	ch <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, upVal)

	// --- Namespace discovery ---
	var discovered []string
	discoverOK := false
	if c.cfg.DiscoverNamespacesViaProfiles && c.k8s != nil {
		start := time.Now()
		var err error
		discovered, err = c.k8s.ListProfileNamespaces(ctx)
		c.observeDuration(ch, "profiles", "_cluster", start)
		if err != nil {
			c.logger.Warn("listing profile namespaces failed; using fallback", "error", err, "fallback", c.cfg.FallbackNamespace)
			c.observeError(ch, "profiles", "_cluster")
		} else {
			discoverOK = true
		}
	}
	namespaces := resolveNamespaces(c.cfg.StaticNamespaces, discovered, discoverOK, c.cfg.FallbackNamespace)
	ch <- prometheus.MustNewConstMetric(c.namespacesTotal, prometheus.GaugeValue, float64(len(namespaces)))

	// Emit one info series per discovered profile/namespace so their names
	// can be listed in dashboards.
	if c.cfg.IncludeInfoMetrics {
		for _, ns := range namespaces {
			ch <- prometheus.MustNewConstMetric(c.profileInfo, prometheus.GaugeValue, 1, ns)
		}
	}

	scrapeNS := namespaces
	if c.cfg.DedupStandalone && len(namespaces) > 1 && c.looksStandalone(namespaces) {
		one := preferNamespace(namespaces, c.cfg.FallbackNamespace)
		c.logger.Info("KFP API is cluster-scoped; scraping once to avoid duplicate series", "namespace", one)
		scrapeNS = []string{one}
	}

	// Fan out per-namespace KFP API calls concurrently to keep scrape
	// latency reasonable on clusters with many profiles.
	var wg sync.WaitGroup

	for _, ns := range scrapeNS {
		ns := ns
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.collectNamespace(ctx, ns, ch)
		}()
	}
	wg.Wait()
}

func (c *Collector) looksStandalone(namespaces []string) bool {
	if len(namespaces) < 2 {
		return false
	}
	a, errA := c.kfp.ListPipelines(namespaces[0])
	b, errB := c.kfp.ListPipelines(namespaces[len(namespaces)-1])
	if errA != nil || errB != nil {
		return false
	}
	return sameNonEmptyPipelineIDs(a, b)
}

func (c *Collector) collectNamespace(ctx context.Context, ns string, ch chan<- prometheus.Metric) {
	// Pipelines: count + names, and a pipeline_id -> name lookup for later joins.
	start := time.Now()
	pipelines, err := c.kfp.ListPipelines(ns)
	c.observeDuration(ch, "pipelines", ns, start)
	pipeName := map[string]string{}
	if err != nil {
		c.logger.Error("listing pipelines failed", "namespace", ns, "error", err)
		c.observeError(ch, "pipelines", ns)
	} else {
		ch <- prometheus.MustNewConstMetric(c.pipelinesTotal, prometheus.GaugeValue, float64(len(pipelines)), ns)
		for _, p := range pipelines {
			pipeName[p.ID] = p.Name
			if c.cfg.IncludeInfoMetrics {
				ch <- prometheus.MustNewConstMetric(c.pipelineInfo, prometheus.GaugeValue, 1, ns, p.ID, p.Name)
			}
		}
	}

	// Experiments (count only).
	start = time.Now()
	eCount, err := c.kfp.ExperimentCount(ns)
	c.observeDuration(ch, "experiments", ns, start)
	if err != nil {
		c.logger.Error("experiment count failed", "namespace", ns, "error", err)
		c.observeError(ch, "experiments", ns)
	} else {
		ch <- prometheus.MustNewConstMetric(c.experimentsTotal, prometheus.GaugeValue, float64(eCount), ns)
	}

	// Runs: count by state + names + per-pipeline usage. Also build a
	// run_id -> pipeline-name map so workflow resource usage can be attributed.
	runToPipeline := map[string]string{}
	failedByRecurringID := map[string]float64{}
	start = time.Now()
	runs, err := c.kfp.ListRuns(ns)
	c.observeDuration(ch, "runs", ns, start)
	if err != nil {
		c.logger.Error("listing runs failed", "namespace", ns, "error", err)
		c.observeError(ch, "runs", ns)
	} else {
		stateCounts := map[string]float64{}
		usageByPipeline := map[string]float64{}
		failedByPipeline := map[string]float64{}
		for _, p := range pipelines {
			usageByPipeline[p.Name] = 0
			failedByPipeline[p.Name] = 0
		}
		for _, r := range runs {
			pname := pipeName[r.PipelineID]
			if pname == "" {
				pname = "unknown"
			}
			runToPipeline[r.ID] = pname
			stateCounts[r.State]++
			usageByPipeline[pname]++
			if r.State == "FAILED" || r.State == "ERROR" {
				failedByPipeline[pname]++
				if r.RecurringRunID != "" {
					failedByRecurringID[r.RecurringRunID]++
				}
			}
			if c.cfg.IncludeInfoMetrics {
				ch <- prometheus.MustNewConstMetric(c.runInfo, prometheus.GaugeValue, 1, ns, r.ID, r.Name, r.State, pname)
			}
		}
		for state, n := range stateCounts {
			ch <- prometheus.MustNewConstMetric(c.runsTotal, prometheus.GaugeValue, n, ns, state)
		}
		ch <- prometheus.MustNewConstMetric(c.runsPresentTotal, prometheus.GaugeValue, float64(len(runs)), ns)
		ch <- prometheus.MustNewConstMetric(c.runsRunning, prometheus.GaugeValue, stateCounts["RUNNING"], ns)
		for pname, n := range usageByPipeline {
			ch <- prometheus.MustNewConstMetric(c.pipelineRunsTotal, prometheus.GaugeValue, n, ns, pname)
		}
		for pname, n := range failedByPipeline {
			ch <- prometheus.MustNewConstMetric(c.pipelineFailedRunsTotal, prometheus.GaugeValue, n, ns, pname)
		}
	}

	// Recurring runs: count by status + names + failed child runs.
	start = time.Now()
	recurring, err := c.kfp.ListRecurringRuns(ns)
	c.observeDuration(ch, "recurring_runs", ns, start)
	if err != nil {
		c.logger.Error("listing recurring runs failed", "namespace", ns, "error", err)
		c.observeError(ch, "recurring_runs", ns)
	} else {
		statusCounts := map[string]float64{}
		for _, rr := range recurring {
			statusCounts[rr.Status]++
			pname := pipeName[rr.PipelineID]
			if pname == "" {
				pname = "unknown"
			}
			if c.cfg.IncludeInfoMetrics {
				ch <- prometheus.MustNewConstMetric(c.recurringRunInfo, prometheus.GaugeValue, 1, ns, rr.ID, rr.Name, rr.Status, pname)
			}
			ch <- prometheus.MustNewConstMetric(c.recurringRunFailedRunsTotal, prometheus.GaugeValue, failedByRecurringID[rr.ID], ns, rr.Name, pname)
		}
		for status, n := range statusCounts {
			ch <- prometheus.MustNewConstMetric(c.recurringRunTotal, prometheus.GaugeValue, n, ns, status)
		}
	}

	// Argo Workflows backing runs (optional, needs extra RBAC): count by phase,
	// names, and resource usage attributed to the owning pipeline.
	if c.cfg.IncludeWorkflows && c.k8s != nil {
		start = time.Now()
		wfMetrics, err := c.k8s.GetWorkflowMetrics(ctx, ns)
		c.observeDuration(ch, "workflows", ns, start)
		if err != nil {
			c.logger.Warn("workflow metrics collection failed", "namespace", ns, "error", err)
			c.observeError(ch, "workflows", ns)
		} else {
			for phase, n := range wfMetrics.PhaseCounts {
				ch <- prometheus.MustNewConstMetric(c.workflowsTotal, prometheus.GaugeValue, float64(n), ns, phase)
			}
			if c.cfg.IncludeInfoMetrics {
				for _, w := range wfMetrics.Workflows {
					ch <- prometheus.MustNewConstMetric(c.workflowInfo, prometheus.GaugeValue, 1, ns, w.Name, w.Phase, w.RunName)
				}
			}
			if c.cfg.IncludeResourceMetrics {
				type res struct {
					components                     float64
					cpuReq, cpuLim, memReq, memLim float64
				}
				byPipeline := map[string]*res{}
				for _, w := range wfMetrics.Workflows {
					pname := runToPipeline[w.RunID]
					if pname == "" {
						pname = "unknown"
					}
					r := byPipeline[pname]
					if r == nil {
						r = &res{}
						byPipeline[pname] = r
					}
					r.components += float64(w.Components)
					r.cpuReq += w.CPURequestsCores
					r.cpuLim += w.CPULimitsCores
					r.memReq += w.MemoryRequestsBytes
					r.memLim += w.MemoryLimitsBytes
				}
				for pname, r := range byPipeline {
					ch <- prometheus.MustNewConstMetric(c.pipelineComponentsTotal, prometheus.GaugeValue, r.components, ns, pname)
					ch <- prometheus.MustNewConstMetric(c.pipelineCPURequestsCores, prometheus.GaugeValue, r.cpuReq, ns, pname)
					ch <- prometheus.MustNewConstMetric(c.pipelineCPULimitsCores, prometheus.GaugeValue, r.cpuLim, ns, pname)
					ch <- prometheus.MustNewConstMetric(c.pipelineMemoryRequestsBytes, prometheus.GaugeValue, r.memReq, ns, pname)
					ch <- prometheus.MustNewConstMetric(c.pipelineMemoryLimitsBytes, prometheus.GaugeValue, r.memLim, ns, pname)
				}
			}
		}
	}
}

func (c *Collector) observeDuration(ch chan<- prometheus.Metric, target, ns string, start time.Time) {
	ch <- prometheus.MustNewConstMetric(c.scrapeDuration, prometheus.GaugeValue, time.Since(start).Seconds(), target, ns)
}

func (c *Collector) observeError(ch chan<- prometheus.Metric, target, ns string) {
	ch <- prometheus.MustNewConstMetric(c.scrapeErrors, prometheus.CounterValue, 1, target, ns)
}
