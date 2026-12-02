package main

import (
	"reflect"
	"testing"
)

func TestUtilityWorkspaceResetsLayersAndDetachesResults(t *testing.T) {
	w := NewWorld()
	put(t, w, 18, 63, "power")
	put(t, w, 20, 63, "home")
	source, home := 63*Size+18, 63*Size+20
	workspace := &utilityWorkspace{}
	first := solveUtility(w, "cable", []supply{{source, 6, false}}, []demand{{home, 3, 0}}, nil, workspace)
	closeNumber(t, first.delivered[home], 3)
	expected := flowResult{copyMap(first.delivered), copyMap(first.supplied), copyMap(first.used)}
	// A pipe-only break must not inherit the previous cable graph's connection.
	SetUtility(&w.Tiles[64*Size+19], "pipe", 0)
	water := solveUtility(w, "pipe", []supply{{source, 6, false}}, []demand{{home, 3, 0}}, nil, workspace)
	closeNumber(t, water.delivered[home], 0)
	empty := solveUtility(w, "pipe", nil, []demand{{home, 3, 0}}, nil, workspace)
	if len(empty.delivered) != 0 {
		t.Fatal("empty solve inherited prior service")
	}
	// Growing the graph after an empty solve must reset all residual edges too.
	put(t, w, 21, 64, "road")
	put(t, w, 21, 63, "home")
	other := 63*Size + 21
	grown := solveUtility(w, "cable", []supply{{source, 6, false}}, []demand{{home, 3, 0}, {other, 3, 0}}, nil, workspace)
	closeNumber(t, grown.delivered[home], 3)
	closeNumber(t, grown.delivered[other], 3)
	reverse := solveUtility(w, "sewer", []supply{{home, 2, false}}, []demand{{source, 1, 0}}, nil, workspace)
	closeNumber(t, reverse.delivered[source], 1)
	if len(reverse.delivered) != 1 || len(reverse.supplied) != 1 {
		t.Fatal("old endpoints survived workspace reset")
	}
	if !reflect.DeepEqual(first, expected) {
		t.Fatal("later utility flows mutated an earlier result")
	}
}
