package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Runtime struct {
	Instance      string  `json:"instance"`
	Paused        bool    `json:"paused"`
	Speed         int     `json:"speed"`
	Revision      uint64  `json:"revision"`
	Backend       string  `json:"backend"`
	TickMS        float64 `json:"tickMs"`
	HasCheckpoint bool    `json:"hasCheckpoint"`
	Error         string  `json:"error,omitempty"`
}
type Snapshot struct {
	World    *World    `json:"world"`
	Analysis *Analysis `json:"analysis"`
	Runtime  Runtime   `json:"runtime"`
}
type published struct {
	json, gzip  []byte
	worldOnce   sync.Once
	world       []byte
	worldObj    *World
	analysisObj *Analysis
	revision    uint64
	paused      bool
	speed       int
}

func (p *published) exportWorld() []byte {
	p.worldOnce.Do(func() {
		p.world, _ = json.Marshal(p.worldObj)
	})
	return p.world
}

type Placement struct {
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Tool string `json:"tool"`
}
type Command struct {
	Stops            []int           `json:"stops,omitempty"`
	MapSize          int             `json:"mapSize,omitempty"`
	Density          int             `json:"density,omitempty"`
	Type             string          `json:"type"`
	RequestID        string          `json:"requestId"`
	ExpectedRevision *uint64         `json:"expectedRevision,omitempty"`
	Placements       []Placement     `json:"placements,omitempty"`
	ID               string          `json:"id,omitempty"`
	Fleet            int             `json:"fleet,omitempty"`
	Fare             int             `json:"fare,omitempty"`
	Service          string          `json:"service,omitempty"`
	Field            string          `json:"field,omitempty"`
	Value            float64         `json:"value,omitempty"`
	To               string          `json:"to,omitempty"`
	Resource         string          `json:"resource,omitempty"`
	Amount           float64         `json:"amount,omitempty"`
	Paused           *bool           `json:"paused,omitempty"`
	Speed            int             `json:"speed,omitempty"`
	Data             json.RawMessage `json:"data,omitempty"`
	X                int             `json:"x,omitempty"`
	Y                int             `json:"y,omitempty"`
	Radius           int             `json:"radius,omitempty"`
	Tool             string          `json:"tool,omitempty"`
	TargetElevation  int             `json:"targetElevation,omitempty"`
	Tile             int             `json:"tile,omitempty"`
	Action           string          `json:"action,omitempty"`
}
type Receipt struct {
	ID       string `json:"id"`
	OK       bool   `json:"ok"`
	Reason   string `json:"reason"`
	Revision uint64 `json:"revision"`
}
type liveDisk struct {
	World    *World    `json:"world"`
	Runtime  Runtime   `json:"runtime"`
	Receipts []Receipt `json:"receipts"`
}
type commandReply struct {
	Result
	State  json.RawMessage `json:"state"`
	Status int             `json:"-"`
}
type request struct {
	command Command
	reply   chan commandReply
}
type Engine struct {
	instance   string
	storeLock  *os.File
	requests   chan request
	stop, done chan struct{}
	view       atomic.Pointer[published]
	dir        string
	world      *World
	analysis   *Analysis
	runtime    Runtime
	receipts   map[string]Receipt
	order      []Receipt
	lastTick   time.Time
	metrics    *engineMetrics
}

func NewEngine(dir string) (*Engine, error) {
	e := &Engine{requests: make(chan request, 128), stop: make(chan struct{}), done: make(chan struct{}), dir: dir, world: NewWorld(), runtime: Runtime{Paused: true, Speed: 1, Revision: 1, Backend: "go"}, receipts: map[string]Receipt{}, order: []Receipt{}, lastTick: time.Now(), metrics: newEngineMetrics()}
	var seed [16]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	e.instance = hex.EncodeToString(seed[:])
	e.runtime.Instance = e.instance
	lock, lockErr := lockDirectory(dir)
	if lockErr != nil {
		return nil, lockErr
	}
	e.storeLock = lock
	started := false
	defer func() {
		if !started {
			unlockDirectory(e.storeLock)
		}
	}()
	if dir != "" {
		data, err := os.ReadFile(filepath.Join(dir, "live.json"))
		if err == nil {
			var disk liveDisk
			if err = json.Unmarshal(data, &disk); err != nil {
				return nil, fmt.Errorf("read server state: %w", err)
			}
			if disk.World == nil {
				return nil, errors.New("server state has no world")
			}
			if err = ValidateWorld(disk.World); err != nil {
				return nil, err
			}
			e.world = disk.World
			e.runtime.Revision = disk.Runtime.Revision + 1
			if disk.Runtime.Speed == 1 || disk.Runtime.Speed == 2 || disk.Runtime.Speed == 4 {
				e.runtime.Speed = disk.Runtime.Speed
			}
			if len(disk.Receipts) > 256 {
				disk.Receipts = disk.Receipts[len(disk.Receipts)-256:]
			}
			for _, r := range disk.Receipts {
				e.receipts[r.ID] = r
			}
			e.order = disk.Receipts
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(dir, "checkpoint.json")); err == nil {
			e.runtime.HasCheckpoint = true
		}
	}
	e.analysis = Analyze(e.world)
	if err := e.persist(e.world, e.runtime, e.order); err != nil {
		return nil, err
	}
	if err := e.publish(); err != nil {
		return nil, err
	}
	go e.loop()
	started = true
	return e, nil
}
func (e *Engine) Close() { close(e.stop); <-e.done; unlockDirectory(e.storeLock) }
func (e *Engine) persist(w *World, r Runtime, receipts []Receipt) error {
	if e.dir == "" {
		return nil
	}
	started := time.Now()
	data, err := json.Marshal(liveDisk{w, r, receipts})
	if err != nil {
		return err
	}
	err = atomicWrite(filepath.Join(e.dir, "live.json"), data)
	if err == nil {
		e.metrics.recordPersist(time.Since(started))
	}
	return err
}
func (e *Engine) publish() error {
	started := time.Now()
	raw, err := json.Marshal(Snapshot{e.world, e.analysis, e.runtime})
	if err != nil {
		return err
	}
	var compressed bytes.Buffer
	z, _ := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if _, err = z.Write(raw); err != nil {
		return err
	}
	if err = z.Close(); err != nil {
		return err
	}
	gz := compressed.Bytes()
	e.view.Store(&published{json: raw, gzip: gz, worldObj: e.world, analysisObj: e.analysis, revision: e.runtime.Revision, paused: e.runtime.Paused, speed: e.runtime.Speed})
	e.metrics.recordPublish(time.Since(started), len(raw), len(gz))
	return nil
}
func (e *Engine) loop() {
	defer close(e.done)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-e.stop:
			return
		case req := <-e.requests:
			req.reply <- e.execute(req.command)
		case now := <-ticker.C:
			if !e.runtime.Paused && now.Sub(e.lastTick) >= 1800*time.Millisecond/time.Duration(e.runtime.Speed) {
				e.tick()
				e.lastTick = time.Now()
			}
		}
	}
}
func (e *Engine) tick() {
	next := e.world.Clone()
	started := time.Now()
	var st stepTimings
	analysis := stepWithTimings(next, e.analysis, &st)
	elapsed := time.Since(started)
	runtime := e.runtime
	if err := ValidateWorld(next); err != nil {
		e.runtime.Paused = true
		e.runtime.Error = "Simulation paused: an internal state check failed; previous city retained."
		e.runtime.Revision++
		_ = e.publish()
		return
	}
	runtime.Revision++
	runtime.TickMS = float64(elapsed.Microseconds()) / 1000
	runtime.Error = ""
	if err := e.persist(next, runtime, e.order); err != nil {
		e.runtime.Paused = true
		e.runtime.Error = "Simulation paused: server could not persist the update."
		e.runtime.Revision++
		_ = e.publish()
		return
	}
	e.world, e.analysis, e.runtime = next, analysis, runtime
	e.metrics.recordTick(elapsed, st)
	_ = e.publish()
}
func (e *Engine) execute(cmd Command) commandReply {
	cmdStart := time.Now()
	reply := func(r Result, status int) commandReply {
		e.metrics.recordCommand(cmd.Type, r.OK, time.Since(cmdStart))
		return commandReply{r, json.RawMessage(e.view.Load().json), status}
	}
	if len(cmd.RequestID) < 1 || len(cmd.RequestID) > 128 {
		return reply(failure("A request id is required."), 400)
	}
	if receipt, ok := e.receipts[cmd.RequestID]; ok {
		return reply(Result{receipt.OK, receipt.Reason}, 200)
	}
	if cmd.Type == "reset" || cmd.Type == "import" || cmd.Type == "load" || cmd.Type == "recover" {
		if cmd.ExpectedRevision == nil || *cmd.ExpectedRevision != e.runtime.Revision {
			return reply(failure("The city changed. Review the latest state and retry."), 409)
		}
	}
	next := e.world.Clone()
	runtime := e.runtime
	var analysis *Analysis
	result := failure("Unknown command.")
	stepped := false
	switch cmd.Type {
	case "build":
		if len(cmd.Placements) == 0 || len(cmd.Placements) > 512 {
			return reply(failure("Build batch must contain 1–512 tiles."), 400)
		}
		built, skipped := 0, 0
		allZones, allDezones, noFrontage := true, true, 0
		first := ""
		for _, p := range cmd.Placements {
			kind := catalog.Tools[p.Tool].Kind
			allZones = allZones && kind == "zone"
			allDezones = allDezones && kind == "dezone"
			r := Build(next, p.X, p.Y, p.Tool, cmd.Density)
			if r.OK {
				built++
				if kind == "zone" {
					front := false
					for _, nb := range next.Adjacent(p.Y*next.Size + p.X) {
						if Front(next.TileAt(nb).Road) {
							front = true
							break
						}
					}
					if !front {
						noFrontage++
					}
				}
				result = r
			} else {
				skipped++
				if first == "" {
					first = r.Reason
				}
			}
		}
		if built == 0 {
			if (allZones || allDezones) && len(cmd.Placements) > 1 {
				result = failure(fmt.Sprintf("No zoning changed (%d skipped; example: %s).", skipped, first))
			} else {
				result = failure(first)
			}
		} else if len(cmd.Placements) > 1 {
			verb := "Built"
			if allZones {
				verb = "Zoned"
			}
			if allDezones {
				verb = "Removed zoning from"
			}
			message := fmt.Sprintf("%s %d tiles.", verb, built)
			if skipped > 0 {
				message = fmt.Sprintf("%s %d tiles (%d skipped; example: %s).", verb, built, skipped, first)
			}
			if noFrontage > 0 {
				message += fmt.Sprintf(" %d zoned parcel(s) have no local road frontage and stay vacant until connected.", noFrontage)
			}
			result = success(message)
		}
	case "step":
		started := time.Now()
		var st stepTimings
		analysis = stepWithTimings(next, e.analysis, &st)
		elapsed := time.Since(started)
		runtime.TickMS = float64(elapsed.Microseconds()) / 1000
		e.metrics.recordTick(elapsed, st)
		result = success("Month advanced by the Go server.")
		stepped = true
	case "line-order":
		result = ConfigureLineOrder(next, cmd.ID, cmd.Stops)
	case "line":
		result = ConfigureLine(next, cmd.ID, cmd.Fleet, cmd.Fare)
	case "civic":
		if !finite(cmd.Value) || cmd.Value != float64(int(cmd.Value)) {
			result = failure("Funding must be an integer percentage.")
		} else {
			result = ConfigureCivic(next, cmd.Service, int(cmd.Value))
		}
	case "policy":
		if !finite(cmd.Value) || cmd.Value != float64(int(cmd.Value)) {
			result = failure("Policy must be an integer value.")
			break
		}
		value := int(cmd.Value)
		if cmd.Field == "tax" && value >= 5 && value <= 20 {
			next.Tax = value
			result = success("Residential tax updated.")
		} else if cmd.Field == "funding" && value >= 0 && value <= 500 {
			next.Funding = value
			result = success("Research funding updated.")
		} else if (cmd.Field == "training" || cmd.Field == "relief") && value >= 0 && value <= 300 {
			if next.PolicyPrograms == nil {
				next.PolicyPrograms = map[string]int{}
			}
			next.PolicyPrograms[cmd.Field] = value
			result = success("City program budget updated.")
		} else if cmd.Field == "cleanAir" && value >= 0 && value <= 200 {
			if next.PolicyPrograms == nil {
				next.PolicyPrograms = map[string]int{}
			}
			next.PolicyPrograms[cmd.Field] = value
			result = success("Environmental mitigation budget updated.")
		} else {
			result = failure("Only valid tax, research, environmental and civic program policies can be changed.")
		}
	case "terrain":
		result = ApplyTerrain(next, cmd.X, cmd.Y, cmd.Radius, cmd.Tool, cmd.TargetElevation)
	case "event":
		result = ScheduleEvent(next, e.analysis, cmd.Tile)
	case "cancel_event":
		if !finite(cmd.Value) || cmd.Value != float64(int(cmd.Value)) {
			result = failure("Event ID must be an integer.")
		} else {
			result = CancelEvent(next, int(cmd.Value))
		}
	case "space":
		if !finite(cmd.Value) || cmd.Value != float64(int(cmd.Value)) {
			result = failure("Space parameter must be an integer.")
		} else {
			result = SpaceCommand(next, e.analysis, cmd.Action, int(cmd.Value))
		}
	case "food_import":
		result = OrderFoodImport(next, e.analysis, cmd.Tile, cmd.Amount)
	case "goods_import":
		result = OrderGoodsImport(next, e.analysis, cmd.Tile, cmd.Amount)
	case "cancel_goods_import", "cancel_import":
		if !finite(cmd.Value) || cmd.Value != float64(int(cmd.Value)) {
			result = failure("Import ID must be an integer.")
		} else {
			result = CancelGoodsImport(next, int(cmd.Value))
		}
	case "dispatch":
		result = Redirect(next, e.analysis, cmd.To, cmd.Resource, cmd.Amount)
	case "run":
		if cmd.Paused == nil {
			result = failure("Choose a paused/running state.")
		} else {
			runtime.Paused = *cmd.Paused
			result = success("Server simulation state updated.")
		}
	case "speed":
		if cmd.Speed != 1 && cmd.Speed != 2 && cmd.Speed != 4 {
			result = failure("Speed must be 1, 2 or 4.")
		} else {
			runtime.Speed = cmd.Speed
			result = success("Server speed updated.")
		}
	case "save":
		if e.dir == "" {
			result = failure("No server save directory configured.")
			break
		}
		data, err := json.Marshal(next)
		if err == nil {
			err = atomicWrite(filepath.Join(e.dir, "checkpoint.json"), data)
		}
		if err != nil {
			return reply(failure("Server checkpoint could not be written."), 500)
		}
		runtime.HasCheckpoint = true
		result = success("Checkpoint saved on the Go server.")
	case "load", "recover":
		if e.dir == "" {
			result = failure("No server save directory configured.")
			break
		}
		name := "checkpoint.json"
		if cmd.Type == "recover" {
			name = "live.json"
		}
		data, err := os.ReadFile(filepath.Join(e.dir, name))
		if err == nil && cmd.Type == "recover" {
			var disk liveDisk
			err = json.Unmarshal(data, &disk)
			if err == nil {
				data, err = json.Marshal(disk.World)
			}
		}
		if err == nil {
			next, err = LoadWorld(data)
		}
		if err != nil {
			return reply(failure("No valid server save could be loaded."), 200)
		}
		runtime.Paused = true
		result = success("Server save loaded. Simulation paused.")
	case "import":
		var err error
		next, err = LoadWorld(cmd.Data)
		if err != nil {
			return reply(failure("Import rejected: "+err.Error()), 200)
		}
		runtime.Paused = true
		result = success("City imported and validated by the Go server.")
	case "reset":
		size := cmd.MapSize
		if size == 0 {
			size = DefaultMapSize
		}
		if !supportedMapSize(size) {
			result = failure("Choose a supported map size (128, 256, 512, 1024, 2048, 4096, 8192 or 16384).")
			break
		}
		next = newWorld(size)
		runtime.Paused = true
		result = success(fmt.Sprintf("New %d × %d server city ready. Manual checkpoint is retained.", size, size))
	}
	if !result.OK {
		return reply(result, 200)
	}
	if err := ValidateWorld(next); err != nil {
		return reply(failure("Update failed validation; the previous city is unchanged."), 500)
	}
	if analysis == nil {
		var at analyzeTimings
		analysis = analyzeInternalTimed(next, true, &at)
		e.metrics.recordAnalyze(at)
	}
	runtime.Revision++
	runtime.Error = ""
	receipts := append(append([]Receipt{}, e.order...), Receipt{cmd.RequestID, true, result.Reason, runtime.Revision})
	if len(receipts) > 256 {
		receipts = receipts[len(receipts)-256:]
	}
	if err := e.persist(next, runtime, receipts); err != nil {
		return reply(failure("Update was not committed: server persistence failed."), 500)
	}
	e.world, e.analysis, e.runtime, e.order = next, analysis, runtime, receipts
	e.receipts = map[string]Receipt{}
	for _, r := range receipts {
		e.receipts[r.ID] = r
	}
	if stepped || cmd.Type == "run" || cmd.Type == "speed" || cmd.Type == "load" || cmd.Type == "reset" || cmd.Type == "import" {
		e.lastTick = time.Now()
	}
	if err := e.publish(); err != nil {
		return reply(failure("Server snapshot failed."), 500)
	}
	return reply(result, 200)
}
func (e *Engine) Do(ctx context.Context, c Command) (commandReply, error) {
	r := request{c, make(chan commandReply, 1)}
	select {
	case e.requests <- r:
	case <-ctx.Done():
		return commandReply{}, ctx.Err()
	case <-e.done:
		return commandReply{}, errors.New("server stopped")
	}
	select {
	case result := <-r.reply:
		return result, nil
	case <-ctx.Done():
		return commandReply{}, ctx.Err()
	case <-e.done:
		return commandReply{}, errors.New("server stopped")
	}
}
func (e *Engine) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(catalog)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		v := e.view.Load()
		if r.URL.Query().Get("since") == strconv.FormatUint(v.revision, 10) && r.URL.Query().Get("instance") == e.instance {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(v.gzip)
		} else {
			_, _ = w.Write(v.json)
		}
	})
	mux.HandleFunc("GET /api/commute-preview", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		home, err := strconv.Atoi(r.URL.Query().Get("tile"))
		if err != nil || home < 0 {
			http.Error(w, "Invalid housing tile", 400)
			return
		}
		pub := e.view.Load()
		if pub == nil || pub.worldObj == nil || pub.analysisObj == nil {
			http.Error(w, "State unavailable", 503)
			return
		}
		if !pub.worldObj.validTile(home) {
			http.Error(w, "Invalid housing tile", 400)
			return
		}
		preview := PreviewCommute(pub.worldObj, pub.analysisObj, home)
		preview.Revision = pub.revision
		preview.Instance = e.instance
		_ = json.NewEncoder(w).Encode(preview)
	})
	mux.HandleFunc("GET /api/fleet-pressure", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fleet, err := strconv.Atoi(r.URL.Query().Get("fleet"))
		id := r.URL.Query().Get("id")
		if err != nil || fleet < 0 || fleet > 8 || !linePattern.MatchString(id) {
			http.Error(w, "Invalid service or fleet", 400)
			return
		}
		pub := e.view.Load()
		if pub == nil || pub.worldObj == nil || pub.analysisObj == nil {
			http.Error(w, "State unavailable", 503)
			return
		}
		preview := PreviewFleetPressure(pub.worldObj, pub.analysisObj, id, fleet)
		preview.Revision = pub.revision
		preview.Instance = e.instance
		_ = json.NewEncoder(w).Encode(preview)
	})
	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="civic-frontier.json"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(e.view.Load().exportWorld())
	})
	mux.HandleFunc("POST /api/command", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Vary", "Accept-Encoding")
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "JSON commands required", 415)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				http.Error(w, "Origin rejected", 403)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var cmd Command
		if err := decoder.Decode(&cmd); err != nil {
			http.Error(w, "Invalid command body", 400)
			return
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			http.Error(w, "Trailing command data", 400)
			return
		}
		reply, err := e.Do(r.Context(), cmd)
		if err != nil {
			http.Error(w, "Simulation request interrupted", 503)
			return
		}
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(reply.Status)
			gz, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
			_ = json.NewEncoder(gz).Encode(reply)
			_ = gz.Close()
			return
		}
		w.WriteHeader(reply.Status)
		_ = json.NewEncoder(w).Encode(reply)
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "simulation": "go", "storage": "server", "instance": e.instance})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		e.writePrometheusMetrics(w)
	})
	mux.HandleFunc("GET /api/terrain-preview", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		q := r.URL.Query()
		x, errX := strconv.Atoi(q.Get("x"))
		y, errY := strconv.Atoi(q.Get("y"))
		radius := 0
		if rs := q.Get("radius"); rs != "" {
			var errR error
			radius, errR = strconv.Atoi(rs)
			if errR != nil {
				http.Error(w, "Invalid radius", 400)
				return
			}
		}
		target := 0
		if ts := q.Get("target"); ts != "" {
			var errT error
			target, errT = strconv.Atoi(ts)
			if errT != nil {
				http.Error(w, "Invalid target elevation", 400)
				return
			}
		}
		if errX != nil || errY != nil {
			http.Error(w, "Invalid coordinates", 400)
			return
		}
		tool := q.Get("tool")
		pub := e.view.Load()
		if pub == nil || pub.worldObj == nil {
			http.Error(w, "State unavailable", 503)
			return
		}
		_ = json.NewEncoder(w).Encode(PreviewTerrain(pub.worldObj, x, y, radius, tool, target))
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if path != "index.html" && path != "README.md" && path != "game/app.mjs" && path != "game/style.css" && !strings.HasPrefix(path, "features/") {
			http.NotFound(w, r)
			return
		}
		if strings.Contains(path, "..") || strings.Contains(path, "\\") {
			http.NotFound(w, r)
			return
		}
		data, err := assets.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(path, ".mjs"):
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		case strings.HasSuffix(path, ".css"):
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case strings.HasSuffix(path, ".md"):
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(data)
	})
	return mux
}
