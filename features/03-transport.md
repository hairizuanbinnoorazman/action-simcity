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
