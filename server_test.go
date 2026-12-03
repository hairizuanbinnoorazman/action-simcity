package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var testIDs atomic.Uint64

func stateOf(t *testing.T, e *Engine) Snapshot {
	t.Helper()
	var s Snapshot
	if err := json.Unmarshal(e.view.Load().json, &s); err != nil {
		t.Fatal(err)
	}
	return s
}
func doCommand(t *testing.T, e *Engine, c Command) commandReply {
	t.Helper()
	if c.RequestID == "" {
		c.RequestID = fmt.Sprintf("test-%d", testIDs.Add(1))
	}
	if c.ExpectedRevision == nil {
		n := stateOf(t, e).Runtime.Revision
		c.ExpectedRevision = &n
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := e.Do(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func newEngineTest(t *testing.T, dir string) *Engine {
	t.Helper()
	e, err := NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func TestCommandsAreAuthoritativeAndIdempotent(t *testing.T) {
	e := newEngineTest(t, t.TempDir())
	defer e.Close()
	cmd := Command{Type: "build", RequestID: "same-build", Placements: []Placement{{21, 64, "road"}}}
	r := doCommand(t, e, cmd)
	if !r.OK {
		t.Fatal(r.Reason)
	}
	money := stateOf(t, e).World.Money
	if !doCommand(t, e, cmd).OK {
		t.Fatal("duplicate failed")
	}
	closeNumber(t, stateOf(t, e).World.Money, money)
	r = doCommand(t, e, Command{Type: "policy", Field: "money", Value: 1e9})
	if r.OK {
		t.Fatal("client could set treasury")
	}
	closeNumber(t, stateOf(t, e).World.Money, money)
	rev := uint64(0)
	r = doCommand(t, e, Command{Type: "reset", ExpectedRevision: &rev})
	if r.Status != 409 {
		t.Fatal("stale destructive command accepted")
	}
}
func TestServerPersistenceCheckpointAndReceiptSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() {
		if e != nil {
			e.Close()
		}
	}()
	original := Command{Type: "build", RequestID: "durable-command", Placements: []Placement{{21, 64, "road"}}}
	if !doCommand(t, e, original).OK {
		t.Fatal("build failed")
	}
	if !doCommand(t, e, Command{Type: "save"}).OK {
		t.Fatal("checkpoint failed")
	}
	doCommand(t, e, Command{Type: "step"})
	month := stateOf(t, e).World.Month
	money := stateOf(t, e).World.Money
	e.Close()
	e = nil
	var err error
	e, err = NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := stateOf(t, e)
	if s.World.Month != month || !s.Runtime.Paused {
		t.Fatal("restart lost state or resumed unexpectedly")
	}
	closeNumber(t, s.World.Money, money)
	doCommand(t, e, original)
	closeNumber(t, stateOf(t, e).World.Money, money)
	if !doCommand(t, e, Command{Type: "load"}).OK || stateOf(t, e).World.Month != 0 {
		t.Fatal("manual checkpoint did not restore")
	}
}
func TestOneOwnerPerSaveDirectory(t *testing.T) {
	dir := t.TempDir()
	first := newEngineTest(t, dir)
	if second, err := NewEngine(dir); err == nil {
		second.Close()
		first.Close()
		t.Fatal("two servers own the same save directory")
	}
	first.Close()
	second := newEngineTest(t, dir)
	second.Close()
}
func TestPersistenceFailureRollsBackCommand(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer e.Close()
	before := stateOf(t, e)
	path := filepath.Join(dir, "live.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	r := doCommand(t, e, Command{Type: "build", Placements: []Placement{{21, 64, "road"}}})
	if r.OK || r.Status != 500 {
		t.Fatal("persistence failure reported success")
	}
	after := stateOf(t, e)
	closeNumber(t, after.World.Money, before.World.Money)
	if after.Runtime.Revision != before.Runtime.Revision || after.World.Tiles[21+64*Size].Road != "" {
		t.Fatal("failed command mutated committed city")
	}
}
func TestConcurrentDispatchCannotOverspendStock(t *testing.T) {
	e := newEngineTest(t, "")
	defer e.Close()
	w := starter(t)
	w.Food = 25
	w.FoodStocks = nil
	raw, _ := json.Marshal(w)
	if !doCommand(t, e, Command{Type: "import", Data: raw}).OK {
		t.Fatal("import failed")
	}
	var wg sync.WaitGroup
	results := make(chan commandReply, 2)
	for n := 0; n < 2; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			r, err := e.Do(context.Background(), Command{Type: "dispatch", RequestID: fmt.Sprintf("race-%d", n), To: "Harbor", Resource: "food", Amount: 20})
			if err != nil {
				results <- commandReply{}
				return
			}
			results <- r
		}(n)
	}
	wg.Wait()
	close(results)
	ok := 0
	for r := range results {
		if r.OK {
			ok++
		}
	}
	s := stateOf(t, e)
	if ok != 1 || s.World.Food != 5 || len(s.World.Shipments) != 1 {
		t.Fatal("concurrent commands duplicated or overspent resources")
	}
}
func TestServerClockRunsWithoutBrowserClients(t *testing.T) {
	e := newEngineTest(t, "")
	defer e.Close()
	doCommand(t, e, Command{Type: "speed", Speed: 4})
	paused := false
	if !doCommand(t, e, Command{Type: "run", Paused: &paused}).OK {
		t.Fatal("run rejected")
	}
	deadline := time.Now().Add(3 * time.Second)
	for stateOf(t, e).World.Month == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	paused = true
	doCommand(t, e, Command{Type: "run", Paused: &paused})
	if stateOf(t, e).World.Month < 1 {
		t.Fatal("clock required browser input")
	}
}
func TestHTTPStateSharedAndBrowserEngineNotServed(t *testing.T) {
	e := newEngineTest(t, t.TempDir())
	defer e.Close()
	server := httptest.NewServer(e.Handler())
	defer server.Close()
	post := func(c Command) *http.Response {
		body, _ := json.Marshal(c)
		request, _ := http.NewRequest("POST", server.URL+"/api/command", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	response := post(Command{Type: "build", RequestID: "http-build", Placements: []Placement{{21, 64, "road"}}})
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal("HTTP build failed")
	}
	for n := 0; n < 2; n++ {
		client := &http.Client{}
		response, err := client.Get(server.URL + "/api/state")
		if err != nil {
			t.Fatal(err)
		}
		var s Snapshot
		if err = json.NewDecoder(response.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if s.World.Tiles[21+64*Size].Road != "road" || s.Runtime.Backend != "go" {
			t.Fatal("clients do not share server state")
		}
	}
	response, err := server.Client().Get(server.URL + "/game/engine.mjs")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 404 {
		t.Fatal("browser simulation still served")
	}
	request, _ := http.NewRequest("POST", server.URL+"/api/command", bytes.NewBufferString(`{"type":"policy","requestId":"injection","field":"money","value":9999,"world":{}}`))
	request.Header.Set("Content-Type", "application/json")
	response, err = server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != 400 {
		t.Fatal("unknown world mutation accepted")
	}
	request, _ = http.NewRequest("POST", server.URL+"/api/command", bytes.NewBufferString(`{"type":"step","requestId":"foreign"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://other.example")
	response, err = server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatal("foreign origin command accepted")
	}
}
func TestInvalidImportDoesNotReplaceCity(t *testing.T) {
	e := newEngineTest(t, "")
	defer e.Close()
	before := stateOf(t, e)
	r := doCommand(t, e, Command{Type: "import", Data: json.RawMessage(`{"version":1,"tiles":[]}`)})
	if r.OK {
		t.Fatal("bad import accepted")
	}
	after := stateOf(t, e)
	if after.Runtime.Revision != before.Runtime.Revision || after.World.Money != before.World.Money {
		t.Fatal("bad import changed state")
	}
}
func TestServerInstanceChangesInvalidateOldSnapshotCache(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	old := e.instance
	e.Close()
	e = newEngineTest(t, dir)
	defer e.Close()
	if e.instance == old {
		t.Fatal("server generation reused")
	}
	server := httptest.NewServer(e.Handler())
	defer server.Close()
	revision := stateOf(t, e).Runtime.Revision
	for _, c := range []struct {
		instance string
		status   int
	}{{old, 200}, {e.instance, 204}} {
		response, err := server.Client().Get(fmt.Sprintf("%s/api/state?since=%d&instance=%s", server.URL, revision, c.instance))
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != c.status {
			t.Fatal("snapshot generation cache mismatch")
		}
	}
}
