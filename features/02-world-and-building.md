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

At this checkpoint the prototype still directly places Homes, Industry and Shops. The zoning workflow is a required implementation change, not a description of current automatic behavior. Acceptance must paint all three land uses, advance months to observe demand-led construction and occupation, hold disconnected/unserved parcels empty, and verify redevelopment, demolition, save/load and independent UI playthroughs.


## Sourced-freight performance check (2026-12-01)

The new goods-origin routing initially measured about 1,011 ms/update in a single ten-update dense run. Rejecting disconnected sources, using a reverse search for the nearest available origin, and reusing monthly building-frontage lists reduced the final observed run to 190.8 ms/update, 94.97 MB allocated/update and 167,319 allocations/update on the same established hardware/fixture. The exported month-13 world passed native validation. These are exploratory single-run measurements with new source-selection behavior, not a controlled behavior-identical performance comparison or a p95 guarantee. Native/race and browser checks cover source routing, goods conservation, imports, holds/refunds and durable restart. Full transport congestion, sustainable large populations and the 100 ms Foundation target remain unproven.
