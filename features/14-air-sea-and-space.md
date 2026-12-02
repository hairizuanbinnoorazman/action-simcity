# Buses, maritime transport, aviation, and space

Confirmed user scope (2026-11-30): buses; ships including marinas and cargo; passenger/cargo flights and expensive private jets; rockets progressing from expensive basic launches to cheaper reusable launch systems through research and investment in the space sector.

This is the design target. See the root README for the implemented subset; inclusion here is not an implementation claim. All authoritative operations, inventories, budgets, research and contracts belong in the Go backend. Browser vehicles are visual representations of server services.

## Buses and BRT — city-building Foundation

Local, express and feeder routes connect homes, jobs and schools to rail stations. Bus stops, depots, vehicle purchases, maintenance, fleet size, fares and headway are explicit. Ordinary buses share road capacity; bus lanes and BRT corridors trade road space and capital cost for reliability. Electric buses require research, charging capacity and grid supply; diesel vehicles require fuel deliveries. Accessible stops, walking links and transfers are part of door-to-door routing.

Acceptance: a feeder bus makes a previously impractical rail journey competitive. Suspending the feeder removes that access; isolated bus stops create no passengers. Bus-lane priority changes travel reliability and road congestion rather than applying a generic housing bonus.

## Maritime transport — city expansion

| Service | Infrastructure and demand | Tradeoffs |
| --- | --- | --- |
| Urban ferries | Navigable water routes, terminals, walking/transit access; commuter demand | Crossing/transfer time, fleet headway, weather and waterfront space |
| Intercity passenger ships/cruises | Passenger terminal, customs/service capacity and outside connection | Tourism income, peak crowds, pollution and last-mile congestion |
| Cargo ships | Container/bulk/liquid cargo terminals, warehouses, cranes, road/rail access | Berth throughput, storage, approach channel capacity and inland distribution |
| Marinas | Mooring berths, leisure boats/yachts, fueling, maintenance, waterfront access | Visitor spending and prestige against land cost, noise and shoreline access |

Water connections use a navigable graph rather than treating all coast tiles as equivalent. Terminal depth/channel capability is modeled in game categories, with bridge clearance, restricted waters and queues. Vessel compatibility and terminal cargo types matter. Expansion can add dredging, dry docks and shipbuilding research. A marina is not a substitute for a freight port.

Acceptance: cargo stops when the inland railway/road distribution bottlenecks or terminal storage fills. A ferry route has no ridership without reachable destinations. More marina berths only earn revenue when leisure demand, access and service quality support occupancy.

## Aviation — city expansion

- Passenger airlines: airport modules, terminal gates, runways, stands, baggage handling and ground transport. Flight demand follows population, business activity, tourism, fare and reachable external cities.
- Cargo flights: dedicated cargo apron, handling equipment, warehouse/cold-chain capacity, customs and truck/rail distribution. High transport costs favor time-sensitive or valuable goods; ordinary bulk cargo generally benefits from lower-cost alternatives in the game economy.
- Private jets: expensive aircraft, general-aviation terminal, hangars and business/wealthy visitor demand. High fees per movement compete with runway slots, land and noise limits; they do not provide mass-transit capacity.

Runway/airspace slots, weather closures, maintenance and compatible aircraft classes constrain operations. Airlines can be contracted or city-owned in later progression. Subsidies, airport charges and quiet-hour policies affect profitability and neighbors. Fleet technology can improve efficiency but requires adoption and capital spending.

Acceptance: adding cargo aircraft without handling/storage capacity cannot increase delivered cargo. A private-jet terminal with no wealthy/business demand remains underused. An airport disconnected from the city loses passenger appeal even with spare runway capacity.

## Space sector — advanced research and regional competition

Space development is an economic specialization built on the functioning city. It requires skilled labor, research institutions, advanced manufacturing, energy/water, suppliers, freight access and investment. It competes for funding and industrial capacity with civilian needs and other strategic sectors.

Facilities: engineering/research campus, test facilities, component/vehicle manufacturing, integration halls, launch complex, tracking/range control, payload processing and, later, recovery/inspection/refurbishment facilities. Land reservation, exclusion zones, noise, environmental effects, insurance and recovery/reconstruction are city-planning concerns. No real rocket construction specifications are implied.

| Stage | Unlock and investment | Result and continuing cost |
| --- | --- | --- |
| Basic expendable launch | Initial space program, research, manufacturing and launch-site capital | High cost per launch, low cadence and limited payload categories |
| Reliable orbital service | Testing, workforce development, operational experience and quality systems | More dependable contracts; recurring manufacturing and launch expense remain |
| Recovery demonstrations | Research plus test/recovery facilities and specialist staff | Development spending and uncertain early recovery; no instant operating discount |
| Partial reuse | Proven recovery, refurbishment capacity and upgraded integration operations | Some hardware can be reused; inspection, transport, repairs and turnaround still cost money/time |
| Mature reusable launch | Further research, reliable recovery, repeated operations and sustained sector investment | Potentially cheaper service at sufficient utilization; fleet life and infrastructure upkeep remain |
| Advanced capacity / new markets | Further technology, specialized supply chains and contracted payload demand | New payload/service opportunities with higher capital exposure |

The intended fantasy is a city developing a SpaceX-like reusable-launch business through sustained research and industrial execution, using original game names/assets. The table describes proposed game progression, not factual specifications or pricing for any real company.

Research unlocks a design; factories and facilities must be upgraded before it operates. A city may license technology, collaborate with another state, or develop its own. Reliability, operating history, supply interruptions and skilled-worker retention affect commercial readiness.

Contracts include satellite deployment, research payloads, communications infrastructure and later cargo missions. They specify payload units, deadlines, payment milestones, reliability requirements and penalties. Booked demand, launch slots, inventory and vehicles are reserved consistently; one payload cannot be sold or launched twice.

Reusable vehicles track build cost, flights, condition, recovery outcome, turnaround, refurbishment expense and remaining useful life. Cost per delivered payload unit includes research/capital amortization, manufacturing, operations, recovery, repair, insurance and utilization. Low demand can make a sophisticated reusable program less profitable than a modest older service. Technology alone does not guarantee market leadership.

Regional AI cities develop their own sectors subject to their own workforce, funds and supply constraints. Market leadership follows a rolling share of completed contracts, price, capacity, quality and reliability. Competition, licensing, trade and talent attraction create alternatives to war. Launch resources use the same civilian/strategic resource ledger, exposing the cost of diversion.

Acceptance: a city with sufficient research and industry can unlock reuse, invest in adoption, recover vehicles and eventually reduce cost per delivered payload under sufficient demand. A research-rich but underfunded city cannot launch nonexistent vehicles. A low-utilization program can lose money. A rival can win contracts through lower delivered cost or reliability; leadership is not a permanent first-unlock reward.

## Delivery order

Complete buses and city logistics first. Add ferries, cargo ports/marinas and airports after stable land-based networks and freight. Add the space-sector progression when research, skilled labor, industrial recipes, regional contracts and market competition are functioning. Preserve the entire requested end state while delivering these stages; the roadmap does not redefine the final scope.

## Implemented checkpoint — 2026-11-30

- **Buses & BRT:** Bus depot, Bus/BRT stops, and dedicated Bus/BRT lanes operate in `transport.go` with fleet/fare controls, reliability differentiation, multimodal rail transfers, and animated road vehicles.
- **Maritime:** Navigable water graph (`WaterComponents`), urban Ferry lines between river/canal terminals with animated ferries, waterfront Marinas (leisure demand/revenue), and 2×2 Cargo ports (inland-connected goods exports). Intercity cruise terminals and dredging remain future expansion.
- **Aviation:** 2×2 Passenger airports, 2×2 Cargo airfields, and Private jet terminals with runway slots, component connectivity checks, air-cargo exports, premium visitor demand, and air/noise/carbon tradeoffs.
- **Space sector:** 2×2 Space R&D campus, 2×2 Launch complex, and 2×2 Recovery & refurb pad driving 5 progression stages (Basic expendable → Reliable orbital → Recovery demonstrations → Partial reuse → Mature reusable launch), explicit research-vs-adoption upgrades, vehicle manufacturing/refurbishment/retirement lifecycles, reliability-gated regional contracts, cost-per-payload tracking, and rolling market share against AI rivals (Harbor Orbital & Highland Launch).


## Immigration and border processing (confirmed 2026-12-01)

Immigration processing belongs inside airports and passenger-capable ferry/seaport buildings rather than a separate building the player must attach. Cargo-only imports do not create passenger immigration demand. For roads, a connection reaching the map boundary automatically creates its road border checkpoint; this includes the starter west connection and any later road crossing the edge. “Corner of the map” is interpreted as the boundary, not only the four corner cells. Road removal must remove access without leaving a floating gateway.

Future arrival allocation must identify each gateway, its passenger/immigration throughput, queues and inland route. Road checkpoints share finite road capacity with cars, buses and cargo; freight congestion can delay arrivals. Integrated passenger gateways must account for service schedules, arrival cohorts, processing and onward transport to actual housing capacity. No gateway creates residents before processing and a reachable home; unavailable gateways hold or reroute arrivals explicitly. Inspectors must distinguish tourist visits, new residents, crews and freight/customs rather than conflating cargo with immigration.

Gateway discovery and monthly immigration allocation are implemented in the checkpoints below. Onward public transport is added in the later checkpoint below. Detailed international carrier/crew/tourist schedules, staffed processing and individual moving vehicles remain open.

### Gateway discovery foundation — 2026-12-02

Full backend snapshots now expose `analysis.passengerGateways`, a deterministic physical-access inventory. Contiguous compatible boundary road cells form one automatic checkpoint; separate crossings remain distinct even when connected inland. Removing a boundary road updates the inventory immediately. Passenger airports, private jet terminals and ferry terminals appear with facility eligibility and failure reasons. Cargo airports, cargo ports and leisure marinas do not count as passenger gateways. Ferry eligibility requires externally connected water and local utility/road access, independently of whether an urban ferry route exists.

At this discovery checkpoint, the inventory did not yet process arrivals, reserve seats, allocate inland routes or gate housing growth. `eligible` describes physical facility access, not an operating international service. Passenger seaports, schedules, conserved arrival queues and traffic-sharing allocation remain pending as specified above.

### Passenger seaport facility — 2026-12-02

Air & Sea now includes a dedicated 2×2 Passenger seaport: $3,600 construction, $28 monthly upkeep, 24 transport-sector jobs, 4 power and 2 water/sewer demand. It uses level dry land with local road frontage and adjacent navigable water connected to the map edge. The active-facility count appears under Tourism; losing utilities, frontage or the external water path disables operation. Its own maritime air/water/noise/carbon footprint is included. It has no cargo-import/export function and does not require a second local ferry terminal. Construction/inspection, footprint demolition, autosave and passenger-gateway discovery use the regular backend paths.

This facility checkpoint provided physical international passenger access. Monthly immigration services are added below; tourism arrivals through the terminal, detailed international carrier schedules and onward public transport remain pending. The active count alone must not be interpreted as completed journeys.

### Monthly immigration allocation — 2026-12-02

All new housing population now passes through an identified passenger gateway. Supported homes request up to four people per month; a booking is not a resident. Persistent cohorts distinguish people outside the city from those waiting at a gateway. FIFO cohort processing checks available housing/job/food/service admission, a complete inland road path and finite capacity on every road cell before settlement. A home with no reachable available gateway receives no teleport growth. Existing residents remain governed by the normal migration/departure rules; this model does not yet add births.

Default monthly external service seats / processing places: road checkpoint 32/32, passenger airport 24/16, private jet terminal 4/4, international ferry 8/8. Passenger seaport ships carry up to 32 booked people in even-numbered months; terminal processing handles 16 every month, including people waiting from an earlier sailing. Airport and private immigration flights reserve runway slots before other passenger operations. International ferry service is distinct from the local two-terminal ferry fleet. Cargo-only ports/airfields and leisure marinas do not admit immigrants. Gateways with no operating utility/road/water access cannot board or settle cohorts.

At this initial allocation checkpoint, inland arrival travel used cars: two people per car, rounded up per admitted cohort, one way. Every path cell is reserved, independently of the 120-journey display limit. Existing general-road backlog reduces available admission capacity; public backlog covered by protected BRT capacity does not consume the general road allowance. In the monthly road ledger these reserved car passes are served within general road capacity before other new commute/freight demand competes for the remainder; public-only BRT capacity remains protected. Consequently new arrivals can delay other road demand, and accumulated freight/bus/car queues can hold future arrivals. This is an explicit admission priority in the aggregate monthly traffic model, not FIFO lane-level vehicle physics. A cohort may wait on its chosen shortest modeled road route instead of trying every alternative.

Gateway closure or route/housing/food failure holds bookings explicitly. Removing the gateway/home or filling the home cancels remaining applicants without subtracting city residents. Road-checkpoint regrouping that removes a cohort's anchor is recorded as gateway removal; new bookings can use remaining crossings. Queue identities/stages, immutable reports, route traffic and population totals survive cloning, autosave, checkpoint restoration and restart. Conservation includes overall people and outside/waiting stages, and settlement reconciles with the population migration ledger.

City guide shows the queue equation, gateway limits/schedules and home hold reasons; gateway/home inspectors show readiness and completed-month allocation. Tourism/aviation reports separate immigration ships/flights and arriving people from visitors and cargo. The later checkpoint below adds onward transit seats. Family/demographic preferences, staffing-limited border officers, carrier economics, tourist immigration queues and strategic/military movement remain unfinished.

Independent UI review confirmed a zoned town retains local utility/job operation but stops new arrivals after its border connection is cut, then resumes after reconnection. Its complaints drove a compact top-of-guide arrival summary, live road-reachable housing counts, visible hold reasons, safe map/inspector shortcuts, nominal service-limit labels and clearer solar/sewage starter guidance. Full gateway queues remain distinct from homes unable to make any booking; both cases now have an explicit explanation.

### Onward immigration transit — 2026-12-02

Arrivals first try the existing car route and its finite road allowance. If driving is disconnected or has no remaining admission capacity, the Go allocator can choose a walking-plus-public-transport itinerary using the same operational bus/BRT, rail, metro, LRT, tram and ferry graph as commuters. A real ride is required; walking access and egress do not become invented car movements. Motorway checkpoints without pedestrian access still need a local road driving path; park-and-ride transfer is not modeled.

Transit seats use one-way boarding units shared with workers. Current commuters' planned demand is deducted before admission, and every immigrant boarding—including transfers and repeated boardings of the same line—reserves one seat and pays the configured fare. Final worker planning deducts those reservations, so total line occupancy never exceeds its monthly budget. Hypothetical future commuters do not claim every seat and deadlock the first arrivals. Newly settled workers may have to wait until the next month to commute if arrival journeys used the remaining seats. Actual commuter allocation can change with the new population, as in the existing pooled job model.

An airport/seaport transit arrival creates no car trip. A road-checkpoint transit arrival reserves only its outside-road entry cell (two people/car, rounded up); its subsequent walking/ride path does not count as driving across disconnected districts. Operated fleet traffic is counted once, independently of ridership. Immigration reports keep complete boarding totals and fares outside the 120-journey sample; line cards distinguish immigration boardings within total one-way rides. Suspended/broken/full services hold or prevent bookings explicitly. Road-only gateway reach counts are labeled as such; transit can reach additional homes.

This remains the aggregate monthly service model: line-wide seat budgets, shared both directions, rather than individual departures or per-segment load. It does not create per-person wallets, park-and-ride, luggage, accessible transfers, carrier contracts or physically queued buses/trains. Existing road-pressure modeling remains distinct from individual vehicle completion.

Fresh independent play confirmed metro immigration into road-disconnected housing, suspension/restoration and save/load. Its follow-up verified actionable suspended-line reasons and fleet shortcuts, a running-service objective, human endpoint labels, station-placement guidance and a historical arrival-route highlight with exact boarding/alighting stops and walking links. Route previews are sampled completed allocations, not live routing guarantees. Native tests additionally cover transfers, repeated boardings, current-commuter seat protection, initial-admission deadlock, fares, malformed saves and restart without replay.

Gateway-rooted forward searches preserve boarding direction and retain at most eight route trees per allocation pass. Boarding/alighting road components reject impossible requests before search; frontage lists are reused. Equal-cost routing is deterministic. This bounds route-search memory independently of the number of receiving homes; it does not establish streamed-map or 100k-resident performance.
