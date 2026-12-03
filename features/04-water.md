# Water, sanitation, and drainage

Foundation assets: river intakes, wells, reservoirs, water towers, treatment plants, pumps, mains, distribution pipes, sewage collectors, outfalls and wastewater treatment. Supply and sewage are separate flow networks with direction, capacity, storage and treatment quality.

Buildings demand water based on occupancy and industry recipe; production is limited by source yield, pumping energy and treatment throughput. Elevation establishes pressure zones; pumping stations lift water. An intact pipe cannot guarantee pressure or clean water. Display available flow, demand, stored days, pressure, quality, leaks and disconnected consumers.

Contamination travels downstream; upstream sewage outlets can poison an intake. Sewage overload backs up and harms health. Treatment creates sludge requiring waste handling. Essential services can reserve water during shortages; rationing reduces consumption but harms well-being and output.

Expansion: storm drains separate from sewage, permeable surfaces, detention basins, flood plains, levees, droughts, seasonal river flow, desalination, water recycling, aquifer depletion and industrial treatment requirements. Flooding respects terrain and capacity. Water exports use metered connections and leave local reserves visible.

Acceptance: cut a main and downstream buildings lose service; restore it and stored/production-limited recovery occurs. Place an intake downstream of untreated sewage and quality worsens. A power outage reduces pumping; water storage delays the impact. No negative reservoir inventory.

## Implemented checkpoint — 2026-11-30

Separate square-grid pipe and sewer layers now carry finite monthly flows. Local roads include basic conduits; standalone larger mains can cross disconnected street districts. Combined water works, wells, treatment plants and initially empty water tanks have real capacities and power dependencies. Waste is proportional to delivered water; failed collection/treatment prevents normal consumer operation. Tanks fill from unused pumping and discharge conserved inventory. Utility cut/repair tools, overlays, live delivery preview, and per-tile inspector are playable.

Pressure/elevation, aquifers, river sources, contamination, treatment quality/sludge and storm drainage remain planned. Current water units are game balancing values, not physical cubic metres.


Factory-load follow-up (2026-12-03): industrial water requests now scale from 25% standby to 100% with storage-supported planned output. Sewage demand continues to follow actually delivered water. Idle factories retain service needs; missing delivery can prevent operation. This adds no pressure, aquifer or treatment-quality model. See [industry](06-industry-and-trade.md).


## Stable report aggregation (2026-12-03)

Water delivered/charged and sewage treated now sum in the existing deterministic demand/storage order, alongside the power-report correction described in the energy checkpoint. Utility flow and per-building allocations remain unchanged; the change removes map-iteration rounding variation in aggregate reporting. Dense/sparse fractional-load and storage tests verify exactly repeatable analysis, conservation and unchanged city state. Two repeated populated 256 × 256 save states matched completely after six updates; this is bounded same-build evidence rather than a universal determinism or scale-performance claim.
