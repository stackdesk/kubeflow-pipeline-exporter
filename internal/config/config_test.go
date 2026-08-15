package config

import "testing"

func TestNamespaceFromKFPEndpoint(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"http://ml-pipeline.kubeflow.svc.cluster.local:8888", "kubeflow"},
		{"http://ml-pipeline.pipelines.svc:8888", "pipelines"},
		{"http://localhost:8888", ""},
		{"http://ml-pipeline:8888", ""},
		{"not a url", ""},
	}
	for _, tt := range tests {
		if got := namespaceFromKFPEndpoint(tt.in); got != tt.want {
			t.Errorf("namespaceFromKFPEndpoint(%q)=%q want %q", tt.in, got, tt.want)
		}
	}
}
