# Visitor economy, major destinations, and pollution

Confirmed user scope (2026-11-30): expo/convention centres, large malls, concert halls and designer buildings that bring tourists; a pollution meter. These are part of the full game design, not claims that they are already implemented.

## Destinations and events

| Destination | Visitor demand and operation | City-planning tradeoffs |
| --- | --- | --- |
| Expo / convention centre | Scheduled trade fairs, exhibitions and conferences; exhibitors, business visitors, event calendar, booking and venue capacity | Hotels, airport/rail links, deliveries, catering, security, cleanup and peak transport loads |
| Large malls | Tenant mix, retail demand, leisure spending, anchor tenants, workforce and delivered goods | Land/parking, transit access, competition with neighborhood shops, logistics and waste |
| Concert halls / event arenas | Performers, ticket sales, booking costs, audience appeal, seating and event schedules | Noise, crowd safety, police/medical/fire access, nightlife and simultaneous departure surges |
| Designer buildings / landmarks | Architecture, cultural value, observation/visitor facilities and recognizable city identity | High capital/upkeep, skyline/heritage context, public-space access and congestion |

Buildings have grid-aligned multi-cell footprints and visitor entrances. Public transport, cycling/walking, traffic capacity and service access determine attendance and visitor satisfaction. A large venue does not operate at full capacity merely because it was placed. Original visual designs and fictional brands can be used; real-world identities require appropriate assets/rights decisions.

Tourists are distinct from residents: they choose destinations, enter through regional transport, need accommodation for overnight stays, travel locally and spend against a budget. Day trips, business visitors, concert audiences, shoppers, cultural visitors, leisure yacht passengers and premium/private-jet travelers have different spending and travel patterns. Group/cohort simulation can support scale while conserving arrivals, occupancy, trips, bookings and departures.

Tourism attractiveness combines destination appeal, event quality, safety, cleanliness, affordability, accessibility and reputation. Hotels have occupancy and price; restaurants and retailers consume actual goods and labor. Local residents can also attend events/shop without becoming additional tourists. Imported visitors must not be double-counted as migrants or workers.

Expos and concerts create scheduled arrival/departure waves rather than a permanent flat population bonus. Events reserve venue slots and service capacity. Cancellations, poor access, shortages or pollution reduce attendance, revenue and reputation; overcrowded transit can deny boarding. Low utilization can make an impressive building unprofitable.

Designer landmarks create measurable appeal with diminishing returns and upkeep. They do not grant unlimited citywide income. Tourism income flows through businesses, fees/tickets and taxes; operating/booking/security/cleanup costs remain visible. Different city strategies can emphasize business events, shopping, culture, heritage, waterfront leisure or premium travel.

## Pollution dashboard and meters

The player gets a dashboard with separate **air, water, soil/ground and noise** indicators. Carbon/greenhouse emissions are a distinct climate metric; a low carbon footprint does not automatically mean clean local air or low noise.

Display citywide averages and worst inhabited hotspots separately, with historical trends, source contributions, affected residents, threshold legends and map overlays. Inspecting a tile/building shows exposure, cause and likely recovery time. A single citywide average must not hide a heavily exposed neighborhood. Labels distinguish live modeled exposure from last-month observations and future forecasts.

| Layer | Proposed sources and propagation | Consequences and mitigation |
| --- | --- | --- |
| Air | Industry, power generation, traffic, ports/airports; dispersion affected by weather/wind | Health, desirability and visitor appeal; cleaner technology, emissions controls and transport changes |
| Water | Untreated sewage, industrial discharge and runoff; downstream transport | Intake quality, health, fisheries and waterfront appeal; treatment, separation and source protection |
| Soil/ground | Industrial leaks, disposal sites and persistent contamination | Land/food safety and redevelopment cost; cleanup, remediation and land-use buffers |
| Noise | Expressways, rail, airports, ports, concerts and industry; distance/barriers/time of day | Resident well-being, land value, complaints and venue policies; buffers, building design, quieter technology and operating limits |
| Carbon | Fuel/energy and production inventories, including transport/space activity | Climate targets, policy/reputation and long-term regional effects; efficiency, generation mix and technology adoption |

Each model defines source units and update interval before numerical targets are set. Early game values may be abstract indexes; do not label them as measured AQI, decibels or chemical concentrations without a calibrated model. Exposures and emissions are separate quantities.

Utility sewage throughput is already modeled, but it is not yet a water-contamination simulation. The pollution dashboard and the exposure/tourism links are requested future implementation. Until those models exist, show no fabricated live pollution values.

## Cross-system acceptance

1. A well-connected expo event brings visitors, hotel stays and business spending; poor access or insufficient services limits attendance.
2. A concert ends and produces a visible departure peak; transport capacity and safe access affect the outcome.
3. A large mall needs goods, tenants, workers and customers; it can redirect spending from existing local shops.
4. A landmark attracts visitors only when its appeal, access and city reputation support demand; upkeep can exceed returns.
5. A polluted industrial district can have a bad local reading despite an acceptable citywide average. The overlay identifies its sources and affected homes.
6. Removing a pollution source changes ongoing emissions immediately, while persistent exposure/soil contamination can recover gradually according to the model.
7. Powering a venue with cleaner energy can reduce emissions while leaving concert noise unchanged. Metrics must not collapse unrelated effects into one magic score.
8. A polluting airport/space sector or noisy waterfront can create an explicit economic/livability/tourism tradeoff. Research and infrastructure investment change that tradeoff through actual adoption costs.

## Delivery

Add pollution sources, accumulation/propagation, meters/overlays and consequences alongside city infrastructure before treating tourism as a completed system. Implement visitor demand, external arrivals, hotels and spending next; then event scheduling, large malls, concert halls, expo operations and designer landmarks. All authoritative values and event/visitor ledgers run in the Go backend; the browser renders overlays, charts and animations.

## Implemented checkpoint — 2026-11-30

- **Pollution meters & overlays (`pollution.go`):** Separate Air, Water (including untreated-sewage downstream propagation), persistent Soil contamination (gradual decay & remediation), and Noise meters with both citywide averages and worst hotspots, plus separate Carbon emissions accounting, 4 live map overlays, per-tile source/recovery inspection, and clean-air/remediation funding. Values use abstract 0–100 indexes rather than calibrated physical AQI/dB units.
- **Tourism & major venues (`tourism.go`):** Hotels, 2×2 Large malls (goods consumption & local shop competition), 2×2 Expo centres, 2×2 Concert halls, and 2×2 Designer landmarks (diminishing returns). Tourists are tracked separately from residents; players book or cancel events in the Tourism panel or Tile Inspector, creating arrival/departure surges, hotel occupancy, noise/cleanup costs, and reputation changes.
