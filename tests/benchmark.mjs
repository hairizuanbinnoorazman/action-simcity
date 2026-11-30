import {performance} from 'node:perf_hooks';
import {createWorld,step,analyze,SIZE} from './reference/engine.mjs';
import os from 'node:os';
import {setUtility} from './reference/utilities.mjs';
const w=createWorld();w.money=1e8;w.food=1e6;
let placed=0;
for(let y=0;y<SIZE;y++)for(let x=0;x<SIZE;x++){
 const t=w.tiles[y*SIZE+x];if(t.terrain==='water')continue;
 if(y%2===0||x===0){t.road='road';for(const f of ['cable','pipe','sewer'])setUtility(t,f,2);}
 else {const n=placed++%20;t.building=n===0?'power':n===1?'water':n===2?'farm':n===3?'factory':n===4?'shop':'home';}
}
const months=Number(process.env.CITY_BENCH_MONTHS||30);const timings=[];for(let i=0;i<months;i++){const start=performance.now();step(w);timings.push(performance.now()-start);}timings.sort((a,b)=>a-b);const a=analyze(w);
console.log(JSON.stringify({node:process.version,cpu:os.cpus()[0].model,map:[SIZE,SIZE],buildings:placed,population:a.population,months,tickP50ms:timings[Math.floor(timings.length*.5)],tickP95ms:timings[Math.min(timings.length-1,Math.floor(timings.length*.95))],limitations:'Synthetic engine-only fixture; no rendering, traffic agents, physical 16km map, or production-scale claim.'},null,2));
