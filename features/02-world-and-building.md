# World, scale, and construction

## Confirmed construction style

The user confirmed square-grid construction on 2026-11-30. Roads, track, parcels and building footprints align to square cells. Support multi-cell buildings and grid-aligned junction/interchange templates as the city-building systems develop. Terrain and vertical layers may remain continuous in height while horizontal placement stays on the square grid. Freeform roads are not the chosen baseline.

## Foundation

- Seeded large terrain with coastlines, rivers, watersheds, hills, soils, mineral deposits, vegetation, and outside connections.
- Continuous map navigation, zoom, district boundaries, coordinates, map legend, and distance/area measurement.
- Terrain grading with elevation, slope and flood-risk previews; bridges and tunnels occupy separate vertical layers.
- Roads as graph edges with lanes, nodes, grades and rights of way; parcels attach to accessible frontage. Reserve corridors for future expansion.
- Residential, commercial, industrial, office, agricultural, mixed-use and civic land uses; density, heights, setbacks, noise buffers, land value, and zoning demand.
- Building placement checks land, access, footprint, cost and conflicts before charging. Construction preview shows upkeep and displacement; undo uncommitted plans.
- Phased construction consumes materials and labor; demolition has a cost and can relocate residents or break networks. Blueprints reserve space without pretending assets already work.

## Expansion

Map editor, imported heightmaps with validation, procedural districts, larger regional maps, reclamation, retaining walls, parks, plazas, waterfronts, heritage areas, and modular service campuses.

## Scale design

Proposed validation ladder: prototype 128×128 cells; Foundation 16×16 km; expansion 64×64 km with streamed terrain. Cell counts are not a physical-scale guarantee. Proposed populations: 100k at Foundation, one million using household cohorts in expansion. These are benchmark targets, not measured capabilities.

Chunk terrain and buildings spatially; render only visible chunks with level of detail. Separate deterministic fixed-step simulation from rendering. Route through a hierarchy of district and lane graphs; invalidate only changed components. Use aggregated travel demand away from focused areas while preserving passenger and freight totals. Avoid simulating every citizen every frame.

Benchmark hardware must be recorded. Target 30 FPS while panning a developed Foundation map, simulation tick p95 under 100 ms at normal speed, and responsive edits under 200 ms. Measure memory, agents, network edges, save size and load time. Do not silently delete residents or goods to meet frame budgets.

The user explicitly confirmed landscaping tools. Detailed terrain brushes, grading, water/shoreline work, vegetation/public spaces, existing-city impacts and acceptance criteria are in [17](17-landscaping-and-terrain.md). Square-grid multi-cell (2×2) footprints, elevation grading, slope checks, canals/ponds and woodland/plaza tools are now implemented in the Go backend and browser UI.

## Measured allocation checkpoint (2026-11-30)

On Linux/amd64, Go 1.26.1, AMD Ryzen 7 255 / Radeon 780M, 16 logical CPUs and GOMAXPROCS 16, `BenchmarkDenseStep` uses the same 128×128 synthetic world with 7,616 initial buildings, three warm-up months and ten timed updates. Three unprofiled samples per version compared committed baseline `08b46c6` with the allocation refactor:

| Metric (median of three samples) | Baseline | Refactor |
| --- | ---: | ---: |
| Monthly update | 342.6 ms | 246.1 ms |
| Allocated bytes/update | 287.4 MB | 94.8 MB |
| Allocations/update | 1,906,676 | 277,243 |

The complete month-13 exported states matched, including 67,357 numeric fields (absolute tolerance 1e-7) and exact array/string/boolean values. Existing native, reference-parity and race checks also passed. Typed priority queues preserve tie order; route buffers are reused only inside one transport allocation operation, and utility graphs reuse scratch space between priority tiers. No residents, inventories, routes or service rules are removed to improve timing.

A separate 30-month engine run measured p50 247.1 ms and p95 426.2 ms: the 100 ms target remains unmet. A fresh UI playtest imported the month-13 city with 25,200 residents, navigated and saved/loaded successfully, but observed updates pending beyond 400 ms and rapid resident loss amid the fixture's existing pollution, riots and fires. It did not measure rigorous FPS or compare baseline browser performance. Thus this checkpoint proves a repeatable allocation/time reduction, not a stable city, a populated 100k benchmark, larger physical maps, or the full Foundation scale gate. Dense civic/transit/freight workloads, end-to-end persistence/serialization latency, sustained population and frame-time measurements still need dedicated validation.

## Routing and flow traversal checkpoint (2026-11-30)

Using the same hardware, Go version, warm-up and ten-update workload, three-sample median update time fell from 251.1 ms at `57f010b` to 184.4 ms. Allocations fell from 277,243 to 164,066 per update; allocated bytes changed from 94.87 MB to 93.93 MB. Road costs, crossing waits, station connections and employer entrances are prepared once inside each transport allocation pass, while searches still reapply current job availability and seat limits. Utility delivery retains the unsaturated prefix of its current augmenting path.

The complete month-13 saved states still matched across all fields, including 67,357 numeric values. Independent Edmonds–Karp tests cover 128 directed flow networks, reopened capacities and conservation, plus a long shared-trunk case. Native/race checks and browser regressions covered transit controls/movement, ramp-dependent commuting and cross-view persistence. A fresh player established a solvent 108-resident city and recovered a seasonal power shortfall, but did not reach a working passenger service; independent transit coverage remains limited.

A separate final 30-month engine run measured p50 188.3 ms / p95 231.3 ms. The population trace remains the same unhealthy synthetic cycle documented above. The 100 ms target, sustainable large-city workload and full Foundation scale gate remain unproven.


## Confirmed zoning workflow (2026-12-01)

The user confirmed the SimCity-style land-use workflow: paint residential, commercial and industrial zones, then let private buildings develop and adapt as demand, road frontage, utilities, employment, land value and environmental conditions permit. Zoning reserves permitted use; it does not itself create residents, jobs, saleable output or an already-operational building. Demand meters and tile inspection must explain why a parcel develops, upgrades, stagnates or becomes abandoned. Density and redevelopment must preserve resident/job/goods accounting and charge construction/demolition consistently. Civic services, utilities, landmarks and transport facilities remain manually placed.

The primary district workflow now paints R/C/I permitted land use. Direct placement remains explicitly available under Direct build (legacy), and farms are discoverable under Food. The implemented checkpoint below describes current development rules; the complete Foundation land-use/finance/construction design remains broader.


## Sourced-freight performance check (2026-12-01)

The new goods-origin routing initially measured about 1,011 ms/update in a single ten-update dense run. Rejecting disconnected sources, using a reverse search for the nearest available origin, and reusing monthly building-frontage lists reduced the final observed run to 190.8 ms/update, 94.97 MB allocated/update and 167,319 allocations/update on the same established hardware/fixture. The exported month-13 world passed native validation. These are exploratory single-run measurements with new source-selection behavior, not a controlled behavior-identical performance comparison or a p95 guarantee. Native/race and browser checks cover source routing, goods conservation, imports, holds/refunds and durable restart. Full transport congestion, sustainable large populations and the 100 ms Foundation target remain unproven.


## Automatic R/C/I development checkpoint (2026-12-01)

Painting costs $2 per successful parcel and creates no immediate building, resident, job or goods. Low/medium/high limits allow up to density 1/2/3; 1×1, 3×3 and 5×5 brushes paint square parcels, skip conflicting land, and warn about missing frontage. A maximum is not an instant building upgrade. Matching legacy buildings can adopt zoning. Different occupied land uses require explicit demolition before rezoning. Removing zoning keeps occupied buildings and their density but cancels pending development; an abandoned building must first recover or be cleared. Demolishing a zoned building retains its permitted use for later development. Roads, surface rail, public buildings and landscaping replace affected empty zoning; ordinary grading cancels pending construction and retains eligible dry-land zoning.

The Go backend computes additional building-level R/C/I demand from jobs, population, existing capacity and committed development. Industry/commerce have a one-building bootstrap opportunity, rather than unlimited initial growth; commerce needs reachable stock or a current/committed factory, industry needs an external road or connected shop/cargo gateway market, and housing needs reachable current/committed jobs, food and suitable taxes/environment. Demand is an aggregate planning heuristic, not a household/firms market or a vacancy-reserved employment forecast.

Each approved private build/upgrade takes two subsequent supported monthly checks. At most four starts and twelve projected-capacity checks occur per month, with a persistent rotating cursor. Projections include all committed development, forecast housing at amenity-adjusted occupancy, and protect currently operational utility customers. A water cut, generation shortage or saturated conduit can pause approval/progress; inspectors label the last check month and show numeric delivered/needed power, water and sewage. Projection never allocates real residents, jobs or utility inventory. Completed buildings begin ordinary production/occupation next month, and completed-month reports distinguish their history from live new capacity.

Density 2 needs 80 residents, six operational months and demand; housing must reach 80% of its current amenity-adjusted capacity, while housing/commerce need abstract land value 60. Density 3 adds 200 residents, a same-road-district clinic and a school with at least 50% funding/staffing and actual students in the completed month; industrial density 3 also requires advanced manufacturing. Density scales housing capacity, employer jobs, shop demand, industrial output, building upkeep, utility base demand and industrial emissions. Higher density never invents residents. Parks/clinics and pollution affect the land-value proxy; this is not a rent/land-price market.

After six unsupported months a business or empty home becomes abandoned and stops operating/drawing utilities. Occupied housing is never erased by abandonment. Restored services and reachable goods/jobs must pass two recovery checks; empty homes also need vacant jobs. Factory inventory remains conserved. Native tests cover R/C/I town operation, utility holds and customer protection, empty-site pollution, all density gates/scaling, abandonment/recovery, demolition/dezoning, malformed saves and command/checkpoint/restart persistence. Browser acceptance covers the main zoning-first town, brush/density controls, explanations, construction delay, actual population/jobs/output and checkpoint/reload. A fresh independent player reached 88 residents and +$233/month, verified interruptions/resumption and save/load, and identified messaging/discovery issues; these were addressed with Food, truthful zoning messages, frontage warnings and explicit numeric approval checks.

Private construction value is recorded at reference catalog costs; developer cash balances, financing, construction-material/labor deliveries, wages/rents and full firm profitability are not yet modeled. The city still pays the prototype's building upkeep. Office/agricultural/mixed-use zoning, variable footprints, construction vehicles, detailed land prices and architectural variants remain required for the complete land-use system. Subsequent checkpoints add immigration gateways/cohort allocation and monthly road-pressure queues. Streamed large maps, onward immigration transit and physical trip/cargo waiting remain unfinished requirements.


Zoning regression/performance evidence: an isolated build of the previous committed game (`2c68e39`) and the zoning worktree ran the same dense fixture for three warm-up plus ten measured months. Their complete exported month-13 worlds matched: 69,109 numeric fields at absolute tolerance 1e-7, exact remaining values/array order, and no differences. Single-run timings were 196.2 ms/update before and 200.0 ms/update after; allocations were 94.87/94.94 MB and 167,316/167,318 per update. This checks legacy behavior and overhead, not a populated zoned-city or construction-heavy performance target. The 100 ms target remains unmet. Independent UI follow-up confirmed Food discovery, truthful zoning messages, frontage warnings and numeric approval explanations; later targeted browser checks cover mixed-skip examples, brush-wide frontage counts and removal of duplicated inspector failures.


Road-pressure performance observation (2026-12-02): one ten-update dense native run after three warm-up months measured 229.8 ms/update, 97.84 MB allocated/update and 157,734 allocations/update; the exported month-13 state passed validation including the new traffic ledger. Congestion changes routing/mode choice, so this is not a behavior-identical baseline comparison. It excludes browser rendering, save/network serialization and heavy intermodal workloads. The 100 ms goal, large streamed maps, sustainable 100k population and 30 FPS gate remain unmet or unproven.


Immigration performance observation (2026-12-02): the final native dense fixture ran three warm-up plus ten timed updates at 241.7 ms/update, 96.61 MB allocated/update and 157,196 allocations/update. Its exported month-13 world passed validation, including immigration stage/population/traffic conservation; it contained 5,944 residents and 3,776 pending cohorts. This synthetic city is not a sustainable 100k-population demonstration. Gateway limits, holds and admission traffic change the population/routing workload, so this is not a behavior-identical comparison with the prior traffic checkpoint. Browser rendering, persistence/serialization and full civic/intermodal workloads remain outside the timed operation. The 100 ms target and larger-map/30 FPS gates remain unproven.


Onward-transit workload observation (2026-12-02): the same three-warm-up/ten-timed-update protocol measured 242.3 ms/update, 96.72 MB/update and 157,203 allocations/update for the existing dense fixture. A new dense fixture adds a supplied metro corridor and verifies that its service remains present at the end: 270.3 ms/update, 102.68 MB/update and 168,170 allocations/update. Both ended with 5,944 residents; final exported states passed native validation. These are single-run aggregate timings on the established Ryzen 7 255 fixture, not p95 measurements or a controlled behavior-identical comparison. The transit fixture adds the worker/transit/arrival planning path but still lacks full civic load, rendering, persistence and intercity systems. The 100 ms, streamed-large-map, sustainable-100k and 30 FPS requirements remain unfulfilled/unproven.


## Profile-guided allocation checkpoint (2026-12-02)

Road route searches now cache per-cell travel cost privately within a monthly routing pass; new commands/months create fresh routers, so congestion, upgrades and crossings are re-read. Utility flow no longer allocates an unused initial-capacity array. If an existing commuter allocation has already been computed, the final allocation reuses it only when arrivals and food losses have not changed its population. New arrivals and food-shortage departures still trigger recomputation. Native regression covers stable, arriving and food-shortage worker populations.

Three unprofiled samples per case compared committed `7963b51` with the final worktree, on the established Ryzen 7 255/Go fixture. First monthly updates (fixture construction excluded) measured median 2,129.9 → 1,113.1 ms without metro and 2,034.9 → 1,120.4 ms with metro. Both first-update cities ended with 2,076 residents. Their complete exported states matched: 108,581 / 108,567 numeric fields, absolute tolerance 1e-7, exact remaining values and array order, zero differences. This measures initial booking-heavy simulation work, not browser/application cold start.

Steady months 4–13 remain much slower than the 100 ms goal. Median observations were 243.6 → 240.1 ms without metro and 272.0 → 268.7 ms with metro; timing ranges overlap, so these are not evidence of a substantial steady-latency gain. Median allocated memory per update fell from 96.78 → 88.94 MB and 102.58 → 94.54 MB respectively (about 8%). Both retained 5,944 residents and matched complete exported states across 97,024 / 97,010 numeric fields with no differences. These are three-sample synthetic observations, not p95, sustainable-100k, rendering, save/network or streamed-map acceptance.

A timed-only CPU profile option now excludes warm-up and export/validation work. It showed utility max-flow and quota-driven worker routing remain major steady-update costs; a whole-benchmark profile had instead emphasized initial immigration path searches. Profiles, exported worlds and screenshots stay outside Git. The full large-map/performance requirements remain open.


Fresh UI-only regression built an R/C/I town, cut and restored both a factory route and its border connection, observed employment/delivery/arrival changes, and verified save/load/reload at 68 residents. Its complaint about an isolated factory still showing connected/operational led to an inspector clarification: those states describe local frontage/readiness; customer access and delivery origins are separate, and stock may accumulate while shops switch to another source. Category discovery, early fire guidance and individual vehicle/cargo queues remain broader product work; the small-city playthrough is not large-city performance evidence.


## Utility workspace checkpoint (2026-12-03)

Each utility analysis now reuses a private flow-graph workspace across its power, storage charging, water and sewage solves. Graph topology, residual flows and endpoint maps reset between solves; returned flow results own their maps. No workspace is shared across analyses or concurrent snapshots. Native regression checks layer isolation, empty solves, network growth, reversed sewage flow and retained results after reuse. Full native and race suites passed.

Three samples compared committed `77f1958` against this change on the established Ryzen 7 255/Go 1.26.1 fixture. Steady updates (three warm-up, ten timed months) measured median 240.1 → 231.2 ms and 89.04 → 63.21 MB allocated/update without metro; with metro, 269.1 → 259.7 ms and 94.45 → 68.65 MB. Allocation fell about 27–29%; observed median latency improved about 3–4%. Both final cities retained 5,944 residents.

First-update latency remained essentially unchanged: median 1,108.5 → 1,104.4 ms without metro and 1,124.7 → 1,115.3 ms with metro, excluding fixture construction. Allocations fell 95.75 → 69.98 MB and 101.99 → 76.51 MB respectively. First-update cities ended with 2,076 residents. All four complete before/after exported states passed native validation and matched at absolute numeric tolerance 1e-7, with exact other values/array order and zero differences (97,024 / 97,010 steady and 108,581 / 108,567 first-update numeric fields). These observations are not p95 measurements or proof of sustainable 100k cities, streamed maps, browser frame rate, persistence/network latency or the still-unmet 100 ms target.

A fresh UI-only player developed a zoned town to 56 residents, cut and restored each underground utility independently, exercised battery/tank discharge and recharge, and verified save/load/reload. Their storage-rate complaint prompted separate completed-month charge/discharge readings alongside clearly labelled live previews. Conduit hints now explain that manual repairs install mains, including where a local conduit was removed. Physical cargo queues and representative vehicle animation remain broader unfinished work. Browser utility regression checks isolated layers, storage conservation, depleted-stock previews and checkpoint recovery; generated reports and screenshots remain outside Git.


## Selectable map dimensions checkpoint (2026-12-03)

New cities may use 128×128 (16,384 cells) or 256×256 (65,536 cells). Select the next size beside New, then confirm creation; selection alone does not replace the city. Starting roads move to the west edge's middle row and river placement scales with map width. Both remain square grids. Existing cities, checkpoints and readable JSON exports retain their own size; legacy compact saves retain their original 128-cell encoding. Unsupported dimensions and mismatched tile-array lengths are rejected before simulation. Larger-than-256 and rectangular maps remain unsupported.

Construction, footprints, terrain grading, connected components, utilities, transit/commute workspaces, freight/goods, immigration boundaries, pollution spread and report validation now use world-specific dimensions. No process-global map size changes when a different city is loaded. Route trees retain their physical tile count separately from station/transit nodes. The browser follows the world's size for coordinate limits, metadata, camera/start location, minimap, route highlights, imports and shared-view updates. Old selections/route previews clear when dimensions change.

Native acceptance runs both sizes concurrently, operates towns near their far edge, verifies sourced deliveries, immigration, services, rail and ride-required previews, checks footprint strides, saves/loads and rejects invalid dimensions. Command/API tests cover cross-size checkpoints, bounds above the previous limit and paused process restart. Browser acceptance built a 24-resident city near (240,244), developed zoned housing beyond the old bounds, constructed rail and highlighted a forced-ride preview, followed size changes in two browser views, restored checkpoints across sizes, exported/imported 256-cell saves, and checked desktop/mobile controls. This is a small town on a larger map, not sustainable 100k population or full transport proof.

Whole-world snapshots, analysis scans and ordinary in-memory terrain remain; chunk streaming, hierarchical routing and the Foundation p95 <100 ms / 30 FPS / responsive-edit targets remain open. Cell count does not establish a physical 16×16 km or 64×64 km region.


Default-map regression/performance evidence compared committed `48eaad3` with this worktree on the established Ryzen 7 255 / Go 1.26.1 fixture (three warm-up plus ten timed updates, one sample each). Complete dense/metro month-13 exports passed native validation and matched at absolute numeric tolerance 1e-7, with exact other values/array order and zero differences across 103,340 / 103,326 numeric fields. Dense observations were 248.7 → 244.8 ms/update and 63.96 → 64.02 MB allocated/update; metro 278.0 → 289.1 ms and 69.45 → 69.63 MB. These single observations do not establish a speed gain; variable dimensions add work. The first refactor also exposed an extra-neighbour-allocation regression, corrected by restoring inlining for valid internal neighbour searches while keeping command/import bounds checks.

`BenchmarkLargeDenseStep` applies the same warm-up/timed protocol to a populated 256×256 synthetic map. One run measured 2,033.4 ms/update, 267.76 MB allocated/update and 644,764 allocations/update, ending at 22,178 residents. Its complete export passed native validation. This is much slower than the 100 ms target, not p95, sustainable-100k or rendering acceptance. It excludes browser, save/network and a dense civic/intermodal workload; the fixture can develop shortages/unrest and is not a solvent city proof. Regenerate this local observation with `CITY_BENCHMARK_SAVE=/tmp/civic-large.json go test -run '^$' -bench '^BenchmarkLargeDenseStep$' -benchtime=10x -count=1`. No benchmark exports or screenshots are committed.


A fresh UI-only player built a 76-resident, 52-job town on 256×256, cut and repaired a cable, recovered power/water/employment, added a fire station after an ignition and verified manual save/load of month, population, money and identical tiles. They navigated to (255,255), used minimap/Start/pan/zoom and left paused. School, police and passenger services were unbuilt in that bounded town, not missing implemented tools. Complaints included dense help, basic-source category discovery, a small minimap, absent coordinate rulers, edge blank space and selection/camera ambiguity. Navigation now constrains the visible viewport at normal zoom (centering a map that is smaller than the viewport), gives 256 maps a larger higher-resolution minimap, makes basic power/water available in Utilities as well as Services, and explains selection separately from camera navigation. Coordinate errors use current bounds. Rulers and a broader help/category redesign remain open. This small town is not the developed-world benchmark or a full Foundation acceptance run.


The same independent player verified the navigation follow-up on the preserved month-10, 76-resident town: checked corner views no longer wasted space outside the map, the larger/sharper minimap was easier to read, utility sources were immediately discoverable, and the selection/camera note clarified behavior. Tiny-town minimap targeting, absent rulers, dense help and broader category organization remain usability work. No new months were advanced; their snapshot remained unchanged, the city was paused and the browser closed. Final automated map-size, desktop/mobile and utility-layer/storage browser checks also passed.


## Developed-map routing checkpoint (2026-12-03)

Goods routing now clears only scratch cells touched by the preceding query, with separate resets for destination flags and stock-origin indices. Utility max-flow uses 32-bit graph indices and contiguous per-node adjacency while retaining float64 capacities, residual arithmetic and the original edge traversal order. Capacity-only priority/storage passes reuse adjacency; topology changes rebuild it. One monthly transport workspace shares its immutable infrastructure graph across growth, pre-arrival and actual commuter plans; each allocation retains fresh mutable job/seat searches. New analyses or worlds invalidate the graph, and the workspace never survives the monthly update.

Native regressions exercise repeated goods searches with changing stocks and destinations on both map sizes, utility node/edge IDs beyond 65,535 with fractional flow and topology extensions, and commuter quota/reservation isolation and fare/world invalidation. Existing randomized max-flow oracle and utility storage/workspace tests remain in force. Full native and race suites passed.

Three controlled samples compared committed `29a680d` with this worktree on the established Ryzen 7 255 / Go 1.26.1 fixture. The developed 256×256 workload measured median 1,848.8 → 1,584.2 ms/update (ranges 1,842.7–1,867.0 and 1,564.6–1,604.1 ms), about 14% faster. Median allocation fell 267.76 → 247.15 MB/update, about 8%, and allocation count fell 644,763 → 635,597. All ended with 22,178 residents. These runs exclude warm-up, export, HTTP, persistence and rendering. They do not establish p95, sustainable 100k population, full civic/intermodal performance or the still-unmet 100 ms target. Benchmark exports, profiles and browser reports remain outside Git.

Default 128×128 regression used three samples per case under the same protocol. Dense median latency was 237.2 → 211.2 ms/update (ranges 234.1–237.3 and 210.9–220.1), with median allocation 64.09 → 59.08 MB. Metro median latency was 261.4 → 235.2 ms (ranges 260.8–278.8 and 234.5–235.4), with 69.60 → 63.86 MB. Both retained 5,944 residents and the metro fixture retained its service. Complete exports matched across 103,340 / 103,326 default numeric fields and 428,601 large-map numeric fields, with absolute tolerance 1e-7, exact remaining values and array order, and zero differences. Separate baseline/optimized Go servers imported the same developed 256-map export; their complete live analyses, including utility allocation and routing results, matched across another 936,529 numeric fields with zero differences.

Browser regressions passed for sourced road goods and interrupted deliveries; rail cargo delay, cut/repair and checkpoint recovery; independent utility cuts and battery/tank conservation; shared immigration/transit seats, fares and interruption recovery; and 128↔256 map/save/import/navigation behavior. No browser page errors were reported. These automated scripts are distinct from the fresh independent UI playthrough.

A fresh independent UI-only player built a 256×256 zoned town to 120 residents, six homes, two shops and two factories, with $44,070 treasury and +$382 completed-month balance. Removing the pipe at (24,128) reduced operational buildings from 17/17 to 2/17 and stopped the bus; replacing the water main restored 17/17 and one running line. A fire was extinguished after placing a fire station. Saving month 12, advancing and loading restored every read-only city-snapshot field exactly. The city was left paused and the browser closed. No source or existing tests were inspected and no state was injected.

Their passenger attempt created a running bus with zero rides: a home commute comparison showed walking at 4 minutes versus transit at 28.2 minutes plus fare. This is not evidence of passenger-carrying success; longer transit-oriented districts remain untested in that playthrough. Complaints were low-severity stop-placement friction (stops require clear land beside roads) and poor value for a compact bus route, plus the guide's disclosed unfinished individual vehicle/cargo queues. No critical/high defect was confirmed in this bounded run. Higher density, schools/police, long-term stability, rail/ferry/BRT and cargo orders were not independently exercised. The full local report and screenshots remain ignored under `reports/fresh-routing-player/`; this source-only account preserves negative findings without committing generated artifacts.


## 512×512 scale, parallel routing, zoom LOD and observability checkpoint (2026-12-03)

Selectable square-grid maps now support `128×128`, `256×256` and `512×512` (262,144 cells). Exact backend optimizations preserve conservation and determinism while targeting the top measured bottlenecks:

- **Transport routing:** Initial `walk`/`bike`/`car` route trees are cached inside `transportWorkspace` across the monthly growth/pre-arrival/commute passes and built concurrently across goroutines; edge lookups use a flat slice instead of per-tile map hashes; transit-free trees skip allocating `rides`/`boarding` slices; employer entrances deduplicate repeated `(front, component)` pairs; per-home option sorting uses a stack `[12]option` insertion sort.
- **Immigration & goods routing:** Multi-home immigration bookings/settlements precompute one `gatewayTree` per eligible gateway (preserving exact heap-pop tie-breaking via pop-order rank) instead of `O(homes × gateways)` Dijkstras; `goodsRouter.nearest` caches its road-origin and component index until a stock lot empties.
- **Utility max-flow:** `flowGraph` packs CSR edges (`{to, edge}`), clears BFS `level`/`arc` only for visited `queue[:tail]` nodes, replaces hot `map[int]int` workspace tables with flat `[]edgeRef` slices, skips exhausted priority tiers, precomputes tile demands once and avoids redundant `NetworkUsage` map copies.
- **Live server ticks & wire transfer:** `StepWithAnalysis` reuses the already-computed post-command/post-tick `Analysis` (retaining `homeMax`/`soilDep` and cloning `Carbon.Sources` so published snapshots stay immutable); `/api/export` marshals lazily and `POST /api/command` supports gzip.
- **Zoom-level rendering granularity (LOD) & monitoring:** The browser renderer adds an `Auto`/`High`/`Medium`/`Low` granularity control (`High` close-in viewport tiles, `Medium` simplified district tiles, `Low` O(1) `Uint32Array` `ImageData` cached overview blit with overlay baking) plus `ImageData` minimap rendering. The Go backend exposes a stdlib-only Prometheus `/metrics` endpoint with per-phase step/analyze timings, tick histograms, publish/persist latency, snapshot sizes, city counters and Go runtime metrics, paired with a local Docker Compose Prometheus + Grafana stack under `monitoring/`.

Measured on Linux/amd64, Go 1.26.1, AMD Ryzen 7 255 / Radeon 780M (16 logical CPUs, GOMAXPROCS 16), comparing the pre-optimization baseline on `089b976` against this checkpoint (three warm-up months, timed steady updates; plus first-step and live `StepWithAnalysis` ticks):

| Workload | Baseline (`Step`) | Optimized (`Step`) | Live engine (`StepWithAnalysis`) | Residents | Exact save parity |
| --- | ---: | ---: | ---: | ---: | --- |
| `128×128` first month (`BenchmarkDenseFirstStep`, 1x) | 1,113.1 ms | **140.7 ms** | — | 2,076 | — |
| `128×128` steady (`BenchmarkDenseStep`, 10x) | 227.7 ms (59.0 MB, 155k allocs) | **144.7 ms** (66.9 MB, 103k allocs) | **100.1 ms** (54.2 MB, 79k allocs) | 5,944 | 0 diffs / 103,340 fields |
| `256×256` steady (`BenchmarkLargeDenseStep`, 3x) | 1,430.7 ms (249.6 MB, 655k allocs) | **821.5 ms** (370.1 MB, 414k allocs) | **532.8 ms** (318.6 MB, 319k allocs) | 21,340 | 0 diffs / 430,556 fields |
| `512×512` steady (`BenchmarkXL512DenseStep`, 1x) | — | **5,860.8 ms** | **3,271.1 ms** | 32,896 | validated |

Note on `B/op`: retaining `homeMax` on full-snapshot `Analyze` and allocating `gatewayTree` arrays slightly increases peak per-op bytes on dense fixtures while cutting allocation counts by 33–37% and cutting wall latency by 36–43% (2.3–2.7× faster on live `StepWithAnalysis` ticks; 7.9× faster on first-month bookings; total 256×256 warm-up+3-step runtime fell from 55.1 s to 7.9 s). A fresh `512×512` city stepped in 82.5 ms in browser QA and verified `high` → `low` zoom LOD switching with zero page errors. Native and `-race` test suites passed. Sustainable 100k-population `512×512` cities under `<100 ms` p95, chunked/streamed world snapshots, and spatial graph coarsening for massive dense maps remain open scale work.
