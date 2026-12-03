# Electricity, fuel, heat, and communications

Foundation grid: generators, substations, high-voltage transmission, local distribution, transformers, storage and outside interconnectors. Track supply, peak demand, network capacity, losses, fuel stock and reliability independently. Electrified rail and pumps draw from the same grid as households and factories.

Generation choices: wind and solar have variable output; fossil plants require delivered fuel and emit pollution; hydro depends on flow; batteries shift energy rather than creating it. Nuclear is a later technology with high capital cost, skilled staff, cooling and waste requirements. Distinguish power (MW) from stored energy (MWh).

Player choices: build reserve margin, import electricity, prioritize hospitals and pumps during rolling blackouts, upgrade bottlenecks, or accept reliability risk. Fees and subsidies affect household bills and industrial competitiveness. Insufficient distribution capacity can cause a local outage despite a citywide surplus.

Expansion adds seasonal heating/cooling demand, district heat pipes, combined heat and power, natural gas distribution, liquid-fuel depots, vehicle charging, smart-grid demand response and restoration crews. Communications adds broadband, fiber backbones and data centers; research and advanced offices need reliable connectivity, cooling and power.

Acceptance: disconnected consumers remain unpowered despite spare generation; depleted fuel halts a plant; storage discharges only within charge/capacity limits; shutting a regional import exposes the shortfall. A new data center increases both revenue potential and utility demand.

## Implemented checkpoint — 2026-11-30

Separate cable networks have per-cell throughput and prioritized allocation; local outages can occur despite total spare generation. The playable power plant produces 30 monthly game units. Seasonal solar and initially empty 24-unit batteries support stored reserves; battery charge/discharge and generator delivery are conserved, rate-limited and constrained by cable capacity. Pumps and sewage treatment depend on delivered electricity. Basic local-road conduits and standalone trunk mains are distinct placement/removal layers.

Fuel deliveries, calibrated MW/MWh, substations/voltage, grid losses, district heating and communications are still planned. The current plant does not consume fuel. Monthly game units should not be interpreted as a physical grid simulation.


Factory-load follow-up (2026-12-03): industrial power requests scale from 25% standby to 100% according to storage-supported planned production before the flow solve. Utility delivery still determines whether the factory can operate; a live post-delivery preview can differ from the completed month's load. Density/research scaling and the same cable throughput/priorities remain in force. See [industry](06-industry-and-trade.md) for the operating-load checkpoint and limits.
