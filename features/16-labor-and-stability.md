# Labor, employment, resentment, and unrest

Confirmed user requirement (2026-11-30): a labor meter showing how population is employed across sectors; excessive unemployment increases resentment and can cause riots, with multiple other possible causes.

This is the target for the fuller labor/social model. Current backend employment uses a simplified 50% workforce proxy and pooled jobs. It must not be presented as a completed demographic, wage or riot simulation.

## Labor dashboard

Show employed headcount and full-time-equivalent jobs by sector, as both a share of employed workers and a share of total residents. Display the denominator explicitly. Sectors include agriculture/food, industry/construction, retail/hospitality/tourism, transport/logistics, utilities, healthcare, education/research, administration/police/fire, finance/offices and later aerospace/space.

Separate total population, working-age population, labor force, employed, unemployed seeking work, students, retired residents and people otherwise outside the labor force. Unemployment rate is unemployed job-seekers divided by the labor force; it is not everyone without a job divided by all residents. Workforce participation, underemployment, job vacancies, unfilled shifts, wages, household income and skill shortages are distinct indicators.

Use actual backend employment allocation, not a decorative sector pie chart inferred from building counts. Jobs require operating facilities, trained staff and reachable commutes. Vacancy and unemployment can coexist when skills, wages, accessibility or shift timing do not match. Immigration should not displace existing residents from available work through an allocation artifact.

Provide citywide, district and skill/education views with trends, recent layoffs/hiring and attributable causes. A power outage, factory closure, trade interruption, relocation, high fares or missing transport can affect employment. Report household affordability and job access together. Training improves employability over time rather than instantly moving workers between sectors.

## Resentment and grievances

Track separate contributing pressures rather than a single unexplained happiness penalty: sustained unemployment/underemployment, unaffordable housing, shortages, utility failures, pollution, health/safety problems, excessive taxes, unequal service access, unpopular policy, displacement, corruption and wartime hardship. Demographic/skill groups and neighborhoods can experience different pressures.

Show the resentment index, its recent trend and named causes with contributions, affected population and persistence. Short-lived disruptions can recover quickly; entrenched problems may require sustained improvement. City averages must not hide concentrated hardship.

## Escalation and response

Use a readable sequence: grievances and warning notices, organized complaints/petitions, demonstrations/strikes, and potential riots when severe unresolved pressures persist. A peaceful protest is not automatically a riot. Events have location, participants, causes, duration and demands; consequences may include interrupted roads/transit, closed businesses, lost revenue, fires, damage and displacement.

Employment programs, training, better commutes, housing supply, service restoration, targeted relief, tax changes and communication can address causes, at actual budget/resource cost. Police/fire/medical services manage immediate safety and damage. Policing alone does not erase unemployment, rent burdens or supply shortages. Heavy-handed responses can worsen grievances; the game remains a city-management simulation rather than a tactical suppression game.

All grievance, event, labor, damage and recovery state runs in the Go backend and persists. Difficulty/world settings can tune disruption severity, with clear effects on progression/achievements if those are implemented. The player needs warning time and viable recovery tools; avoid unexplained random city destruction.

## Acceptance

- A sustained unemployment rise appears in the labor meter and increases the attributable resentment component over time.
- A skill mismatch can leave both vacancies and unemployed residents; education/transport/wage changes address the specific mismatch.
- Pollution, shortages or housing unaffordability can generate unrest even with low unemployment.
- A warning escalates only under explicit conditions, and relief that addresses the underlying cause reduces the pressure.
- Closing a critical route can affect employment, trigger grievances and later unrest; restoring access changes both employment and recovery trends.
- Sector totals reconcile with employed workers, and population/labor-force totals reconcile with their respective categories. No citizen is counted twice across exclusive categories.
- Riot damage, fires, fiscal losses and reconstruction use existing city infrastructure/resource rules rather than separate free resources.

## Implemented checkpoint — 2026-11-30

- **Labor dashboard (`labor.go`):** Reconciles total population into working-age (labor force + not in labor force), students, and retired; reports employed, unemployed seeking work, explicit unemployment rate (`unemployed ÷ labor force`), participation rate, vacancies, skill-mismatch vacancies, and sector-by-sector employment reconciled strictly with actual allocated workers.
- **Resentment & unrest escalation:** Tracks attributable grievances (Unemployment, Food shortage, Utility failure, High taxes, Severe pollution, Crime & safety), escalating through `calm → grievances → protest → strike → riot` with visible map markers, fiscal/fire impacts mitigated by policing, and Workforce Training + Targeted Citizen Relief policies alongside root-cause recovery. Detailed household wages, rent markets and transit-blockading strikes remain future expansion.


## Agricultural production coupling (2026-12-03)

Farm output now consumes the same beginning-of-month agriculture allocation used by the labor model. Destination components share their agriculture staffing fraction across farms; these pooled fractional credits reconcile with sector employment, without adding a second set of commuter trips. New arrivals work from the following month, and final labor totals may change after population updates. The completed farm inspection reports the historical staffing share and resulting crop. Zero allocated agricultural workers means zero harvest.

This is the first production staffing coupling: factory output, food-store handling and research still follow their existing service rules. Exact individual worker assignments, live next-month staffing forecasts and comprehensive facility staffing remain unfinished. Full native/race tests and browser regressions passed; an independent UI-only player verified road isolation, metro worker access, road recovery and saved staffing records, with no confirmed farming correctness failures. See the food checkpoint for evidence limits and remaining usability findings.


## Industrial production coupling (2026-12-03)

Factories now share the same beginning-of-month transport/labor allocation as farms. Their industrial employment fraction scales nominal output before storage clipping. Completed inspection distinguishes missing-worker output from storage-held output, and preserves fractional district staffing through save/load. A worker route cut or passenger-service suspension can stop new goods even when frontage and utilities remain ready; restoring access can restart production. Full stores retain job positions. Final employment after arrivals/departures may differ from the production snapshot.

Factory utilities and emissions still follow the storage-based load ceiling, and food-store handling, laboratories and other services retain their existing service rules. Exact worker assignments, live next-month forecasts and comprehensive facility staffing remain unfinished; see the industry checkpoint for validation scope.


## Laboratory production coupling (2026-12-03)

Manufacturing labs now consume their pooled education/research staffing share from the same beginning-of-month allocation as farm and factory output. Zero staffing stops research progress and manufacturing research charges; new residents contribute the next month, and the 24-resident prerequisite uses beginning population. Completed Strategy/lab inspection records distinguish actual research charges from the configured budget. Education is a beginning-month productivity bonus; hard qualification gates and separate named researcher assignments remain unfinished. Space-campus research and other services retain their prior rules. See the research checkpoint for the full formula, completion spending and compatibility limits.


## Food-store intake staffing (2026-12-03)

Food stores now share beginning-month transport/logistics staffing with other transport jobs. Their share scales the nominal farm-surplus intake limit after household meals; zero allocated staff means zero replenishment. Multiple stores divide existing sector credits, and new arrivals enter the following month. Completed inspection reports allocated staff, staffed intake limit and actual receipts. This does not add outbound household-pickup staffing, individual handlers, wages or physical cargo queues; existing stocked food can still serve reachable homes under existing service rules. See the food checkpoint for conservation and validation scope.
