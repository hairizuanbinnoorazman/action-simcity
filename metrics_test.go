package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrometheusMetricsEndpoint(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer e.Close()

	if !doCommand(t, e, Command{Type: "build", Placements: []Placement{{21, 64, "road"}, {21, 63, "power"}, {22, 63, "water"}}}).OK {
		t.Fatal("build failed")
	}
	if !doCommand(t, e, Command{Type: "step"}).OK {
		t.Fatal("step failed")
	}

	r := httptest.NewRecorder()
	e.Handler().ServeHTTP(r, httptest.NewRequest("GET", "/metrics", nil))
	if r.Code != 200 {
		t.Fatalf("expected 200, got %d", r.Code)
	}
	body := r.Body.String()
	for _, want := range []string{
		"civic_ticks_total 1",
		"civic_tick_duration_seconds_count 1",
		"civic_step_phase_last_ms{phase=\"post_analyze\"}",
		"civic_analyze_phase_last_ms{phase=\"utilities\"}",
		"civic_server_publish_last_ms",
		"civic_snapshot_gzip_bytes",
		"civic_world_map_size 128",
		"civic_world_month 1",
		"civic_commands_total{type=\"step\",ok=\"true\"} 1",
		"civic_runtime_heap_alloc_bytes",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, body)
		}
	}
}
