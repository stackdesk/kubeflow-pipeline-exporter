package collector

import (
	"reflect"
	"testing"

	"github.com/stackdesk/kubeflow-pipeline-exporter/internal/kfpclient"
)

func TestResolveNamespaces(t *testing.T) {
	tests := []struct {
		name       string
		static     []string
		discovered []string
		discoverOK bool
		fallback   string
		want       []string
	}{
		{
			name:       "profiles win",
			static:     []string{"ignored"},
			discovered: []string{"team-a", "kubeflow"},
			discoverOK: true,
			fallback:   "kubeflow",
			want:       []string{"team-a", "kubeflow"},
		},
		{
			name:       "empty profiles fall back",
			discoverOK: true,
			fallback:   "kubeflow",
			want:       []string{"kubeflow"},
		},
		{
			name:       "profile list error uses static",
			static:     []string{"kubeflow"},
			discoverOK: false,
			fallback:   "other",
			want:       []string{"kubeflow"},
		},
		{
			name:       "nothing configured uses fallback",
			discoverOK: false,
			fallback:   "pipelines",
			want:       []string{"pipelines"},
		},
		{
			name:       "dedup discovered",
			discovered: []string{"a", "a", "b"},
			discoverOK: true,
			fallback:   "kubeflow",
			want:       []string{"a", "b"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveNamespaces(tt.static, tt.discovered, tt.discoverOK, tt.fallback)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v want %v", got, tt.want)
			}
		})
	}
}

func TestPreferNamespace(t *testing.T) {
	if got := preferNamespace([]string{"team-a", "kubeflow"}, "kubeflow"); got != "kubeflow" {
		t.Fatalf("got %s", got)
	}
	if got := preferNamespace([]string{"team-a"}, "kubeflow"); got != "team-a" {
		t.Fatalf("got %s", got)
	}
}

func TestSameNonEmptyPipelineIDs(t *testing.T) {
	a := []kfpclient.Pipeline{{ID: "1"}, {ID: "2"}}
	b := []kfpclient.Pipeline{{ID: "2"}, {ID: "1"}}
	if !sameNonEmptyPipelineIDs(a, b) {
		t.Fatal("expected match")
	}
	if sameNonEmptyPipelineIDs(a, []kfpclient.Pipeline{{ID: "1"}}) {
		t.Fatal("different sets")
	}
	if sameNonEmptyPipelineIDs(nil, nil) {
		t.Fatal("empty should not match")
	}
}
