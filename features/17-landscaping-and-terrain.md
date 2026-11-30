# Landscaping, terrain, and public realm

Confirmed user requirement (2026-11-30): landscaping tools. The horizontal construction model remains a square grid. These tools are planned; the current prototype has fixed terrain and no working terrain editor.

## Terrain tools

Raise/lower, flatten to selected height, smooth, and form controlled slopes/embankments. Brush size/strength, target elevation, contours, slope overlay, grid snapping and height locks make edits predictable. Preview cut/fill, price, construction duration, displaced land uses, utility/network conflicts and flood implications before committing. Planning previews can be undone; completed earthworks have real cost and material consequences.

Terrain heights influence building suitability, road/rail grades, tunnel cover, bridge approaches, drainage and flood risk. Reserve land for gradients and interchanges rather than allowing abrupt cliffs under live networks. A grid-aligned road can follow varying elevation without becoming freeform in horizontal placement.

## Water and shoreline work

Ponds, canals, riverbanks, shore shaping and waterfront terraces require meaningful water/drainage behavior before they are treated as operational flood infrastructure. Later reclamation, dredging, retention basins, levees and permeable surfaces connect to the water/environment systems. Edits must not silently delete water or create unlimited free land; the chosen water model defines sources, storage and redistribution.

## Planting and public spaces

Trees, woodland, shrubs, gardens, parks, plazas, pedestrian/cycle paths, street furniture and decorative waterfronts support neighborhood identity. Vegetation and permeable land can affect heat, runoff, biodiversity and amenity under the implemented environment model. Trees do not automatically remove all emissions or soil contamination. Maintenance, irrigation where applicable, public access and usable capacity remain visible.

Designer landmarks, concert halls, malls and expo campuses can use landscaped public space and arrival plazas. Accessibility, shade, scenery and local noise/pollution influence appeal; decoration alone does not guarantee visitors or economic profit.

## Existing-city edits

Show affected buildings, roads, tracks, cables, pipes and sewers in the preview. Allow corridor reservations and phased works. Protected buildings, property/relocation costs and service interruptions are explicit when those systems exist. Avoid silently floating buildings, impossible rail gradients, stranded stations, detached utility lines or instant unannounced flood damage.

## Acceptance

1. Flattening land reports cost/earthworks and creates a usable foundation according to terrain/building rules.
2. A proposed steep road/rail approach is rejected or requires additional grading/structures with a clear reason.
3. A terrain edit around existing utilities previews conflicts; a committed cut can interrupt service through the normal network model.
4. Drainage/flood consequences follow the implemented water model and remain inspectable; a decorative pond is not falsely presented as a functioning reservoir.
5. Parks/paths need public access and upkeep; landscaping appeal and visitor demand reflect actual usable surroundings.
6. Large brushes update only affected chunks/graphs, with measured performance on developed maps and persistent save/load of heights, vegetation and affected networks.

## Implemented checkpoint — 2026-11-30

- **Terrain grading & public realm (`landscaping.go`):** Raise, Lower, Flatten (target height 0–6), Smooth, Canal/pond (navigable river-adjacent canals vs clearly labeled non-navigable inland decorative ponds), Plant woodland, Public plaza, and Clear surface tools with 1×1, 3×3, and 5×5 brushes.
- **Validation & previews:** Server-side `/api/terrain-preview` reports exact earthworks cost, cut/fill volume, utility conduit conflicts, adjacent-structure cliff guards, and shoreline reclamation warnings before commit; dry-land cuts interrupt underground utilities through the normal network model; steep slopes (>1 level) reject building foundations and road/rail grades; elevation and surfaces persist across saves. Earthworks undo and full flood-hydrology simulation remain future expansion.
