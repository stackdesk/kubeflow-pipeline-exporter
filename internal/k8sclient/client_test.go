package k8sclient

import (
	"testing"
)

func TestParseCPUQuantity(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"", 0},
		{"500m", 0.5},
		{"1", 1.0},
		{"2.5", 2.5},
		{"2500m", 2.5},
		{"invalid", 0},
	}

	for _, tt := range tests {
		got := parseCPUQuantity(tt.input)
		if got != tt.expected {
			t.Errorf("parseCPUQuantity(%q) = %v; want %v", tt.input, got, tt.expected)
		}
	}
}

func TestParseMemoryQuantity(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"", 0},
		{"512Mi", 536870912},
		{"1Gi", 1073741824},
		{"500M", 500000000},
		{"invalid", 0},
	}

	for _, tt := range tests {
		got := parseMemoryQuantity(tt.input)
		if got != tt.expected {
			t.Errorf("parseMemoryQuantity(%q) = %v; want %v", tt.input, got, tt.expected)
		}
	}
}

func TestCollectTemplateResources(t *testing.T) {
	info := &WorkflowInfo{}
	collectTemplateResources(info, map[string]interface{}{
		"container": map[string]interface{}{
			"resources": map[string]interface{}{
				"requests": map[string]interface{}{"cpu": "100m", "memory": "64Mi"},
				"limits":   map[string]interface{}{"cpu": 0.5, "memory": "128Mi"},
			},
		},
		"containerSet": map[string]interface{}{
			"containers": []interface{}{
				map[string]interface{}{
					"resources": map[string]interface{}{
						"requests": map[string]interface{}{"cpu": "50m", "memory": "32Mi"},
					},
				},
			},
		},
		"podSpecPatch": `{"containers":[{"resources":{"limits":{"cpu":"200m","memory":"256Mi"}}}]}`,
	})
	if diff := info.CPURequestsCores - 0.15; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("CPU requests = %v; want 0.15", info.CPURequestsCores)
	}
	if diff := info.CPULimitsCores - 0.7; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("CPU limits = %v; want 0.7", info.CPULimitsCores)
	}
	if info.MemoryRequestsBytes != 64*1024*1024+32*1024*1024 {
		t.Errorf("memory requests = %v", info.MemoryRequestsBytes)
	}
	if info.MemoryLimitsBytes != 128*1024*1024+256*1024*1024 {
		t.Errorf("memory limits = %v", info.MemoryLimitsBytes)
	}
}
