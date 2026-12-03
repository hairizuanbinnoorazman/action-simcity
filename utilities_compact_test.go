package main

import "testing"

func TestUtilityFlowIndicesBeyondSixteenBits(t *testing.T) {
	f := &flowGraph{}
	for i := 0; i < 70003; i++ {
		f.node()
	}
	// Make the live edge IDs exceed 16 bits as well as their endpoint IDs.
	for i := 0; i < 35000; i++ {
		f.edge(10, 11, 0)
	}
	const source, mid, sink = 65537, 70000, 70002
	f.edge(source, mid, 4.5)
	f.edge(mid, sink, 3)
	closeNumber(t, f.max(source, sink), 3)
	f.edge(source, sink, .75)
	closeNumber(t, f.max(source, sink), .75)
	f.edge(mid, sink, 1)
	closeNumber(t, f.max(source, sink), 1)
	closeNumber(t, f.max(source, sink), 0)
}
