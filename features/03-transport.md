# Transportation

Transportation is a system of connected networks, capacity, schedules and land use. Rail modes must have distinct costs and roles.

| Mode | Purpose and constraints | Priority |
| --- | --- | --- |
| Local roads and avenues | Property access, junctions, deliveries; sidewalks and parking consume street space | Foundation |
| Expressways | Access controlled, ramps, interchanges, merging/weaving, tolls; no direct zoning access | Foundation |
| Bus and BRT | Road-based routes, stops, bus lanes, depots, frequency, dedicated BRT corridors | Foundation |
| Conventional trains | Regional passengers and heavy freight; terminals, switches, signals, grade crossings | Foundation |
| Metro | Fully segregated frequent urban rail, underground/elevated/surface stations and transfers | Foundation |
| LRT | Medium-capacity light rail, mainly reserved alignment; may cross streets with signals | Foundation |
| Street tram / railway on roads | Embedded track sharing road space with traffic; stops and junction priority | Foundation |
| Bicycles | Protected/shared lanes, standalone paths, safe crossings, parking, bike/transit transfers | Foundation |
| Walking | Sidewalks, paths, bridges, crossings, accessible station entrances | Foundation |
| Ferries and passenger ships | Urban crossings, regional passenger terminals and reachable destinations | Expansion |
| Cargo ships and ports | Freight berths, storage and road/rail distribution | Expansion |
| Marinas | Leisure boats/yachts, mooring capacity and waterfront access | Expansion |
| Passenger/cargo aviation | Separate passenger and cargo handling, runway/airspace capacity | Expansion |
| Private jets | Premium business/general aviation, hangars and scarce runway slots | Expansion |
| Space launch | Research-backed expendable-to-reusable launch industry | Advanced research / Regional |

## Construction and operations

Road editor chooses lane count, direction, speed, medians, bike/bus lanes, parking and sidewalks within a finite cross-section. Upgrade previews displaced buildings. Expressways require valid ramps; crossings use bridges or controlled junctions. Road condition and maintenance affect speed. Turn restrictions, signal phases, pedestrian crossings and junction priority are inspectable.

Rail infrastructure defines gauge, electrification, platform length and permitted rolling stock. Trains occupy signal blocks; conflicting moves cannot pass through one another. LRT and trams may share compatible tracks, but heavy railway does not automatically run on tram track. A tram corridor can use mixed lanes or reserved median tracks; it must compete for road and signal capacity.

Line workflow: select mode, depot, ordered stops, compatible vehicles and target frequency; preview travel time, capacity and operating expense before activation. Show invalid links, wrong-way track, missing power, insufficient platforms and inaccessible depots. Timetables, headways, bunching, maintenance, breakdown recovery and vehicle replacement deepen operations in Expansion.

## Demand and interchanges

Residents choose trips by door-to-door time, fare, reliability, accessibility and available household vehicles. Include walking to stations, waiting, transfers, crowding, parking searches and return journeys. Citizens cannot teleport over disconnected routes. Jobs and shopping must be reachable, not just nearby.

Track passenger counts, peak loads, denied boarding, journey time, transfers, mode share, on-time performance, collision risk and operating subsidy. Freight competes with passenger vehicles for shared road/rail capacity; terminals require last-mile access and storage. Bike lanes should change route choice and safety, not only road appearance.

## Acceptance examples

A tram caught in mixed traffic loses reliability; reserved tracks and priority improve it. A metro bridge demolition breaks the line and produces a visible alert. Removing a bike connection reduces cycling access. A freight rail alternative reduces heavy truck traffic when its total delivered cost is competitive. An isolated station never creates ridership.

## Current implementation checkpoint (2026-11-30)

Square-grid transport construction is confirmed. The playable prototype now computes actual walk/bike/car/passenger-rail paths to job capacity; rail, metro, LRT and street trams have automatic stop order, fleet/fare settings, waiting cost, seat limits, fare revenue and fleet upkeep. Representative map vehicles move along contiguous infrastructure while running. Protected avenues alter cycling travel costs. Remote employment can support housing through operational transit, and cuts/suspension can remove access.

This replaces the initial arbitrary transit/cycling housing bonus. Monthly cohorts, pooled destination-component jobs, four round-trip seat-loads per vehicle/month, and representative animation remain simplifications. Manual line ordering, depots, signals, real timetables, congestion, detailed freight and full multimodal demand are still required for the Foundation design above. See the root README and transport playtest for measured current behavior.

The user explicitly confirmed buses, marinas/cargo ships, passenger/cargo/private aviation and research-driven reusable rockets on 2026-11-30. Buses/BRT (with Bus depot, Bus stops, and dedicated Bus/BRT lanes that feed rail stations), urban river ferries, marinas, 2×2 cargo ports, passenger/cargo airports, private jet terminals and the 5-stage reusable space sector are now playable in the Go backend and UI; see [air, sea and space](14-air-sea-and-space.md) for current implementation status and remaining expansion targets.

Freight checkpoint: goods-only Freight terminals now support conserved reservations, real heavy-rail paths, delayed travel/unloading, finite stores, and road-connected factory/shop catchments. Rail-supplied shop sales replace shared road-pool sales; no lane-level truck reduction is claimed. Track cuts hold cargo until the original route is repaired. This does not implement signals, shared passenger/freight capacity, food freight or full intermodal logistics. Details are in [industry and trade](06-industry-and-trade.md).

Crossing checkpoint: surface Railway/LRT and local-road layers can share a dry-land grid junction. Construction works and upkeep are charged once per crossing; car/walk/bike/bus and passenger rail route times include waits, and freight movement slows. These are abstract junctions without orientation constraints, actual gate phases, collisions or train blocks. Expressways/water still reject shared surface tiles; full grade separation and access-controlled interchanges remain required.

Expressway checkpoint: ordinary street/highway adjacency now has no vehicle edge. Explicit bidirectional ramp corridors join local streets to highways. Ramps have no frontage, walking/cycling or automatic conduits. Commuting, buses, civic response, freight road catchments and outside resource access use the same road-edge rule; deletion or street replacement can remove access. Live diagnostics identify missing ramp-corridor endpoints and blocked contacts, with server-provided connection masks driving the renderer. Save/load preserves ramp tiles and access. Existing cities need ramps at intended old street/highway entries. Directional lanes, acceleration/merging, congestion, tolling and grade-separated interchange geometry remain required.

Commute preview checkpoint (2026-12-01): housing inspection now compares live Go-selected walking/public-transit, cycling and driving options, including travel/access/wait time, one-way fares, generalized preference scores, shared capacity and map routes. The endpoint reads one immutable published world/analysis snapshot, labels its revision and does not mutate the city or allocate resources. The client marks results stale after city changes. It offers the same best option per search mode used by monthly allocation, plus a best ride-required alternative when walking wins; it is not every possible route or a citywide ridership forecast; initial job/seat capacity can be claimed by other households. Positive browser acceptance verifies a free frequent tram is both preferred and used, then a high fare shifts both preview and actual commutes to driving. Full line-demand forecasts, crowding-aware alternatives and editable line ordering remain unfinished.

Traffic-jam detection was explicitly requested on 2026-12-01; at that request checkpoint it was unimplemented. The monthly-pressure checkpoint below now covers part of this scope. The next road-simulation stage must accumulate traffic from all allocated car journeys, bus operations and freight movements, rather than the limited set of display journeys. It needs declared road capacities, persistent queues/backlogs, delay feedback into route choice, congestion overlays and bottleneck alerts. Acceptance must trace vehicle/queue conservation, saved/restarted queues, and relief after an alternative route or capacity improvement. A first monthly cohort model may use aggregate queues, while lane queues, signals, merging and detailed vehicle following remain part of the full transportation scope.


### Freight origins and vehicle classes (confirmed 2026-12-01)

Road demand must distinguish cars, buses/trams and heavy cargo lorries. Lorries travel more slowly and consume more road capacity than cars; concentrated freight can cause persistent street congestion. Freight volume follows actual production and shipments, with the largest concentrations expected around industrial districts, cargo ports and cargo airports. These locations do not emit arbitrary trucks merely because they exist.

Every cargo road movement requires a known source, destination, quantity and connected route. Valid sources include producing industrial buildings, cargo actually unloaded at a port or cargo airport, receiving freight terminals, and imports entering a connected out-of-state border road. A gateway can also be a shipment destination for exports. Passenger flights, marinas and passenger transit links do not create cargo or substitute for freight access. Source inventory is reserved once, carried through transfers and delivered once; disconnected routes hold or reject shipments with a visible reason. Demolition must account for stranded cargo explicitly.

A shared goods pool alone is insufficient evidence of a truck origin. Legacy goods without provenance must be shown as unlocated rather than assigned to an arbitrary factory or gateway. Recording actual origin inventory and first/last-mile transfers is prerequisite to counting freight traffic. The cargo-port and cargo-airport pooled exports present when this requirement was recorded did not prove sourced lorry movements; the sourced-goods checkpoint below replaces that shortcut.

Acceptance: factory-to-shop delivery produces traffic only along its actual connected road path; an imported shipment starts at its declared border/port/airport after arrival; empty gateways create no lorries; cutting access prevents delivery and identifies blocked cargo; rail shifts the middle leg off roads while retaining terminal drayage; repeated ticks and save/restart conserve goods and queued movements. Independent UI playthroughs must inspect these cases and report missing or confusing behavior before this checkpoint is marked implemented.


Sourced-goods checkpoint (2026-12-01): factory/gateway stock origins, connected shop/mall/export deliveries, rail first/last-mile legs and paid delayed imports through declared border roads, cargo ports and cargo airports are now implemented in Go. Nearest available road-travel cost selects purchase origins after rail reservations. A full segment-pass ledger counts freight independently of the 120-movement display sample. Slower gold lorries represent those recorded delivery paths; goods complete road transfer inside the monthly cohort. City guide and inspectors expose origin stocks, terminal assignments, route samples, per-road freight-pass equivalents, missing supply and freight service readiness. Road congestion/queues, road operating costs, signals and full cargo travel timing remain unfinished; this checkpoint does not supersede the traffic-jam requirements above. See [industry and trade](06-industry-and-trade.md) for conservation, imports and compatibility limits.


## Monthly road-pressure checkpoint (2026-12-02)

The Go backend now counts all accepted actual car commute paths before the 120-journey display cap, operated bus/BRT/tram fleets (four round trips per vehicle/month, including empty services), and all sourced freight pass equivalents independently of cargo display samples. Prospective housing-growth journeys, anonymous legacy stock, passenger rail/metro/LRT/ferries and inactive fleets do not invent road vehicles. One car consumes one capacity unit, bus/tram two and lorry three. Six goods per lorry load plus an empty return gives freight pass equivalents. These are model units rather than calibrated real-world traffic counts.

Nominal general road capacities per month: local road 60, bike avenue 120, highway 300, ramp 90. Bus lanes reserve 120 public-only units alongside 40 general units; unused reserved capacity cannot serve cars or trucks. Public overflow competes proportionally for general capacity with cars and freight. Level crossings reduce both capacities by 25%. Demand/pressure ratios respect those eligibility restrictions rather than disguising a saturated general lane with unused bus capacity.

Queues persist by cell and class. Each monthly ledger reconciles previous backlog + new demand = service + carried backlog + cancellation, including per-class totals, and save validation checks the current queue against that ledger. Road upgrades retain demand; actual road removal records explicit cancellations. Removing a crossing's track retains its road and queue. Checkpoint/import/restart preserve backlog dates and pending cancellations; malformed queues, capacities or ledgers are rejected. Queue service is proportional aggregate service, not FIFO vehicle movement.

Published queues add next-period car, road-transit and freight routing time. Heavy freight also produces mixing penalties near general-road saturation, with smaller mixing on highways. Dedicated public lanes protect bus/tram routing. Walking/cycling costs do not receive this congestion penalty. Representative map vehicles slow with route pressure; they are still illustrations of routes, not physical queued objects. Jam detection flags a queue reaching one-quarter of general capacity or persisting for two months; the overlay shows any backlog as well as high utilization.

The Traffic panel exposes capacity comparisons, class demand, the full accounting equation, queue ages/delays, top bottlenecks, current fleet versus completed-month ridership, fleet controls, unavailable public services and cancellations. Inspector/jam buttons select Inspect and the congestion overlay. Independent UI playtesting produced a real operated-bus jam, preserved it through save/load/refresh, and cleared it by reducing fleet; BRT reduced it, though utility fluctuations prevented a clean independent attribution of complete relief. A controlled UI test independently confirms the same eight-vehicle service continues while BRT clears its backlog. The player identified confusing service-versus-demand figures and stop errors; follow-up confirmed the equation, temporal fleet/ridership labels and clear placement guidance. Native tests also cover unsampled full car demand, sourced freight, weighted service, protected capacity, route diversion, cloning, invalid saves, process restart and cancellation.

Still required for the full transport system: actual trip/cargo reservations and waiting between junctions, capacity-limited completion/receipts, lane-level following/merging, signal/gate phases, detailed directional access and every city trip purpose. Current employment and goods transfers complete within their monthly cohorts even when segment demand exceeds nominal capacity; the backlog changes later routing rather than holding those individual workers or goods. Do not present this checkpoint as completed physical vehicle logistics. Tourist/shopping/civic-response/immigration trips and depot deadheading are not yet fully counted in this demand model. Large-map/FPS/performance targets remain separate unproven gates.


## Standalone walking/cycling paths checkpoint (2026-12-03)

Streets now includes a shared walking/cycling path, $8 per tile and $0.08 monthly upkeep, with automatic bridges over water. Paths connect sidewalks on local roads, bike avenues and bus lanes, and other paths. They exclude cars, buses, freight and expressway/ramp access; they do not merge vehicle districts, create border checkpoints, add building frontage or bundle new utility conduits. Existing underground layers remain independent. A path requires explicit clearing of an existing road or surface railway; metro may pass underneath. Paths occupy square-grid surface cells and may replace empty zoning/landscaping. Ordinary construction slope limits apply.

Go commuter searches use paths for walking and cycling (cycling costs match protected bike avenues), including connections between separate vehicle districts. Station walking edges also use paths. Immigration transit catchments follow walking connectivity rather than treating a path as a vehicle district connection; a real transit ride and shared seats are still required for the existing transit arrival fallback. Housing/workplace/station operation still requires the existing road and utility services. Bicycle/transit combinations, direct walking-only immigration settlement, bike parking, path crowding, detailed crossing signals and accessible grades remain open.

Native acceptance verifies preferred and actual cycling to jobs across road-disconnected districts, vehicle/freight exclusion, utility retention during demolition, access loss/recovery, no path-only building frontage, metro compatibility, surface-rail conflicts, water construction, save validation and path walking access to immigration metro. Browser acceptance builds a populated town, converts a road corridor to paths, observes driving → cycling in both live preview and monthly allocation, checks absent motor demand, cuts/repairs the route and verifies save/load/reload. Representative walking/cycling animation follows active paths; historical motor animation is suppressed when its former road becomes a path. This checkpoint does not establish full multimodal transport or large-map performance completion.


A fresh UI-only player built an R/C/I town to 60 residents. A path shortcut changed the preferred commute from driving at 19.0 minutes to cycling at 13.1, while driving stayed at 19.0. Cutting/repairing a path tile reversed/restored the preference; the completed month showed cycling and save/load restored the shortcut. These were best job options per mode, not identical destination comparisons. Their feedback prompted coordinate actions labelled Inspect/Remove when those tools are selected and a neutral refresh message that no longer tells an already-paused player to pause. Save still invalidates comparison freshness conservatively through the server revision. The independent town did not establish bridge behavior, utility exclusion or full traffic correctness.
