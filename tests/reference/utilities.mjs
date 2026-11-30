// Monthly utility units are game-balancing values, not calibrated MW or cubic metres.
const FIELDS={cable:{shift:0,capacity:[0,24,120]},pipe:{shift:2,capacity:[0,12,60]},sewer:{shift:4,capacity:[0,12,60]}};
export const utilityLevel=(tile,field)=>((tile.u||0)>>FIELDS[field].shift)&3;
export function setUtility(tile,field,level){const shift=FIELDS[field].shift;tile.u=((tile.u||0)&~(3<<shift))|(level<<shift);}
export function bundleRoad(tile){for(const field of Object.keys(FIELDS))if(!utilityLevel(tile,field))setUtility(tile,field,1);}
const neighbors=(i,size)=>{const n=[];if(i%size)n.push(i-1);if(i%size<size-1)n.push(i+1);if(i>=size)n.push(i-size);if(i<size*(size-1))n.push(i+size);return n;};
const priority=type=>['water','well','sewage'].includes(type)?0:['clinic','fire','police'].includes(type)?1:type==='home'?2:type==='park'?4:3;
export function demand(tile){
 const type=tile.building;
 if(type==='home')return {power:.3+tile.pop*.04,water:.2+tile.pop*.03};
 const values={school:[1,.8],police:[1.5,.5],fire:[2,1.5],factory:[4,2],farm:[1,3],shop:[1.5,.5],lab:[3,1],clinic:[2,1.5],park:[.1,.3],water:[2,0],well:[2,0],sewage:[2,0],stationRail:[3,.2],stationMetro:[4,.2],stationLrt:[2,.2],stationTram:[1,.2]};
 const [power,water]=values[type]||[0,0];return {power,water};
}
class Flow{
 constructor(){this.head=[];this.to=[];this.next=[];this.capacity=[];this.initial=[];this.sealed=false;}
 node(){this.head.push(-1);return this.head.length-1;}
 edge(from,to,capacity){const index=this.to.length;this.to.push(to,from);this.next.push(this.head[from],this.head[to]);this.capacity.push(capacity,0);this.initial.push(capacity,0);this.head[from]=index;this.head[to]=index+1;return index;}
 max(source,sink){
  if(!this.sealed){this.head=Int32Array.from(this.head);this.to=Int32Array.from(this.to);this.next=Int32Array.from(this.next);this.capacity=Float64Array.from(this.capacity);this.initial=Float64Array.from(this.initial);this.sealed=true;}
  const n=this.head.length,level=new Int32Array(n),queue=new Int32Array(n),arc=new Int32Array(n),nodes=new Int32Array(n),path=new Int32Array(n),limit=new Float64Array(n);let total=0;
  for(;;){
   level.fill(-1);level[source]=0;let tail=1;queue[0]=source;
   // Stop beyond the sink layer; exploring residual edges out of the sink is unnecessary.
   for(let q=0;q<tail;q++){const u=queue[q];if(level[sink]>=0&&level[u]>=level[sink])break;for(let e=this.head[u];e>=0;e=this.next[e])if(this.capacity[e]>1e-8&&level[this.to[e]]<0){level[this.to[e]]=level[u]+1;queue[tail++]=this.to[e];}}
   if(level[sink]<0)break;
   arc.set(this.head);let depth=0;nodes[0]=source;limit[0]=1e18;
   while(depth>=0){const u=nodes[depth];if(u===sink){const amount=limit[depth];for(let j=0;j<depth;j++){const e=path[j];this.capacity[e]-=amount;this.capacity[e^1]+=amount;}total+=amount;depth=0;continue;}
    let e=arc[u];while(e>=0&&(this.capacity[e]<=1e-8||level[this.to[e]]!==level[u]+1))e=this.next[e];arc[u]=e;
    if(e<0){level[u]=-1;if(depth===0)break;depth--;arc[nodes[depth]]=this.next[path[depth]];}
    else {path[depth]=e;nodes[depth+1]=this.to[e];limit[depth+1]=Math.min(limit[depth],this.capacity[e]);depth++;}
   }
  }return total;
 }
}
function solve(w,field,producers,consumers,used=new Map()){
 if(!producers.some(p=>p.amount>1e-8)||!consumers.some(c=>c.amount>1e-8))return {delivered:new Map(),supplied:new Map(),used:new Map()};
 const flow=new Flow(),source=flow.node(),sink=flow.node(),vertices=new Map(),conduitEdges=new Map(),sourceEdges=new Map(),receiverEdges=new Map();
 for(let i=0;i<w.tiles.length;i++){const level=utilityLevel(w.tiles[i],field);if(level){const input=flow.node(),output=flow.node();vertices.set(i,{input,output});conduitEdges.set(i,flow.edge(input,output,Math.max(0,FIELDS[field].capacity[level]-(used.get(i)||0))));}}
 for(const [i,node]of vertices)for(const j of neighbors(i,w.size))if(vertices.has(j))flow.edge(node.output,vertices.get(j).input,1e9);
 const connections=i=>[i,...neighbors(i,w.size)].filter(j=>vertices.has(j));
 for(const p of producers.filter(p=>p.amount>1e-8)){const node=flow.node();sourceEdges.set(p.i,flow.edge(source,node,p.amount));for(const j of connections(p.i))flow.edge(node,vertices.get(j).input,1e9);}
 const sorted=consumers.filter(c=>c.amount>1e-8).sort((a,b)=>a.priority-b.priority||a.i-b.i);
 for(const c of sorted){const node=flow.node();for(const j of connections(c.i))flow.edge(vertices.get(j).output,node,1e9);receiverEdges.set(c.i,flow.edge(node,sink,0));}
 // Activate demand in priority tiers; earlier deliveries cannot be stolen by later tiers.
 for(const tier of [...new Set(sorted.map(c=>c.priority))]){for(const c of sorted)if(c.priority===tier){const edge=receiverEdges.get(c.i);flow.capacity[edge]+=c.amount;flow.initial[edge]+=c.amount;}flow.max(source,sink);}
 const amounts=edges=>new Map([...edges].map(([i,e])=>[i,Math.max(0,flow.initial[e]-flow.capacity[e])]));
 return {delivered:amounts(receiverEdges),supplied:amounts(sourceEdges),used:amounts(conduitEdges)};
}
function combineUsage(a,b){const out=new Map(a);for(const [i,n] of b||[])out.set(i,(out.get(i)||0)+n);return out;}
const sum=map=>[...map.values()].reduce((a,b)=>a+b,0);
function storageCharge(w,field,sources,main,stores,capacity,rate){
 const remainder=sources.filter(s=>!s.storage).map(s=>({...s,amount:Math.max(0,s.amount-(main.supplied.get(s.i)||0))}));
 const consumers=stores.filter(s=>(main.supplied.get(s.i)||0)<1e-8).map(s=>({i:s.i,amount:Math.min(rate,capacity-s.stored),priority:0})).filter(s=>s.amount>0);
 return consumers.length?solve(w,field,remainder,consumers,main.used):{delivered:new Map(),supplied:new Map(),used:new Map()};
}
export function analyzeUtilities(w,status){
 const consumers=[],generators=[],batteries=[],tanks=[];
 for(const [i,s]of status){const t=w.tiles[i];if(!s.road)continue;const d=demand(t);consumers.push({i,amount:d.power,priority:priority(t.building)});
  if(t.building==='power')generators.push({i,amount:30});
  if(t.building==='solar')generators.push({i,amount:8*(.65+.35*Math.cos((w.month%12)/12*Math.PI*2))});
  if(t.building==='battery')batteries.push({i,stored:t.energy||0});
  if(t.building==='tank')tanks.push({i,stored:t.storedWater||0});
 }
 const powerSources=[...generators,...batteries.map(s=>({i:s.i,amount:Math.min(8,s.stored),storage:true}))];
 const power=solve(w,'cable',powerSources,consumers);
 const powerCharge=storageCharge(w,'cable',powerSources,power,batteries,24,8);
 const powered=i=>{const need=demand(w.tiles[i]).power;return !need||(power.delivered.get(i)||0)>=need-1e-7;};
 const pumps=[],treatment=[],waterDemand=[];
 for(const [i,s]of status){if(!s.road)continue;const type=w.tiles[i].building;
  if(powered(i)){if(type==='water'){pumps.push({i,amount:30});treatment.push({i,amount:30});}if(type==='well')pumps.push({i,amount:60});if(type==='sewage')treatment.push({i,amount:80});}
  waterDemand.push({i,amount:demand(w.tiles[i]).water,priority:priority(type)});
 }
 const waterSources=[...pumps,...tanks.map(s=>({i:s.i,amount:Math.min(8,s.stored),storage:true}))];
 const water=solve(w,'pipe',waterSources,waterDemand),waterCharge=storageCharge(w,'pipe',waterSources,water,tanks,24,8);
 const sewageDemand=waterDemand.map(c=>({...c,amount:(water.delivered.get(c.i)||0)*(w.tiles[c.i].building==='farm'?.1:.8)}));
 // Sewer pipes are bidirectional here; solve from treatment outward to allocate return-flow capacity.
 const sewage=solve(w,'sewer',treatment,sewageDemand);
 const services=new Map();
 for(const [i,s]of status){const t=w.tiles[i],d=demand(t),waste=(water.delivered.get(i)||0)*(t.building==='farm'?.1:.8);const p=powered(i),watered=(water.delivered.get(i)||0)>=d.water-1e-7,sewered=(sewage.delivered.get(i)||0)>=waste-1e-7;
  services.set(i,{power:p,water:watered,sewer:sewered,powerDemand:d.power,powerDelivered:power.delivered.get(i)||0,waterDemand:d.water,waterDelivered:water.delivered.get(i)||0,sewageDemand:waste,sewageTreated:sewage.delivered.get(i)||0});
 }
 const generated=generators.reduce((n,s)=>n+(power.supplied.get(s.i)||0)+(powerCharge.supplied.get(s.i)||0),0),pumped=pumps.reduce((n,s)=>n+(water.supplied.get(s.i)||0)+(waterCharge.supplied.get(s.i)||0),0);
 const report={power:{available:generators.reduce((n,s)=>n+s.amount,0),generated,demand:consumers.reduce((n,c)=>n+c.amount,0),delivered:sum(power.delivered),charged:sum(powerCharge.delivered),discharged:batteries.reduce((n,s)=>n+(power.supplied.get(s.i)||0),0)},water:{available:pumps.reduce((n,s)=>n+s.amount,0),pumped,demand:waterDemand.reduce((n,c)=>n+c.amount,0),delivered:sum(water.delivered),charged:sum(waterCharge.delivered),discharged:tanks.reduce((n,s)=>n+(water.supplied.get(s.i)||0),0)},sewage:{capacity:treatment.reduce((n,s)=>n+s.amount,0),demand:sewageDemand.reduce((n,c)=>n+c.amount,0),treated:sum(sewage.delivered)}};
 return {services,report,networkUsage:{cable:combineUsage(power.used,powerCharge.used),pipe:combineUsage(water.used,waterCharge.used),sewer:sewage.used},batteryChanges:batteries.map(s=>({i:s.i,delta:(powerCharge.delivered.get(s.i)||0)-(power.supplied.get(s.i)||0)})),tankChanges:tanks.map(s=>({i:s.i,delta:(waterCharge.delivered.get(s.i)||0)-(water.supplied.get(s.i)||0)}))};
}
export function advanceStorage(w,utilities){for(const {i,delta}of utilities.batteryChanges)w.tiles[i].energy=Math.max(0,Math.min(24,(w.tiles[i].energy||0)+delta));for(const {i,delta}of utilities.tankChanges)w.tiles[i].storedWater=Math.max(0,Math.min(24,(w.tiles[i].storedWater||0)+delta));}
export function validUtilityReport(r){const num=n=>typeof n==='number'&&Number.isFinite(n)&&n>=-1e-7;return r&&r.power&&r.water&&r.sewage&&['available','generated','demand','delivered','charged','discharged'].every(k=>num(r.power[k]))&&['available','pumped','demand','delivered','charged','discharged'].every(k=>num(r.water[k]))&&['capacity','demand','treated'].every(k=>num(r.sewage[k]));}
