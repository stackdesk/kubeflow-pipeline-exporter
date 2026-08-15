package collector

import "github.com/stackdesk/kubeflow-pipeline-exporter/internal/kfpclient"

// resolveNamespaces picks which namespaces to list as profiles, falling back
// so a default install still scrapes something when Profile CRs are absent.
func resolveNamespaces(static, discovered []string, discoverOK bool, fallback string) []string {
	if discoverOK && len(discovered) > 0 {
		return uniqueNamespaces(discovered)
	}
	if len(static) > 0 {
		return uniqueNamespaces(static)
	}
	if fallback != "" {
		return []string{fallback}
	}
	return []string{"kubeflow"}
}

func uniqueNamespaces(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, ns := range in {
		if ns == "" {
			continue
		}
		if _, ok := seen[ns]; ok {
			continue
		}
		seen[ns] = struct{}{}
		out = append(out, ns)
	}
	return out
}

// preferNamespace returns preferred if it is in namespaces, otherwise the first.
func preferNamespace(namespaces []string, preferred string) string {
	if len(namespaces) == 0 {
		return preferred
	}
	for _, ns := range namespaces {
		if ns == preferred {
			return ns
		}
	}
	return namespaces[0]
}

func pipelineIDSet(pipelines []kfpclient.Pipeline) map[string]struct{} {
	ids := make(map[string]struct{}, len(pipelines))
	for _, p := range pipelines {
		if p.ID != "" {
			ids[p.ID] = struct{}{}
		}
	}
	return ids
}

// sameNonEmptyPipelineIDs reports whether two pipeline lists are the same
// non-empty set of IDs (standalone KFP returns cluster-scoped objects for
// every namespace query).
func sameNonEmptyPipelineIDs(a, b []kfpclient.Pipeline) bool {
	sa, sb := pipelineIDSet(a), pipelineIDSet(b)
	if len(sa) == 0 || len(sb) == 0 || len(sa) != len(sb) {
		return false
	}
	for id := range sa {
		if _, ok := sb[id]; !ok {
			return false
		}
	}
	return true
}
