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
