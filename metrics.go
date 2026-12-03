package main

import (
	"fmt"
	"io"
	"math"
	"runtime"
	"sort"
	"sync"
	"time"
)

var tickDurationBuckets = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type stepTimings struct {
	PreAnalyze       time.Duration
	TransportGrowth  time.Duration
	Immigration      time.Duration
	GoodsFreight     time.Duration
	TransportCommute time.Duration
	CivicsEnvSectors time.Duration
	TrafficZones     time.Duration
	PostAnalyze      time.Duration
	Analyze          analyzeTimings
}

type analyzeTimings struct {
	RoadComponents time.Duration
	Utilities      time.Duration
	Pollution      time.Duration
	Other          time.Duration
}

type promHistogram struct {
	buckets [len(tickDurationBuckets)]uint64
	count   uint64
	sum     float64
}

func (h *promHistogram) observe(seconds float64) {
	h.count++
	h.sum += seconds
	for i, upper := range tickDurationBuckets {
		if seconds <= upper {
			h.buckets[i]++
		}
	}
}

func (h *promHistogram) write(w io.Writer, name, help string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s histogram\n", name, help, name)
	for i, upper := range tickDurationBuckets {
		fmt.Fprintf(w, "%s_bucket{le=\"%g\"} %d\n", name, upper, h.buckets[i])
	}
	fmt.Fprintf(w, "%s_bucket{le=\"+Inf\"} %d\n", name, h.count)
	fmt.Fprintf(w, "%s_sum %.6f\n", name, h.sum)
	fmt.Fprintf(w, "%s_count %d\n", name, h.count)
}

type commandKey struct {
	cmdType string
	ok      bool
}

type engineMetrics struct {
	mu              sync.Mutex
	tickHist        promHistogram
	cmdHist         promHistogram
	lastTickMS      float64
	lastStep        stepTimings
	stepTotals      map[string]float64
	lastAnalyze     analyzeTimings
	lastPublishMS   float64
	lastPersistMS   float64
	snapshotBytes   int
	snapshotGzip    int
	commandCounts   map[commandKey]uint64
	ticksTotal      uint64
}

func newEngineMetrics() *engineMetrics {
	return &engineMetrics{
		stepTotals:    map[string]float64{},
		commandCounts: map[commandKey]uint64{},
	}
}

func (m *engineMetrics) recordTick(total time.Duration, st stepTimings) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ticksTotal++
	m.lastTickMS = float64(total.Microseconds()) / 1000.0
	m.tickHist.observe(total.Seconds())
	m.lastStep = st
	m.lastAnalyze = st.Analyze
	m.stepTotals["pre_analyze"] += st.PreAnalyze.Seconds()
	m.stepTotals["transport_growth"] += st.TransportGrowth.Seconds()
	m.stepTotals["immigration"] += st.Immigration.Seconds()
	m.stepTotals["goods_freight"] += st.GoodsFreight.Seconds()
	m.stepTotals["transport_commute"] += st.TransportCommute.Seconds()
	m.stepTotals["civics_env_sectors"] += st.CivicsEnvSectors.Seconds()
	m.stepTotals["traffic_zones"] += st.TrafficZones.Seconds()
	m.stepTotals["post_analyze"] += st.PostAnalyze.Seconds()
}

func (m *engineMetrics) recordAnalyze(at analyzeTimings) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.lastAnalyze = at
	m.mu.Unlock()
}

func (m *engineMetrics) recordPublish(d time.Duration, rawBytes, gzipBytes int) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.lastPublishMS = float64(d.Microseconds()) / 1000.0
	m.snapshotBytes = rawBytes
	m.snapshotGzip = gzipBytes
	m.mu.Unlock()
}

func (m *engineMetrics) recordPersist(d time.Duration) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.lastPersistMS = float64(d.Microseconds()) / 1000.0
	m.mu.Unlock()
}

func (m *engineMetrics) recordCommand(cmdType string, ok bool, d time.Duration) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.commandCounts[commandKey{cmdType: cmdType, ok: ok}]++
	m.cmdHist.observe(d.Seconds())
	m.mu.Unlock()
}

func ms(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

func (e *Engine) writePrometheusMetrics(w io.Writer) {
	pub := e.view.Load()

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	e.metrics.mu.Lock()
	tickHist := e.metrics.tickHist
	cmdHist := e.metrics.cmdHist
	lastTickMS := e.metrics.lastTickMS
	lastStep := e.metrics.lastStep
	lastAnalyze := e.metrics.lastAnalyze
	lastPublishMS := e.metrics.lastPublishMS
	lastPersistMS := e.metrics.lastPersistMS
	snapshotBytes := e.metrics.snapshotBytes
	snapshotGzip := e.metrics.snapshotGzip
	ticksTotal := e.metrics.ticksTotal
	stepTotals := make(map[string]float64, len(e.metrics.stepTotals))
	for k, v := range e.metrics.stepTotals {
		stepTotals[k] = v
	}
	cmdCounts := make(map[commandKey]uint64, len(e.metrics.commandCounts))
	for k, v := range e.metrics.commandCounts {
		cmdCounts[k] = v
	}
	e.metrics.mu.Unlock()

	fmt.Fprintf(w, "# HELP civic_ticks_total Total monthly simulation ticks completed.\n# TYPE civic_ticks_total counter\ncivic_ticks_total %d\n", ticksTotal)
	fmt.Fprintf(w, "# HELP civic_tick_last_ms Duration of the most recent monthly simulation tick in milliseconds.\n# TYPE civic_tick_last_ms gauge\ncivic_tick_last_ms %.3f\n", lastTickMS)
	tickHist.write(w, "civic_tick_duration_seconds", "Histogram of monthly simulation tick durations in seconds.")
	cmdHist.write(w, "civic_command_duration_seconds", "Histogram of server command durations in seconds.")

	stepPhases := []struct {
		name string
		dur  time.Duration
	}{
		{"pre_analyze", lastStep.PreAnalyze},
		{"transport_growth", lastStep.TransportGrowth},
		{"immigration", lastStep.Immigration},
		{"goods_freight", lastStep.GoodsFreight},
		{"transport_commute", lastStep.TransportCommute},
		{"civics_env_sectors", lastStep.CivicsEnvSectors},
		{"traffic_zones", lastStep.TrafficZones},
		{"post_analyze", lastStep.PostAnalyze},
	}
	fmt.Fprintf(w, "# HELP civic_step_phase_last_ms Duration of each simulation phase in the last tick (ms).\n# TYPE civic_step_phase_last_ms gauge\n")
	for _, p := range stepPhases {
		fmt.Fprintf(w, "civic_step_phase_last_ms{phase=\"%s\"} %.3f\n", p.name, ms(p.dur))
	}
	fmt.Fprintf(w, "# HELP civic_step_phase_seconds_total Cumulative time spent in each simulation phase (seconds).\n# TYPE civic_step_phase_seconds_total counter\n")
	for _, p := range stepPhases {
		fmt.Fprintf(w, "civic_step_phase_seconds_total{phase=\"%s\"} %.6f\n", p.name, stepTotals[p.name])
	}

	fmt.Fprintf(w, "# HELP civic_analyze_phase_last_ms Duration of each analyzeInternal sub-phase in the last analysis (ms).\n# TYPE civic_analyze_phase_last_ms gauge\n")
	fmt.Fprintf(w, "civic_analyze_phase_last_ms{phase=\"road_components\"} %.3f\n", ms(lastAnalyze.RoadComponents))
	fmt.Fprintf(w, "civic_analyze_phase_last_ms{phase=\"utilities\"} %.3f\n", ms(lastAnalyze.Utilities))
	fmt.Fprintf(w, "civic_analyze_phase_last_ms{phase=\"pollution\"} %.3f\n", ms(lastAnalyze.Pollution))
	fmt.Fprintf(w, "civic_analyze_phase_last_ms{phase=\"other\"} %.3f\n", ms(lastAnalyze.Other))

	fmt.Fprintf(w, "# HELP civic_server_publish_last_ms Duration of the last snapshot marshal + gzip publish (ms).\n# TYPE civic_server_publish_last_ms gauge\ncivic_server_publish_last_ms %.3f\n", lastPublishMS)
	fmt.Fprintf(w, "# HELP civic_server_persist_last_ms Duration of the last durable disk persist (ms).\n# TYPE civic_server_persist_last_ms gauge\ncivic_server_persist_last_ms %.3f\n", lastPersistMS)
	fmt.Fprintf(w, "# HELP civic_snapshot_bytes Raw JSON snapshot size in bytes.\n# TYPE civic_snapshot_bytes gauge\ncivic_snapshot_bytes %d\n", snapshotBytes)
	fmt.Fprintf(w, "# HELP civic_snapshot_gzip_bytes Gzipped JSON snapshot size in bytes.\n# TYPE civic_snapshot_gzip_bytes gauge\ncivic_snapshot_gzip_bytes %d\n", snapshotGzip)

	if len(cmdCounts) > 0 {
		fmt.Fprintf(w, "# HELP civic_commands_total Total commands processed by type and status.\n# TYPE civic_commands_total counter\n")
		keys := make([]commandKey, 0, len(cmdCounts))
		for k := range cmdCounts {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].cmdType != keys[j].cmdType {
				return keys[i].cmdType < keys[j].cmdType
			}
			return !keys[i].ok && keys[j].ok
		})
		for _, k := range keys {
			fmt.Fprintf(w, "civic_commands_total{type=\"%s\",ok=\"%t\"} %d\n", k.cmdType, k.ok, cmdCounts[k])
		}
	}

	if pub != nil && pub.worldObj != nil {
		world := pub.worldObj
		analysis := pub.analysisObj
		pausedVal := 0
		if pub.paused {
			pausedVal = 1
		}
		fmt.Fprintf(w, "# HELP civic_world_map_size Current square-grid map dimension (cells per side).\n# TYPE civic_world_map_size gauge\ncivic_world_map_size %d\n", world.Size)
		fmt.Fprintf(w, "# HELP civic_world_cells Current total map cells.\n# TYPE civic_world_cells gauge\ncivic_world_cells %d\n", world.CellCount())
		fmt.Fprintf(w, "# HELP civic_world_active_chunks Current allocated 32x32 spatial chunks.\n# TYPE civic_world_active_chunks gauge\ncivic_world_active_chunks %d\n", world.ActiveChunkCount())
		fmt.Fprintf(w, "# HELP civic_world_month Current simulated month.\n# TYPE civic_world_month gauge\ncivic_world_month %d\n", world.Month)
		fmt.Fprintf(w, "# HELP civic_world_revision Current published state revision.\n# TYPE civic_world_revision gauge\ncivic_world_revision %d\n", pub.revision)
		fmt.Fprintf(w, "# HELP civic_world_paused Whether simulation clock is paused (1=paused, 0=running).\n# TYPE civic_world_paused gauge\ncivic_world_paused %d\n", pausedVal)
		fmt.Fprintf(w, "# HELP civic_world_speed Current simulation speed multiplier.\n# TYPE civic_world_speed gauge\ncivic_world_speed %d\n", pub.speed)
		fmt.Fprintf(w, "# HELP civic_city_population Current city population.\n# TYPE civic_city_population gauge\ncivic_city_population %d\n", world.Population)
		if !math.IsNaN(world.Money) && !math.IsInf(world.Money, 0) {
			fmt.Fprintf(w, "# HELP civic_city_money Current city treasury balance.\n# TYPE civic_city_money gauge\ncivic_city_money %.2f\n", world.Money)
		}
		fmt.Fprintf(w, "# HELP civic_city_goods_stocks Active located goods stock lots.\n# TYPE civic_city_goods_stocks gauge\ncivic_city_goods_stocks %d\n", len(world.GoodsStocks))
		immQueue := 0
		if world.Immigration != nil {
			for _, q := range world.Immigration.Queue {
				immQueue += q.Outside + q.Waiting
			}
		}
		fmt.Fprintf(w, "# HELP civic_city_immigration_queue Pending immigration applicants.\n# TYPE civic_city_immigration_queue gauge\ncivic_city_immigration_queue %d\n", immQueue)
		backlog := 0.0
		if world.Traffic != nil {
			for _, q := range world.Traffic.Queues {
				backlog += q.Load.units()
			}
		}
		fmt.Fprintf(w, "# HELP civic_city_traffic_backlog_units Persistent road congestion backlog units.\n# TYPE civic_city_traffic_backlog_units gauge\ncivic_city_traffic_backlog_units %.2f\n", backlog)
		if analysis != nil {
			fmt.Fprintf(w, "# HELP civic_city_active_buildings Operational buildings count.\n# TYPE civic_city_active_buildings gauge\ncivic_city_active_buildings %d\n", analysis.Active)
			fmt.Fprintf(w, "# HELP civic_city_transit_lines Active passenger transit lines.\n# TYPE civic_city_transit_lines gauge\ncivic_city_transit_lines %d\n", len(analysis.Lines))
		}
	}

	fmt.Fprintf(w, "# HELP civic_runtime_heap_alloc_bytes Live Go heap bytes allocated.\n# TYPE civic_runtime_heap_alloc_bytes gauge\ncivic_runtime_heap_alloc_bytes %d\n", mem.HeapAlloc)
	fmt.Fprintf(w, "# HELP civic_runtime_heap_inuse_bytes Go heap bytes in use.\n# TYPE civic_runtime_heap_inuse_bytes gauge\ncivic_runtime_heap_inuse_bytes %d\n", mem.HeapInuse)
	fmt.Fprintf(w, "# HELP civic_runtime_total_alloc_bytes Cumulative Go bytes allocated.\n# TYPE civic_runtime_total_alloc_bytes counter\ncivic_runtime_total_alloc_bytes %d\n", mem.TotalAlloc)
	fmt.Fprintf(w, "# HELP civic_runtime_mallocs_total Cumulative Go heap object allocations.\n# TYPE civic_runtime_mallocs_total counter\ncivic_runtime_mallocs_total %d\n", mem.Mallocs)
	fmt.Fprintf(w, "# HELP civic_runtime_gc_runs_total Completed Go GC cycles.\n# TYPE civic_runtime_gc_runs_total counter\ncivic_runtime_gc_runs_total %d\n", mem.NumGC)
	fmt.Fprintf(w, "# HELP civic_runtime_gc_pause_seconds_total Cumulative Go GC stop-the-world pause time in seconds.\n# TYPE civic_runtime_gc_pause_seconds_total counter\ncivic_runtime_gc_pause_seconds_total %.6f\n", float64(mem.PauseTotalNs)/1e9)
	fmt.Fprintf(w, "# HELP civic_runtime_goroutines Current Go goroutines count.\n# TYPE civic_runtime_goroutines gauge\ncivic_runtime_goroutines %d\n", runtime.NumGoroutine())
}
