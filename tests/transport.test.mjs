import test from 'node:test';
import assert from 'node:assert/strict';
import {createWorld,build,step,analyze,configureLine,save,load,SIZE} from './reference/engine.mjs';
import {planTransport,completeLines} from './reference/transport.mjs';
const put=(w,x,y,type)=>{const r=build(w,x,y,type);assert.ok(r.ok,`${type} (${x},${y}): ${r.reason}`);};
function districts(mode='rail'){
 const w=createWorld();for(let x=21;x<=30;x++)put(w,x,64,'road');for(let x=50;x<=65;x++)put(w,x,64,'road');
 for(const [x,type]of [[20,'power'],[21,'water'],[24,'home'],[25,'home'],[50,'power'],[51,'water'],[55,'factory'],[56,'farm'],[57,'shop']])put(w,x,63,type);
 for(let x=30;x<=50;x++)put(w,x,66,mode);
 put(w,30,65,{rail:'stationRail',metro:'stationMetro',lrt:'stationLrt'}[mode]);put(w,50,65,{rail:'stationRail',metro:'stationMetro',lrt:'stationLrt'}[mode]);return w;
}
for(const mode of ['rail','metro','lrt'])test(`${mode} enables real cross-district commutes and suspension removes them`,()=>{
 const w=districts(mode);const line=analyze(w).lines[0];assert.ok(line.path.length>=21);for(let i=1;i<line.path.length;i++)assert.ok([1,SIZE].includes(Math.abs(line.path[i]-line.path[i-1])));
 step(w);assert.equal(w.population,8);assert.equal(w.last.transport.transit,4);assert.equal(w.last.transport.car,0);assert.equal(w.last.transport.fares,8);assert.ok(w.last.transport.operatingCost>0);assert.equal(w.last.transport.lines[0].passengers,8);
 configureLine(w,line.id,'fleet',0);step(w);assert.equal(w.last.transport.transit,0);assert.ok(w.last.transport.unserved>0);assert.equal(w.population,4);assert.equal(w.last.transport.operatingCost,0);
 configureLine(w,line.id,'fleet',2);step(w);assert.equal(w.last.transport.transit,6);assert.equal(w.population,12);
 put(w,40,66,'bulldoze');step(w);assert.equal(w.last.transport.transit,0);assert.ok(w.last.transport.unserved>0);
});
test('protected bike route changes mode choice and journey time, not housing capacity',()=>{
 const w=createWorld();for(let x=21;x<=55;x++)put(w,x,64,'road');for(const [x,type]of [[20,'power'],[21,'water'],[22,'home'],[50,'factory'],[51,'farm']])put(w,x,63,type);w.tiles[63*SIZE+22].pop=20;
 const baseline=planTransport(w,analyze(w)).report;assert.equal(baseline.car,10);
 for(let x=22;x<=51;x++)put(w,x,64,'avenue');const bike=planTransport(w,analyze(w)).report;assert.equal(bike.bike,10);assert.ok(bike.meanMinutes<baseline.meanMinutes);assert.equal(bike.served,baseline.served);
});
test('line capacity bounds riders; fleet, fare and operating cost are accountable',()=>{
 const w=districts();const a=analyze(w),line=a.lines[0];
 // A synthetic peak cohort exercises seats without needing thousands of UI-built houses.
 for(let x=24;x<=25;x++)w.tiles[63*SIZE+x].pop=1000;
 a.groups[a.status.get(63*SIZE+55).component].jobs=3000;
 const single=planTransport(w,a).report;assert.equal(single.transit,line.capacity);assert.equal(single.lines[0].passengers,line.capacity*2);assert.equal(single.served+single.unserved,single.requested);
 configureLine(w,line.id,'fleet',3);configureLine(w,line.id,'fare',2);const newer={...a,lines:completeLines(w,a.lines)}; // Hold utility status fixed to isolate synthetic seat demand.
 const larger=planTransport(w,newer).report;
 assert.ok(larger.transit>single.transit);assert.equal(larger.fares,larger.transit*4);assert.equal(larger.operatingCost,single.operatingCost*3);
});
test('line configuration survives load; legacy saves default safely; invalid configuration is rejected',()=>{
 const w=districts();const id=analyze(w).lines[0].id;configureLine(w,id,'fleet',3);configureLine(w,id,'fare',4);step(w);assert.deepEqual(load(save(w)),w);assert.equal(analyze(load(save(w))).lines[0].fleet,3);
 const old=JSON.parse(save(w));delete old.transitConfig;assert.deepEqual(load(JSON.stringify(old)).transitConfig,{});
 const broken=JSON.parse(save(w));broken.transitConfig[id].fleet=-1;assert.throws(()=>load(JSON.stringify(broken)));assert.equal(configureLine(w,id,'fare',11).ok,false);
});
test('street tram carries commuters, loses riders at high fares, and cutting track falls back to the road',()=>{
 const w=createWorld();for(let x=21;x<=55;x++)put(w,x,64,'road');for(const [x,type]of [[20,'power'],[21,'water'],[22,'home'],[40,'factory'],[51,'farm']])put(w,x,63,type);w.tiles[63*SIZE+22].pop=20;
 for(let x=22;x<=40;x++)put(w,x,64,'tram');put(w,22,65,'stationTram');put(w,40,65,'stationTram');const id=analyze(w).lines[0].id;configureLine(w,id,'fleet',4);configureLine(w,id,'fare',0);
 const transit=planTransport(w,analyze(w)).report;assert.equal(transit.transit,10);configureLine(w,id,'fare',10);const expensive=planTransport(w,analyze(w)).report;assert.equal(expensive.car,10);assert.equal(expensive.transit,0);
 configureLine(w,id,'fare',0);put(w,35,64,'bulldoze');const fallback=planTransport(w,analyze(w)).report;assert.equal(fallback.car,10);assert.equal(fallback.transit,0);assert.equal(w.tiles[64*SIZE+35].road,'road');assert.ok(fallback.meanMinutes>transit.meanMinutes);
});
test('import rejects malformed saved passenger paths and statistics',()=>{const w=districts();step(w);for(const corrupt of [x=>x.last.transport.car='<script>',x=>x.last.transport.journeys[0].path.push(-1),x=>x.last.transport.lines[0].passengers=null]){const broken=JSON.parse(save(w));corrupt(broken);assert.throws(()=>load(JSON.stringify(broken)));}});
test('through passengers pay and wait once per line, not again at intermediate stops',()=>{
 const w=districts();step(w);const baseline=w.last.transport.meanMinutes;
 put(w,40,64,'road');put(w,40,63,'power');put(w,41,64,'water');put(w,40,65,'stationRail');const a=analyze(w);assert.equal(a.lines[0].stations.length,3);
 const through=planTransport(w,a).report;assert.equal(through.fares,through.transit*2);assert.ok(through.meanMinutes-baseline<=2.01,`${through.meanMinutes} vs ${baseline}: extra stop should add dwell/headway, not reboarding`);
});
test('fare penalty affects choice but is not reported as extra physical travel time',()=>{
 const w=districts();step(w);const id=analyze(w).lines[0].id,baseline=planTransport(w,analyze(w)).report;configureLine(w,id,'fare',10);const dearer=planTransport(w,analyze(w)).report;assert.equal(dearer.transit,baseline.transit);assert.ok(Math.abs(dearer.meanMinutes-baseline.meanMinutes)<1e-8);assert.equal(dearer.fares,dearer.transit*20);
});
test('rail-to-metro interchange charges each boarding and fails when the onward line is suspended',()=>{
 const w=createWorld();for(const [from,to]of [[21,30],[40,42],[60,65]])for(let x=from;x<=to;x++)put(w,x,64,'road');
 for(const [x,type]of [[20,'power'],[21,'water'],[24,'home'],[40,'power'],[41,'water'],[61,'factory'],[62,'farm'],[63,'power'],[64,'water']])put(w,x,63,type);
 for(let x=30;x<=40;x++)put(w,x,66,'rail');for(let x=42;x<=60;x++)put(w,x,66,'metro');for(const x of [30,40])put(w,x,65,'stationRail');for(const x of [42,60])put(w,x,65,'stationMetro');
 step(w);assert.equal(w.population,4);assert.equal(w.last.transport.transit,2);assert.equal(w.last.transport.fares,8);assert.equal(w.last.transport.journeys[0].lines.length,2);assert.ok(w.last.transport.lines.every(l=>l.passengers===4));
 configureLine(w,analyze(w).lines.find(l=>l.mode==='metro').id,'fleet',0);step(w);assert.equal(w.last.transport.served,0);assert.equal(w.population,2);
});
