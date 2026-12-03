# Authoritative Go simulation backend

The user explicitly requested moving all simulation to the backend, using Go or Rust for performance (2026-11-30). Go is selected and implemented. The square-grid construction choice remains unchanged.

## Responsibility boundary

The Go server owns the currently implemented construction rules, terrain/city state, utility flow/storage, employment/transport routing, transit settings, civic coverage/funding, schooling/education, police/fire incidents and response, growth, taxes/budgets, research, resource reservations/delivery, simulation clock, validation and persistence. New regional, tourism, air/sea/space and pollution models must follow this boundary.

The browser sends commands, displays server snapshots and renders map/vehicle interpolation, controls, charts and previews. It does not compute authoritative simulation ticks, balances, growth, service delivery or saves. Read-only browser snapshots are diagnostics, not a writable server state interface. Display-side coordinate lookup, utility-layer styling and visual animation are rendering work.

The previous JavaScript model is retained under tests/reference solely for regression fixtures; it is not shipped as a simulation runtime or served by the Go application.

## Command and clock model

One Go owner goroutine serializes commands and ticks for the city. HTTP handlers serve immutable cached snapshots independently. Build batches are bounded; server validation checks cost, occupancy, networks, policies and resource availability. Request IDs deduplicate recent accepted commands, including across restart. Destructive reset/import/load operations check the expected revision so a stale browser cannot silently replace a newer city.

A server-owned timer controls pause/speed and monthly progression. Multiple browser views do not create multiple clocks. Server-instance identifiers invalidate cached revisions on restart; a connected browser reloads and rehydrates from the new instance. Closing tabs does not pause a running server world. Restart restores persisted city state and starts paused; elapsed server downtime is not simulated. Native simulation and API transport costs are measured separately.

## Persistence and import

The server writes live.json after committed commands and months, plus a separate checkpoint.json for manual Save/Load. Atomic replacement, file/directory synchronization and an exclusive save-directory lock protect ownership and persistence. The latest 256 accepted request receipts are persisted with world state; this is a bounded replay window, not a permanent transaction-history database.

Invalid imports are rejected before replacing the world. Earlier readable and compact browser saves are imported through server validation. New gameplay saves do not depend on browser local storage. Export is generated from server-owned state.

## Current deployment scope

A local Linux Go 1.26 application serves the UI and API, using the standard library and no JavaScript runtime for simulation. Default binding is loopback and one save directory holds one shared city. This is a development/single-owner server with multiple synchronized views, not a completed account/permission/multiplayer system. Public hosting, authenticated player ownership, multiple independently permissioned cities and horizontal world partitioning remain production work.

## Verification gates

Native Go tests cover mechanics and parity with the former model; the race detector checks concurrent server paths. Server tests cover shared state, request replay, actual process shutdown/restart and browser reconnection, persistence, checkpoint restoration, command rollback on persistence failure, exclusive save ownership, concurrent resource dispatch, invalid imports and browser-independent ticking. Browser tests cover UI commands, save/import/export, multiple contexts, closed-tab progression and absence of browser simulation modules. Independent playtesting is recorded separately, including negative findings.

Benchmarks must report hardware, workload, population, samples and excluded costs; selecting Go does not itself prove a performance target. The larger production map/population goals remain subject to their own gates.

## Design references

[Unity's authority overview](https://mp-docs.dl.it.unity3d.com/netcode/2.3.2/terms-concepts/authority/) describes a server-authoritative instance running a shared simulation. This project's city-specific implementation is native Go, not Unity. [MDN's Web Workers overview](https://developer.mozilla.org/en-US/docs/Web/API/Web_Workers_API) distinguishes a browser background thread from a backend; moving work to a browser worker would not satisfy the user's backend requirement.


Map-dimension follow-up (2026-12-03): reset commands accept `mapSize` 128 or 256 (omitting it preserves the default 128 creation behavior). The catalog advertises available sizes, while all simulation workspaces and bounds derive from the immutable world being analyzed. Readable saves/checkpoints/restarts retain `size`; legacy compact tuple decoding remains 128-only. Unsupported sizes or inconsistent tile counts reject before analysis. Shared clients adjust geometry after a cross-size reset/load/import. This keeps the single-owner model and immutable snapshot publication, with no mutable global dimensions. Whole-state serialization/transport is still a scale limitation.
