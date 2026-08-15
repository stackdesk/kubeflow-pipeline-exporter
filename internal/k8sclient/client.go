package k8sclient

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var (
	profileGVR = schema.GroupVersionResource{
		Group:    "kubeflow.org",
		Version:  "v1",
		Resource: "profiles", // cluster-scoped; one per Kubeflow user namespace
	}
	workflowGVR = schema.GroupVersionResource{
		Group:    "argoproj.io",
		Version:  "v1alpha1",
		Resource: "workflows",
	}
)

// WorkflowInfo holds per-workflow telemetry, including the owning KFP run id
// (from the "pipeline/runid" label) so callers can attribute resource usage to
// a specific pipeline.
type WorkflowInfo struct {
	Name                string
	Phase               string
	RunID               string
	RunName             string
	Components          int32
	CPURequestsCores    float64
	CPULimitsCores      float64
	MemoryRequestsBytes float64
	MemoryLimitsBytes   float64
}

// WorkflowMetrics holds telemetry parsed from Argo Workflows in a namespace.
type WorkflowMetrics struct {
	PhaseCounts map[string]int32
	Workflows   []WorkflowInfo
}

// Client wraps a dynamic.Interface for the CRDs this exporter reads.
// Only read (list) verbs are required; see deploy/rbac.yaml.
type Client struct {
	dyn dynamic.Interface
}

// New builds a Client, preferring in-cluster config and falling back to
// kubeconfigPath (useful for running the exporter locally against a
// port-forwarded or kind/k3s cluster).
func New(kubeconfigPath string) (*Client, error) {
	cfg, err := buildRestConfig(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("building kube config: %w", err)
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("building dynamic client: %w", err)
	}
	return &Client{dyn: dyn}, nil
}

func buildRestConfig(kubeconfigPath string) (*rest.Config, error) {
	if kubeconfigPath == "" {
		if cfg, err := rest.InClusterConfig(); err == nil {
			return cfg, nil
		}
	}
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfigPath != "" {
		loadingRules.ExplicitPath = kubeconfigPath
	}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules, &clientcmd.ConfigOverrides{}).ClientConfig()
}

// ListProfileNamespaces returns the namespace name for every kubeflow.org/v1
// Profile object in the cluster — this is the authoritative list of
// Kubeflow user/team namespaces (profile-controller reconciles one
// namespace per Profile).
func (c *Client) ListProfileNamespaces(ctx context.Context) ([]string, error) {
	list, err := c.dyn.Resource(profileGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing profiles: %w", err)
	}
	namespaces := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		// Profile is cluster-scoped; the profile name IS the namespace name
		// by Kubeflow convention.
		namespaces = append(namespaces, item.GetName())
	}
	return namespaces, nil
}

// GetWorkflowMetrics parses Argo Workflow CRs in namespace and calculates phase counts,
// component counts, and container CPU/memory requests and limits.
func (c *Client) GetWorkflowMetrics(ctx context.Context, namespace string) (*WorkflowMetrics, error) {
	list, err := c.dyn.Resource(workflowGVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing workflows in %s: %w", namespace, err)
	}

	metrics := &WorkflowMetrics{
		PhaseCounts: make(map[string]int32),
	}

	for _, item := range list.Items {
		phase, found, err := unstructuredNestedString(item.Object, "status", "phase")
		if err != nil || !found || phase == "" {
			phase = "Unknown"
		}
		metrics.PhaseCounts[phase]++

		info := WorkflowInfo{
			Name:    item.GetName(),
			Phase:   phase,
			RunID:   item.GetLabels()["pipeline/runid"],
			RunName: item.GetAnnotations()["pipelines.kubeflow.org/run_name"],
		}

		// Count component tasks/steps in the workflow
		nodes, foundNodes, _ := unstructuredNestedMap(item.Object, "status", "nodes")
		if foundNodes && len(nodes) > 0 {
			for _, nodeRaw := range nodes {
				if nodeMap, ok := nodeRaw.(map[string]interface{}); ok {
					nodeType, _, _ := unstructuredNestedString(nodeMap, "type")
					if nodeType == "Pod" || nodeType == "Container" || nodeType == "TaskGroup" || nodeType == "DAG" {
						info.Components++
					}
				}
			}
		} else {
			// Fallback to spec.templates count
			templates, foundTpl, _ := unstructuredNestedSlice(item.Object, "spec", "templates")
			if foundTpl {
				info.Components += int32(len(templates))
			}
		}

		// CPU/memory from Argo templates: container, script, containerSet, and
		// podSpecPatch (KFP v2 often puts resources only in the patch JSON).
		templates, foundTpl, _ := unstructuredNestedSlice(item.Object, "spec", "templates")
		if foundTpl {
			for _, tplRaw := range templates {
				tpl, ok := tplRaw.(map[string]interface{})
				if !ok {
					continue
				}
				collectTemplateResources(&info, tpl)
			}
		}

		metrics.Workflows = append(metrics.Workflows, info)
	}

	return metrics, nil
}

func collectTemplateResources(info *WorkflowInfo, tpl map[string]interface{}) {
	for _, containerKey := range []string{"container", "script"} {
		if container, found, _ := unstructuredNestedMap(tpl, containerKey); found {
			applyContainerResources(info, container)
		}
	}
	if cs, found, _ := unstructuredNestedMap(tpl, "containerSet"); found {
		if containers, ok, _ := unstructuredNestedSlice(cs, "containers"); ok {
			for _, raw := range containers {
				if c, ok := raw.(map[string]interface{}); ok {
					applyContainerResources(info, c)
				}
			}
		}
	}
	if patch, found, _ := unstructuredNestedString(tpl, "podSpecPatch"); found && patch != "" {
		applyPodSpecPatch(info, patch)
	}
}

func applyPodSpecPatch(info *WorkflowInfo, patch string) {
	var spec map[string]interface{}
	if err := json.Unmarshal([]byte(patch), &spec); err != nil {
		return
	}
	for _, key := range []string{"containers", "initContainers"} {
		raw, ok := spec[key].([]interface{})
		if !ok {
			continue
		}
		for _, c := range raw {
			if cm, ok := c.(map[string]interface{}); ok {
				applyContainerResources(info, cm)
			}
		}
	}
}

func applyContainerResources(info *WorkflowInfo, container map[string]interface{}) {
	resources, found, _ := unstructuredNestedMap(container, "resources")
	if !found {
		return
	}
	if requests, foundReq, _ := unstructuredNestedMap(resources, "requests"); foundReq {
		info.CPURequestsCores += parseCPUQuantity(quantityString(requests, "cpu"))
		info.MemoryRequestsBytes += parseMemoryQuantity(quantityString(requests, "memory"))
	}
	if limits, foundLim, _ := unstructuredNestedMap(resources, "limits"); foundLim {
		info.CPULimitsCores += parseCPUQuantity(quantityString(limits, "cpu"))
		info.MemoryLimitsBytes += parseMemoryQuantity(quantityString(limits, "memory"))
	}
}

func quantityString(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case json.Number:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

func parseCPUQuantity(val string) float64 {
	if val == "" {
		return 0
	}
	q, err := resource.ParseQuantity(val)
	if err != nil {
		return 0
	}
	return float64(q.MilliValue()) / 1000.0
}

func parseMemoryQuantity(val string) float64 {
	if val == "" {
		return 0
	}
	q, err := resource.ParseQuantity(val)
	if err != nil {
		return 0
	}
	return float64(q.Value())
}

func unstructuredNestedString(obj map[string]interface{}, fields ...string) (string, bool, error) {
	cur := obj
	for i, f := range fields {
		v, ok := cur[f]
		if !ok {
			return "", false, nil
		}
		if i == len(fields)-1 {
			s, ok := v.(string)
			if !ok {
				return "", false, fmt.Errorf("field %v is not a string", fields)
			}
			return s, true, nil
		}
		m, ok := v.(map[string]interface{})
		if !ok {
			return "", false, nil
		}
		cur = m
	}
	return "", false, nil
}

func unstructuredNestedMap(obj map[string]interface{}, fields ...string) (map[string]interface{}, bool, error) {
	cur := obj
	for i, f := range fields {
		v, ok := cur[f]
		if !ok {
			return nil, false, nil
		}
		if i == len(fields)-1 {
			m, ok := v.(map[string]interface{})
			if !ok {
				return nil, false, fmt.Errorf("field %v is not a map", fields)
			}
			return m, true, nil
		}
		m, ok := v.(map[string]interface{})
		if !ok {
			return nil, false, nil
		}
		cur = m
	}
	return nil, false, nil
}

func unstructuredNestedSlice(obj map[string]interface{}, fields ...string) ([]interface{}, bool, error) {
	cur := obj
	for i, f := range fields {
		v, ok := cur[f]
		if !ok {
			return nil, false, nil
		}
		if i == len(fields)-1 {
			s, ok := v.([]interface{})
			if !ok {
				return nil, false, fmt.Errorf("field %v is not a slice", fields)
			}
			return s, true, nil
		}
		m, ok := v.(map[string]interface{})
		if !ok {
			return nil, false, nil
		}
		cur = m
	}
	return nil, false, nil
}
