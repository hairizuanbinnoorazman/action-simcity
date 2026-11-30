# Industry, resources, logistics, and trade

Foundation resource families: construction materials, food, fuel, consumer goods and machinery. Expansion separates timber, stone, ore, coal, oil, chemicals, steel, concrete, electronics, pharmaceuticals and advanced components. Every resource declares units, storage rules, shelf life where applicable, substitution and transport compatibility.

Example chains (illustrative recipes, subject to balancing): ore + fuel → steel; limestone + energy → cement; steel + components → machinery; crops + water + energy → food. Factory throughput is bounded by inputs, labor/skills, utility capacity, equipment and outbound storage. Output stops when warehouses are full. Extraction depletes finite deposits; recycling substitutes some virgin inputs.

Build mines, forestry, industrial parks, processors, warehouses, cold stores, distribution centers, truck depots, rail terminals and ports. Vehicles consume time and capacity; reservations prevent the same stock being promised to two buyers. Trade orders distinguish requested, reserved, in transit, delivered, cancelled and lost cargo. Payment terms, insurance and spoilage are explicit.

Markets respond to demand, inventories, quality and delivered price. Residents purchase within income constraints; industrial tax rates influence profitability and employment. Imports can sustain a city but create exposure to price shocks and blockades. Exports compete against rival suppliers rather than generating infinite guaranteed revenue.

District policies control pollution standards, logistics windows, subsidies, workforce training and production specialization. Show recipe inputs/outputs, cost per unit, labor shortages, bottlenecks, stock days, transport queues and profit sources.

Acceptance: doubling factory capacity without enough inputs does not double output. A rail-terminal closure delays cargo and raises storage use. Research can reduce energy per unit, but adoption requires investment. A diverted shipment leaves its previous buyer visibly short.

## Playable freight checkpoint (2026-11-30)

Freight terminals now reserve actual goods from current factory output, move them along continuous heavy railway, unload into finite terminal stores, and supply shops in the receiving terminal's road catchment. Factories and shops choose their nearest supplied terminal by road distance. Reservations exclude cargo from shared available stocks; first/last-mile commerce uses the road-pool baseline when rail stock is unavailable. Reports distinguish rail-supplied and road-pool shop goods, loading/unloading, stores, transit cargo and dispatch cost. Cargo moves up to 24 track cells/month with 12 goods/month terminal handling and 48-unit storage. Cuts hold shipments; restoring the original route resumes them. Save/load retains cargo and progress, rejects malformed routes/overbooked storage, and demolition salvages stored/incoming goods. Passenger services cannot substitute for cargo infrastructure.

This closes the initial goods-only load/travel/unload loop, not the complete industrial system above. Factory production and ordinary road deliveries otherwise still use shared city stock. Detailed road freight vehicles/congestion, food/material chains, port/airport intermodal freight, rail dispatch controls/signals/shared passenger capacity, alternate-route recovery, and per-factory input/output inventories remain required.
