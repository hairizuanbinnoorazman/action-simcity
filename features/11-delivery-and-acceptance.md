# Delivery and acceptance

## Milestones

| Stage | Required outcome | Exit evidence |
| --- | --- | --- |
| Prototype | Interactive large tile map, network building, utilities, zoning, growth, basic stocks and budget, local save | Reproducible simulation checks and independent play report; limits disclosed |
| Foundation A | Terrain/construction tools, households, jobs, finance, water/power, food/industry, roads/bikes | Build a solvent settlement; broken links and shortages propagate correctly |
| Foundation B | Expressways, trains, metro, LRT, street trams, buses, walking, freight and real route operations | Multimodal district runs with capacity, transfers and explainable demand |
| Foundation C | Services, environment, scenarios, accessibility, persistent saves and large-map performance | Independent full city playthrough and benchmark ladder pass |
| Expansion | Deep utility flow, seasons, materials, advanced services, research and technology adoption | Research investment changes actual production and measurable outcomes |
| Regional | Rival economies, leadership, trade/resource transfers, optional strategic warfare | Trace shipments, opportunity costs, AI constraints and war/recovery |

## Cross-system checks

1. Build farms → processing/storage → markets → homes with road access, power and water. Growth follows supplied needs, jobs and housing capacity.
2. Interrupt power to pumps; storage drains and downstream service fails with linked alerts. Restore supply and recover without duplicating water.
3. Replace congested commutes with cycling, feeder LRT and metro. Verify journeys, mode share, crowding and spending against a baseline.
4. Connect freight railway to an industrial district. Verify load/unload, delivery, inventory and truck demand; isolated track provides no benefit.
5. Fund research while preserving essential budgets; adopt an efficiency upgrade and compare costs. Rival market share reacts to price and reliability.
6. Redirect supplies to a neighbor; compare origin, transit, destination and loss ledgers. Military demand uses the same logistics.
7. Save/reload each stage and compare population, balances, stock, networks, active orders and technology state. Reject invalid saves safely.
8. Scale through map/population targets in 02. Record hardware and p50/p95 frame/tick times; do not infer large-map performance from empty terrain.

## Fresh playtesting

A fresh subagent receives only launch instructions and player goals, not implementation details or a prescribed success path. It should try to establish a growing city, discover controls, build transit, provoke a shortage, recover, and save/reload. Record actions, observations, confusing behavior and missing features, with severity and reproducible steps. Preserve negative findings; a passing code check is not evidence that the game is fun or complete. Distinguish browser interaction from headless simulation exercise.

## Explicit additional scope

Buses/BRT are Foundation; ships, cargo ports, marinas, passenger/cargo airports and private jets are Expansion. A research- and investment-driven space industry with expendable-to-reusable rockets is advanced/Regional scope, with full acceptance criteria in [14](14-air-sea-and-space.md). These are requested deliverables, not optional decorative assets.

Tourism must include expos, large malls, concert halls and designer landmarks with actual visitor demand and transport/service costs. Pollution needs distinct air/water/soil/noise meters and overlays, with carbon separate. See [15](15-tourism-venues-and-environment.md). The user also requires the simulation backend in Go/Rust; the Go implementation and its verification gates are documented in [13](13-backend-architecture.md).

## Open design decisions

Square-grid construction is confirmed by the user (2026-11-30); preserve it. Remaining decisions: engine/framework for the production game; exact physical map scale; lane/rail simulation fidelity; target hardware; visual style; economic time scale; degree of tactical warfare; AI state count; multiplayer scope. Prototype choices do not silently settle these production decisions.
