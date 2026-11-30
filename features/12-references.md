# Reference research

Reviewed online on 2026-11-30. These primary developer/publisher sources provide design precedents; this document does not assert feature parity or that historical diaries describe every current patch. The proposed design elsewhere is original synthesis.

| Reference | Supported observation | Design lesson |
| --- | --- | --- |
| [Cities: Skylines II — public and cargo transportation](https://www.paradoxinteractive.com/games/cities-skylines-ii/features/public-cargo-transportation) | Passenger and cargo modes use infrastructure connections and line management | Give modes distinct infrastructure, depots and operational constraints |
| [Cities: Skylines II — traffic AI](https://www.paradoxinteractive.com/games/cities-skylines-ii/features/traffic-ai) | Route choices consider network travel costs; maintenance affects roads | Explain route choice and include operating conditions |
| [Cities: Skylines II — electricity and water](https://www.paradoxinteractive.com/games/cities-skylines-ii/features/electricity-water) | Utility networks affect resident welfare and business efficiency | Utility failure must propagate into visible city consequences |
| [Cities: Skylines II — economy and production](https://www.paradoxinteractive.com/games/cities-skylines-ii/features/economy-production) | Production and service fees interact with city economics | Integrate industry and utility affordability |
| [Cities: Skylines II — maps and themes](https://www.paradoxinteractive.com/games/cities-skylines-ii/features/maps-themes) | Maps include external transport connections and regional themes | Treat outside access and terrain as planning inputs |
| [Transport Fever 2 — simulation overview](https://www.transportfever2.com/wiki/gamemanual/simulationoverview.html) | Demand-driven cargo and passenger travel link transport to destinations | Transport exists to satisfy actual demand |
| [Transport Fever 2 — industries and cargo](https://transportfever2.com/wiki/gamemanual/industriescargos.html) | Cargo types and industries form production chains | Display chain bottlenecks and delivery requirements |
| [Anno 1800 — official game overview](https://www.ubisoft.com/en-us/game/anno/1800) | Production chains, AI rulers and trade routes support economic growth | Tie regional strategy to the civilian production economy |
| [SimCity — official PC manual](https://eaassets-a.akamaihd.net/eahelp/manuals/simcity-manuals_PC.pdf) | Regional specialization and neighboring cities are documented | Let regions specialize and become interdependent |

No source above is evidence that this project already supports war, market leadership or million-person cities. Those are explicit design goals with their own acceptance gates.
