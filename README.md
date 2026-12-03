# Civic Frontier

A square-grid city-building game with a **native Go simulation backend** and a browser renderer. The complete requested feature set is indexed in **[features/README.md](features/README.md)**, with implementation status distinguished from planned systems.

## Quick Start

### Prerequisites

- **Go 1.26+ on Linux** (uses only the Go standard library; Node.js and Python are not needed to play)

### Start the game

1. Run the server from the repository root:

   ```sh
   go run .
   ```

2. Open **http://127.0.0.1:8080** in your browser.

3. Start playing:
   - The city starts **paused** so you can inspect the map and open **City guide / How to play** first.
   - **Build:** Select a tool and click or drag on the grid (coordinate inputs also support keyboard construction).
   - **Navigate:** Right-drag or press `WASD` to pan; scroll to zoom.
   - **Advance time:** Use **Next month** to step through one month at a time, or click **Play** to run continuously.

### Build & configure (optional)

You can compile a standalone binary and customize the listen address or save directory:

```sh
go build -o civic-frontier .
./civic-frontier -listen 127.0.0.1:8080 -data .civic-data
```

A Python static server is no longer sufficient: the browser requires the Go API. The backend serves embedded assets; rebuild/restart after changing UI files. Google Fonts is optional, with local system-font fallbacks.

## What runs where

Go owns construction validation/costs, world state, utility flows/storage, commuting and transit operations, growth/jobs/budgets, class-weighted road congestion, schools/police/fire, education/research, incidents, resource deliveries, the clock and saves. A single owner goroutine serializes ticks and commands; HTTP readers receive immutable snapshots. The browser sends commands and renders server-provided data and visual interpolation. It does not run an authoritative copy of the simulation.

Choose **128 × 128**, **256 × 256** or **512 × 512** beside **New**, then confirm New to create that city. Choosing a size alone changes nothing. Larger maps scale coordinates, starting connection, camera, minimap, routing and saves to the current world size, and the browser switches rendering detail (**High / Medium / Low** zoom granularity) automatically for smooth zoomed-out overview panning. Existing cities remain their saved size. The manual checkpoint can restore a city of any supported size. Whole-world snapshots remain in use; this is not streamed-terrain or large-population performance acceptance.

Multiple browser views share one city and clock. Closing tabs does not stop a running server city. Restart restores the saved city **paused**; server downtime is not fast-forwarded. This is a local single-owner/shared-city development backend, not a finished authenticated multiplayer platform.

## Saves and compatibility

The server's `-data` directory contains `live.json` (committed commands/months and recent request receipts), `checkpoint.json` (manual Save/Load), and a process ownership lock. Writes use atomic replacement and file/directory synchronization. A second server cannot own the same save directory. Replayed recent request IDs do not repeat purchases/transfers; destructive commands check the current city revision. Persistence failures reject an uncommitted command.

Save/Load now operate on the server, and Export downloads server-owned JSON. Import is validated on the server before replacement. Earlier readable/compact browser saves remain importable; **How to play → Import prior browser save** migrates an existing local slot. New gameplay does not write browser-local city saves. Import/new-city/load affects all connected views; the local server has no separate player accounts yet.

## Playable systems

| Implemented | Current limits |
| --- | --- |
| Selectable 128×128, 256×256 or 512×512 square-grid maps, zoom-level rendering granularity (High/Medium/Low LOD), river, minimap, elevation/slope grading, canals/ponds, woodland/plazas, multi-cell (2×2) footprints | Up to 262,144 cells; streamed terrain, sustainable 100k population, `<100 ms` large-map tick targets and undo remain unproven or planned |
| Local roads, bike avenues, standalone walking/cycling paths and path bridges, dedicated Bus/BRT lanes, expressways with explicit ramps, automatic bridges and dry-land local-road rail crossings | Bidirectional abstract ramp connectors; monthly road-pressure queues and routing delays; lane-level physics, grade separation and collisions remain unfinished |
| Rail, metro, LRT, street trams, Bus/BRT (with depot & priority lanes), urban river ferries; walk/bike/car/transit commutes, feeder transfers, fleets/fares, seats/headways and visible vehicles | Editable outbound stop order within automatic service groups; monthly cohorts, pooled destination jobs and representative animation; no signals, editable timetables or lane-level road vehicles |
| Finite factory output stores, located factory/gateway goods, sourced road deliveries, paid delayed border/sea/air imports, rail reservations/travel/storage and track-cut recovery | Goods only; road deliveries complete within monthly cohorts, representative lorries, no physical road-cargo queues; monthly road pressure feeds back into routing |
| Located border food reserves and farm harvests, finite food stores, sourced household road deliveries, local shortages, food lorries and saved food ledgers | Farm stores uncapped; legacy anonymous reserves remain usable; processors, food imports and physical cargo waiting remain unfinished |
| Separate cable/water/sewer flows, finite conduit throughput, priorities, solar, batteries and water tanks | Abstract units; no calibrated pressure/voltage, fuel deliveries or full weather |
| Painted R/C/I zoning, demand-led delayed private construction, density limits/upgrades, utility forecasts and abandonment/recovery; housing, reachable employment and production | Aggregate developer demand, reference private construction values and city-paid building upkeep; no private finance/material construction chain or wage/rent model |
| Schools, enrollment/education, police coverage, fire engines/incidents, budgets/staffed capacity | One school tier, deterministic incident timing and proportional staffing; no full demographic/legal/disaster simulation |
| Separate Air, Water, persistent Soil and Noise pollution meters (citywide average + worst hotspots), separate Carbon accounting, map overlays and clean-air/remediation mitigation | Abstract 0–100 indexes rather than calibrated physical AQI/dB/chemical concentrations |
| Reconciled labor/sector employment dashboard (working-age, labor force, not-in-labor-force, students, retired, vacancies, skill mismatch), resentment index with named causes, protest → strike → riot escalation and training/relief policies | Aggregate demographic ratios and deterministic unrest thresholds rather than individual citizen agents |
| Tourism & venues: Hotels, 2×2 Large malls (with local shop competition), Expo centres, Concert halls, Designer landmarks (diminishing returns), scheduled/cancellable events, arrival/departure surges and reputation | Monthly event calendar and aggregate visitor cohorts rather than individual tourist itineraries |
| Maritime (ferries, marinas, 2×2 cargo ports and passenger seaport facilities), Aviation (2×2 passenger/cargo airports, private jet terminals) and 5-stage Space sector (Space R&D campus, Launch complex, Recovery & refurb pad, expendable → mature reusable rockets, booster lifecycle, regional contracts & AI rivals) | Abstract regional rivals (Harbor Orbital / Highland Launch) and deterministic launch/recovery rolls; monthly immigration flights/ships, conserved arrival cohorts, gateway processing and road/transit-capacity-gated settlement; detailed carrier/staffing simulation remains unfinished |
| Food/goods transfers with civilian reserves and delayed delivery | External recipients are counters; full regional diplomacy and optional strategic warfare remain planned |
| Native Go authority, validated API, shared state, durable saves/checkpoints and legacy import | Local Linux server, one shared city; no accounts, public hosting, per-player permissions or world partitioning |

Playable checkpoints cover city building, R/C/I development, transport, pollution, labor/unrest, tourism, landscaping, freight, maritime/aviation and reusable launch research. The full requested game remains incomplete: physical vehicle/cargo queues, immigration processing, streamed large maps, regional diplomacy/warfare, broader research/markets and the remaining acceptance gates are documented in [the feature folder](features/README.md).

## Mechanics currently modeled

Local roads/bike avenues install basic underground conduits: power 24 units/month, water/sewer 12 each. Larger mains carry 120/60/60 and can cross gaps between street networks. Conduits remain after road demolition; Remove cable/pipe/sewer targets its layer. Pumps and treatment need power. The power plant generates 30 units; combined water works pumps/treats 30 each; wells pump 60 with separate treatment, which handles 80. Demand follows occupancy/type. Sources and consumers attach to their tile or an orthogonal neighbor. The values are game units, not calibrated physical measurements.

Solar varies over 12 months. Batteries/tanks start empty, hold 24 units and charge/discharge at most 8/month, using live supply before reserves. Stored quantities and conduit throughput are conserved. City care shows a live delivery preview; completed-month reports are labeled historical.

City guide and each tile inspector show last-month arrivals, departures, displacement and causes such as power/water/sewage failures, inaccessible work or high taxes. Movement is gradual, so population can temporarily exceed current job support.

Workforce is currently a rounded 50% proxy per household; current workforce/jobs and completed-month employment supply are labeled separately. existing workers receive job capacity before growth reservations. Transport allocates reachable jobs by generalized cost (walking, bike/car travel, station access, waiting, fare), subject to employer pools and line capacity. Fares influence choice separately from reported journey minutes; captive riders currently have no affordability constraint. Fleet 0 suspends service; fleet 1–8 changes cost/headway/seats. For buses/BRT/street trams, **Preview road pressure** checks the proposed fleet before Apply, including other current public fleets and reserved capacity. This public-only scenario excludes cars, freight, backlog and future routing; refresh after changes. In City guide, expand **Stop order** to move stops earlier/later or restore automatic grid order. Round-trip time and headway update immediately; service returns along the reverse order. Reordering retains the service identity, fleet and fare. Changing service membership can create a different automatic service, with its own settings. Each vehicle supplies four round-trip seat-loads per simulated month. Show fits/highlights a route; visual journeys are sampled, not individual identities.

Inspect a housing tile and choose **Compare commutes** to compare its best walking/public-transit, cycling and driving choices. When walking wins its comparison with public transit, an additional best ride-required itinerary shows why transit loses. The Go backend reports travel/wait/access time, one-way fares, preference scores, shared job/seat capacity and a map path. Show route fits the selected path; refresh after changing a fare, fleet, road or utility. Comparisons use one published city snapshot and never advance time, spend money or reserve capacity. Monthly employment can differ after other households claim jobs/seats. Pause for a stable planning view; city changes mark the previous comparison stale. Long map paths are explicitly limited to 2,048 points.

Schools provide up to 60 child places; children are a 20% proxy and education grows gradually. Police/fire cover up to 160/240 residents over at most 24 road steps. Funding (0–150%) and employed-worker share determine staffed capacity; engines require sufficient staff. Funding 0 leaves $2/month maintenance and standby utility use. Burglary/fire events use simple deterministic schedules; fire alerts precede destruction after three unresolved monthly updates. Education can accelerate research. These rules are early city gameplay, not complete demographic or emergency models.

Expressways require **Expressway ramp** tiles (Streets) between the highway and local streets. Direct street/highway contact has no vehicle access. Replace an entrance tile with a ramp or build a ramp corridor between them. Ramps cost $60 and $0.60/month per tile, have no building frontage, and exclude walking/cycling. They create no utility conduits; upgrading an existing street retains its underground layers. Car/bus routing, emergency reach, freight catchments and outside-resource access share this rule. City guide diagnoses missing ramp endpoints and blocked street contacts; the map marks no-entry boundaries with red bars. Existing cities keep their tiles and stocks; add ramps wherever old street/highway contacts need vehicle access. Directional lanes, merging, elevated interchanges and tolls remain unfinished.

Surface Railway and LRT can cross local roads, bike avenues and bus lanes on dry land. Adding the second layer costs $50 extra and adds $0.40/month crossing upkeep; upgrading the road does not repeat that surcharge. Each crossing adds 1.5 modeled minutes to road trips and 0.75 to passenger rail trips, and consumes four extra freight movement units. Map markers and the inspector identify crossings. Bulldoze removes the track first and retains the road. Expressways and water cannot share a surface road/rail tile; metro remains an underground alternative. These are abstract grid junctions without orientation constraints, lane gates, train blocks or collision simulation.

Freight terminals are under **Rail & Bus**. Place one beside a factory district and another beside shops; each needs a supplied local road and adjacent heavy railway. Connect the railway, then advance months. A terminal handles 12 goods/month and stores 48. Cargo travels up to 24 track cells/month; City guide shows loading, unloading, stored goods, rail-supplied versus road-delivered sales, dispatch cost, and held cargo. Removing track holds shipments without losing stock; repairing the original corridor resumes them. Terminal demolition salvages its stored and incoming goods into available city stock. Reserved and stored goods cannot also be sold, exported or redirected from that pool.

New factory output is located at its actual producer; ordinary shop/mall deliveries and gateway exports require a connected road route. Purchases prefer the available source with the lowest modeled road travel time, after rail cargo reservations. Rail dispatch withdraws remaining source-factory output and records first/last-mile road delivery. City guide and building inspectors identify stock origins, terminal assignments, sampled transfers and unmet demand.

Imports in **Strategy** are paid on order and arrive at the selected outside road (2 months, $6/good, 48/month unloading), cargo port (3 months, $5/good, 24/month) or cargo airport (1 month, $8/good, 12/month). Unavailable gateways hold imports; cancel undelivered quantities for a refund. Cargo exports use factory-origin stock, so importing goods does not automatically re-export them for guaranteed arbitrage. New cities start with 80 goods explicitly staged at the west border road. Unlocated legacy/salvaged stock remains usable for local purchases, is labeled separately and generates no fabricated truck trips.

Factory output stores hold 60 goods per density level. Full stores stop production; customer or freight collection frees space for the next monthly update. Inspect factories for live storage and output previews, plus completed-month storage holds. Old stock above capacity is preserved. Full stores now reduce utility requests to 25% standby and industrial emissions to 10%; partial output interpolates toward full load. Unready factories stop process emissions, while prior soil contamination persists. Jobs and upkeep continue. Live previews can differ from the completed month that filled the store.

Gold lorries animate sampled last-month delivery paths more slowly than cars; all road freight passes are counted independently of that sample. Road transfers currently complete within one month; physical trip/cargo queues, full intermodal rail gateways, food freight and industrial input recipes remain unfinished. Strategic resource redirection and rocket assembly still consume city stock without a modeled road leg.


**Immigration:** New housing population requires a passenger gateway, processing and a supported home with a complete inland road or transit route. Boundary roads create automatic checkpoints. Airports, private jet terminals, external-water ferry terminals and passenger seaports integrate processing; cargo facilities and marinas do not. City guide shows persistent outside/gateway queues and their conservation ledger. Congestion can hold arrivals; removing a gateway/home cancels remaining applicants. Seaport ships arrive in even-numbered months, while processing continues monthly. Inland arrivals prefer a capacity-reserved car route, then use available public transport when driving is disconnected or blocked. Transit consumes shared one-way boarding budgets after existing commuter demand; transfers reserve every boarding and pay configured fares. Individual moving vehicles and per-direction/per-segment seat loading remain unfinished.

**Zoning** is the main residential/commercial/industrial workflow. Place power/water and a farm (**Food**), paint all three zone types beside local roads, then advance months. Private approval checks demand, jobs/goods, environmental suitability and projected utilities without interrupting existing customers. Construction takes two supported months after approval. Set a density limit and brush size; City guide and tile inspection explain demand, construction, last approval checks, upgrades and abandonment. Density 2/3 require population, maturity and services; high zoning does not instantly create towers. Removing zoning retains occupied buildings; demolition leaves zoning for later redevelopment. **Direct build (legacy)** preserves manual home/shop/factory tools and old cities. See [world and zoning](features/02-world-and-building.md) for precise gates and prototype limits.


**Food supply:** New-city reserves sit at the west border road and harvest stays at each farm. Homes consume food through connected road deliveries; stranded stock cannot feed another road district. Existing residents receive meals first, and newcomers are admitted only against remaining reachable whole-person meals for that month. City guide shows food origins, household shortages and delivery samples. Farm inspection separately reports current recipient-road access, with an explicit isolation warning when recipients exist but no food-lorry road route reaches them. The header labels total **FOOD · STORED**; a dated **SHORTAGE** button opens affected homes when the completed month had unmet meals. Food lorries share traffic capacity with goods. Older anonymous reserves remain usable without claiming truck origins. Build **Food → Food store** for a local 240-unit reserve: it collects up to 48 reachable farm-surplus units per month after households eat, and serves homes while stocked and serviced. Transfers add lorries and change location without increasing city food. Removing a farm or store destroys its remaining food. Farm storage is currently uncapped; processors, food imports and physical cargo queues remain unfinished.

**Walking and cycling paths:** In Streets, use **Walking & cycling path** ($8/tile, $0.08/month) to connect local streets or other paths, including bridges. These routes carry actual walking/cycling commutes and walking access to transit. They have no cars, buses, freight capacity, automatic conduits or building frontage; buildings still need local-road service access. Clear existing roads or surface track before laying a path. Demolition retains underground utilities, and metro may pass underneath. Inspect housing → Compare commutes to compare paths with driving/transit. Direct walking-only immigration settlement and bicycle-on-transit transfers are not yet modeled.

**Traffic** shows measured road demand, capacity, persistent monthly road-cell backlogs and jam locations. Car commutes count every allocation; bus/tram demand follows operated fleets even when empty; lorry demand follows sourced goods and food transfers. Cars/buses/lorries consume 1/2/3 units. Local roads provide 60 general units/month, bike avenues 120, expressways 300, ramps 90 and BRT lanes 40 general + 120 public-only; shared rail crossings reduce capacity by 25%. Inspect jams safely, compare road capacities, monitor ridership/fleets, and upgrade or divert traffic. Saved queues and road-removal cancellations reconcile in the displayed before + new = served + carried + cancelled ledger. Delays affect later car, bus/tram and freight routes; walking/cycling have no congestion penalty. This is a monthly pressure model: work and goods still complete in cohorts, and individual vehicle/cargo waiting, signals and lane following are unfinished.

## Verification

```sh
go test ./...
go test -race ./...
go run . -benchmark 30
```

Go tests cover native mechanics, five legacy comparison fixtures (including explicit finite-output, revenue and standby-load differences in the no-shop case), persistence/restart, checkpoints, command replay, save-directory ownership, rollback on failed persistence, concurrent dispatch, HTTP validation and ticking without browser clients.

For repeatable allocation profiling, use `go test -run '^$' -bench '^BenchmarkDenseStep$' -benchtime=10x -count=3`. It warms the synthetic city for three months and measures months 4–13. Keep the same iteration count for comparisons: the city evolves and can develop severe unrest. Add `-cpuprofile /tmp/civic.cpu -memprofile /tmp/civic.mem` for Go profiles. `CITY_BENCHMARK_SAVE=/tmp/civic.json` optionally exports the final valid city for UI import or state comparison. Compare complete saved results with `node tests/compare-saves.mjs before.json after.json` (absolute numeric tolerance 1e-7; array order and all other values are exact).

To profile only the measured months, run `CITY_BENCHMARK_TIMED_CPU=/tmp/civic-steady.cpu go test -run '^$' -bench '^BenchmarkDenseTransitStep$' -benchtime=10x -count=1`; inspect it with `go tool pprof -top /tmp/civic-steady.cpu`. Select one benchmark and do not combine this option with `-cpuprofile`. Ordinary `-cpuprofile` includes fixture warm-up and can emphasize initial booking work. `BenchmarkDenseFirstStep` and `BenchmarkDenseTransitFirstStep` separately time the first monthly update of a prebuilt dense fixture, excluding fixture construction; use `-benchtime=1x -count=3` for those comparisons.

The regular `go run . -benchmark 30` output includes hardware, allocations, GC count, final heap size and population trace. This fixture lacks civic/transit load and can lose residents to pollution/unrest; neither an emptying city nor an engine-only timing establishes sustainable large-city performance. See the measured checkpoints in [world and scale](features/02-world-and-building.md).

### Local Monitoring (Prometheus + Grafana)

The Go server exposes stdlib-only Prometheus metrics at `http://127.0.0.1:8080/metrics` (tick latency histograms, per-phase step/analyze timings, publish/persist overhead, snapshot sizes, city counters and Go heap/GC stats). To graph live behavior over time locally:

```sh
docker compose -f monitoring/docker-compose.yml up -d
```

- **Grafana:** `http://127.0.0.1:3000` (auto-provisioned **Civic Frontier — Simulation & Runtime Performance** dashboard)
- **Prometheus:** `http://127.0.0.1:9090` (scrapes `127.0.0.1:8080/metrics` every 2 s)

Browser checks additionally need Node 20+, Playwright and Chromium. **They reset the connected QA city**, so use a separate server/data directory:

```sh
go run . -listen 127.0.0.1:18080 -data /tmp/civic-frontier-qa
# In another terminal:
npm ci
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:utilities-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:zoning-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:passenger-port-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:immigration-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:immigration-transit-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:traffic-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:transport-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:commute-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:shared-paths-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:map-sizes-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:freight-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:goods-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:manufacturing-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:gateway-goods-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:crossings-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:expressways-browser
CITY_BASE_URL=http://127.0.0.1:18080 CHROMIUM_PATH=/path/to/chrome npm run test:backend-browser
```

A process-restart/reconnection check is also available after `go build -o civic-frontier .`: `CITY_SERVER_BIN=./civic-frontier CHROMIUM_PATH=/path/to/chrome npm run test:restart`. It uses a temporary save directory and verifies its own server instance before issuing commands.

The backend browser check verifies two independent contexts, cross-view checkpoint restoration, export/import and invalid-import rollback, continued server time with all tabs closed, reconnection, and absence of browser simulation modules. Train animation checks isolate a rail-only image strip and verify movement/pause. Chromium defaults to the cached development executable if CHROMIUM_PATH is omitted.

The earlier JavaScript model is retained **only under `tests/reference/`** for parity/regression. `npm run test:reference` and `npm run benchmark:reference` exercise that historical model, not the production runtime. No JavaScript engine/subprocess is used by Go.

See [verification evidence](reports/verification.md) and the [fresh Go-backend playthrough](reports/go-playthrough.md). Historical [initial](reports/fresh-playthrough.md), [transport](reports/transport-playthrough.md) and [civic](reports/civic-playthrough.md) reports preserve earlier observations and complaints rather than pretending they describe the latest architecture. Benchmarks specify excluded costs; Go alone is not proof of the eventual scale targets.

## Source

- `traffic.go`: road capacities, class-weighted demand, conserved backlogs/cancellations and congestion diagnostics.
- `zoning.go`: painted R/C/I, committed private construction, demand/density, projected utility protection and abandonment/recovery.
- `model.go`, `simulation.go`, `utilities.go`, `transport.go`, `civics.go`, `migration.go`: core native simulation.
- `goods.go`, `goods_imports.go`, `freight.go`: located inventory, connected road delivery, paid gateway imports and conserved railway freight.
- `pollution.go`, `labor.go`, `tourism.go`, `airseaspace.go`, `landscaping.go`: pollution meters/overlays, labor/resentment/unrest, tourism/venues/events, maritime/aviation/space sector, and terrain grading/landscaping.
- `server.go`, `persistence.go`, `store_lock.go`, `assets.go`, `benchmark.go`, `main.go`: authoritative API/clock, durable Linux storage, embedded assets and benchmarks.
- `game/app.mjs`, `game/style.css`, `index.html`: renderer and command client; `game/catalog.json`: server-provided tool metadata.
- `*_test.go`, `testdata/`: native API/mechanics, feature acceptance and parity checks; `tests/`: browser QA and test-only reference.
- `features/`, `reports/`: design, sources, acceptance gates and actual evidence.

## License

This project is licensed under the [MIT License](LICENSE).
