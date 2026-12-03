package main

import (
	"encoding/json"
	"os"
	"runtime/pprof"
	"testing"
)

// Fixed iteration counts make before/after profiles comparable on the same city.
// This excludes HTTP, persistence, rendering and civic-heavy workloads.
func BenchmarkDenseStep(b *testing.B) {
	benchmarkStepWorld(b, DenseWorld(), false)
}

func BenchmarkLargeDenseStep(b *testing.B) { benchmarkStepWorld(b, denseWorld(256), false) }

func BenchmarkXL512DenseStep(b *testing.B) { benchmarkStepWorld(b, denseWorld(512), false) }

// Live-engine ticks reuse the prior published Analysis via StepWithAnalysis.
func BenchmarkLiveDense128Step(b *testing.B) { benchmarkLiveStepWorld(b, denseWorld(128)) }
func BenchmarkLiveDense256Step(b *testing.B) { benchmarkLiveStepWorld(b, denseWorld(256)) }
func BenchmarkLiveDense512Step(b *testing.B) { benchmarkLiveStepWorld(b, denseWorld(512)) }

// Sparse large-map scale-invariance ladder: identical 128×128 urban core (~8,100 buildings)
// placed on 1024, 2048, 4096, 8192, and 16384 square grids (up to 268.4M total cells).
func BenchmarkLiveSparse1024Core128(b *testing.B)  { benchmarkLiveStepWorld(b, districtWorld(1024, 128)) }
func BenchmarkLiveSparse2048Core128(b *testing.B)  { benchmarkLiveStepWorld(b, districtWorld(2048, 128)) }
func BenchmarkLiveSparse4096Core128(b *testing.B)  { benchmarkLiveStepWorld(b, districtWorld(4096, 128)) }
func BenchmarkLiveSparse8192Core128(b *testing.B)  { benchmarkLiveStepWorld(b, districtWorld(8192, 128)) }
func BenchmarkLiveSparse16384Core128(b *testing.B) { benchmarkLiveStepWorld(b, districtWorld(16384, 128)) }

// Sparse metropolis stress tests: 256×256 active urban core (~32,500 buildings) on 1024..16384 maps.
func BenchmarkLiveSparse1024Core256(b *testing.B)  { benchmarkLiveStepWorld(b, districtWorld(1024, 256)) }
func BenchmarkLiveSparse4096Core256(b *testing.B)  { benchmarkLiveStepWorld(b, districtWorld(4096, 256)) }
func BenchmarkLiveSparse16384Core256(b *testing.B) { benchmarkLiveStepWorld(b, districtWorld(16384, 256)) }

func benchmarkLiveStepWorld(b *testing.B, w *World) {
	a := Analyze(w)
	for i := 0; i < 3; i++ {
		a = StepWithAnalysis(w, a)
	}
	var profile *os.File
	if path := os.Getenv("CITY_BENCHMARK_TIMED_CPU"); path != "" {
		var err error
		profile, err = os.Create(path)
		if err != nil {
			b.Fatal(err)
		}
		if err = pprof.StartCPUProfile(profile); err != nil {
			profile.Close()
			b.Fatal(err)
		}
		defer func() {
			if profile != nil {
				pprof.StopCPUProfile()
				profile.Close()
			}
		}()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a = StepWithAnalysis(w, a)
	}
	b.StopTimer()
	if profile != nil {
		pprof.StopCPUProfile()
		if err := profile.Close(); err != nil {
			b.Fatal(err)
		}
		profile = nil
	}
	b.ReportMetric(float64(w.ActiveChunkCount()), "chunks")
	finishBenchmarkWorld(b, w, false)
}

func BenchmarkDenseTransitStep(b *testing.B) { benchmarkStepWorld(b, DenseTransitWorld(), true) }

// First-update routing includes initial immigration bookings, which warm-up
// intentionally excludes from the steady benchmarks. Fixture creation is untimed.
func BenchmarkDenseFirstStep(b *testing.B)        { benchmarkFirstStep(b, DenseWorld, false) }
func BenchmarkDenseTransitFirstStep(b *testing.B) { benchmarkFirstStep(b, DenseTransitWorld, true) }
func benchmarkFirstStep(b *testing.B, create func() *World, requireTransit bool) {
	b.StopTimer()
	b.ReportAllocs()
	var w *World
	for n := 0; n < b.N; n++ {
		w = create()
		b.StartTimer()
		Step(w)
		b.StopTimer()
	}
	finishBenchmarkWorld(b, w, requireTransit)
}

func benchmarkStepWorld(b *testing.B, w *World, requireTransit bool) {
	for i := 0; i < 3; i++ {
		Step(w)
	}
	var profile *os.File
	if path := os.Getenv("CITY_BENCHMARK_TIMED_CPU"); path != "" {
		var err error
		profile, err = os.Create(path)
		if err != nil {
			b.Fatal(err)
		}
		if err = pprof.StartCPUProfile(profile); err != nil {
			profile.Close()
			b.Fatal(err)
		}
		defer func() {
			if profile != nil {
				pprof.StopCPUProfile()
				profile.Close()
			}
		}()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Step(w)
	}
	b.StopTimer()
	if profile != nil {
		pprof.StopCPUProfile()
		if err := profile.Close(); err != nil {
			b.Fatal(err)
		}
		profile = nil
	}
	finishBenchmarkWorld(b, w, requireTransit)
}

func finishBenchmarkWorld(b *testing.B, w *World, requireTransit bool) {
	if requireTransit && (w.Last.Transport == nil || len(w.Last.Transport.Lines) == 0) {
		b.Fatal("dense transit fixture lost its service")
	}
	b.ReportMetric(float64(Population(w)), "residents")
	if w.Last.Transport != nil {
		b.ReportMetric(float64(len(w.Last.Transport.Lines)), "lines")
	}
	if path := os.Getenv("CITY_BENCHMARK_SAVE"); path != "" {
		if err := ValidateWorld(w); err != nil {
			b.Fatal(err)
		}
		data, err := json.Marshal(w)
		if err != nil {
			b.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			b.Fatal(err)
		}
	}
}
