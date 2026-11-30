package main

import (
	"math"
	"math/rand"
	"testing"
)

// An independent Edmonds-Karp oracle checks residual flow, including reopening
// a network after new capacity is added between utility-priority passes.
func oracleMaxFlow(capacity [][]float64, source, sink int) float64 {
	n := len(capacity)
	residual := make([][]float64, n)
	for i := range residual {
		residual[i] = append([]float64{}, capacity[i]...)
	}
	total := 0.0
	for {
		parent := make([]int, n)
		for i := range parent {
			parent[i] = -1
		}
		parent[source] = source
		queue := []int{source}
		for q := 0; q < len(queue) && parent[sink] < 0; q++ {
			for v, c := range residual[queue[q]] {
				if c > 1e-8 && parent[v] < 0 {
					parent[v] = queue[q]
					queue = append(queue, v)
				}
			}
		}
		if parent[sink] < 0 {
			return total
		}
		amount := math.Inf(1)
		for v := sink; v != source; v = parent[v] {
			amount = math.Min(amount, residual[parent[v]][v])
		}
		for v := sink; v != source; v = parent[v] {
			u := parent[v]
			residual[u][v] -= amount
			residual[v][u] += amount
		}
		total += amount
	}
}
func TestUtilityFlowMatchesIndependentOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(902104))
	for scenario := 0; scenario < 128; scenario++ {
		n := 4 + rng.Intn(10)
		f := &flowGraph{}
		capacity := make([][]float64, n)
		for i := 0; i < n; i++ {
			f.node()
			capacity[i] = make([]float64, n)
		}
		type originalEdge struct {
			from, to, index int
			capacity        float64
		}
		originals := []originalEdge{}
		add := func(from, to int, amount float64) {
			e := f.edge(from, to, amount)
			capacity[from][to] += amount
			originals = append(originals, originalEdge{from, to, e, amount})
		}
		for from := 0; from < n; from++ {
			for to := 0; to < n; to++ {
				if from != to && rng.Intn(4) == 0 {
					add(from, to, float64(1+rng.Intn(50))/10)
				}
			}
		}
		got := f.max(0, n-1)
		want := oracleMaxFlow(capacity, 0, n-1)
		if math.Abs(got-want) > 1e-7 {
			t.Fatalf("scenario %d: flow %g, oracle %g", scenario, got, want)
		}
		// Parallel source edges exercise continuation through the existing residual graph.
		add(0, 1, 2.7)
		add(1, n-1, 1.3)
		got += f.max(0, n-1)
		want = oracleMaxFlow(capacity, 0, n-1)
		if math.Abs(got-want) > 1e-7 {
			t.Fatalf("scenario %d after reopening: flow %g, oracle %g", scenario, got, want)
		}
		balance := make([]float64, n)
		for _, e := range originals {
			flow := e.capacity - f.capacity[e.index]
			if flow < -1e-7 || flow > e.capacity+1e-7 {
				t.Fatalf("scenario %d: edge capacity violation", scenario)
			}
			balance[e.from] -= flow
			balance[e.to] += flow
		}
		for node, net := range balance {
			expected := 0.0
			if node == 0 {
				expected = -got
			}
			if node == n-1 {
				expected = got
			}
			if math.Abs(net-expected) > 1e-7 {
				t.Fatalf("scenario %d: node %d net flow %g, expected %g", scenario, node, net, expected)
			}
		}
	}
}

func TestUtilityFlowSharedTrunkAndReopenedConsumers(t *testing.T) {
	const trunk = 64
	const consumers = 64
	const sink = trunk + consumers + 1
	f := &flowGraph{}
	for i := 0; i <= sink; i++ {
		f.node()
	}
	for i := 0; i < trunk; i++ {
		f.edge(i, i+1, 96.5)
	}
	for i := 0; i < consumers; i++ {
		leaf := trunk + 1 + i
		f.edge(trunk, leaf, 1.1)
		f.edge(leaf, sink, .7)
	}
	closeNumber(t, f.max(0, sink), float64(consumers)*.7)
	for i := 0; i < consumers; i++ {
		f.edge(trunk+1+i, sink, .3)
	}
	closeNumber(t, f.max(0, sink), float64(consumers)*.3)
	closeNumber(t, f.max(0, sink), 0)
}
