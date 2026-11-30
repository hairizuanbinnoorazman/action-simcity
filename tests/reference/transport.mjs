import {civicJobs} from './civics.mjs';
// Network travel costs are minutes; demand is an aggregated monthly commute cohort.
// Rendering interpolates service runs; individual passengers are accounted for as cohorts.
const MODES={rail:{minutes:.15,seats:100,upkeep:24},metro:{minutes:.2,seats:160,upkeep:30},lrt:{minutes:.3,seats:60,upkeep:16},tram:{minutes:.5,seats:30,upkeep:10}};
const JOBS={shop:12,factory:24,farm:8,lab:12};
const FRONT=new Set(['road','avenue']);
function neighbors(i,size){const x=i%size,y=Math.floor(i/size),n=[];if(x)n.push(i-1);if(x<size-1)n.push(i+1);if(y)n.push(i-size);if(y<size-1)n.push(i+size);return n;}
function trackPath(w,from,to,mode){
 const n=w.tiles.length,previous=new Int32Array(n).fill(-1),start=[from,...neighbors(from,w.size)].filter(i=>w.tiles[i].track===mode).slice(0,1),ends=new Set([to,...neighbors(to,w.size)].filter(i=>w.tiles[i].track===mode).slice(0,1));
 const queue=[...start];for(const i of start)previous[i]=i;
 for(let q=0;q<queue.length;q++){const i=queue[q];if(ends.has(i)){const path=[i];while(previous[path.at(-1)]!==path.at(-1))path.push(previous[path.at(-1)]);return path.reverse();}for(const j of neighbors(i,w.size))if(previous[j]<0&&w.tiles[j].track===mode){previous[j]=i;queue.push(j);}}
 return null;
}
export function completeLines(w,lines){
 return lines.map(line=>{
  const stations=[...line.stations].sort((a,b)=>a-b),id=`${line.mode}:${stations[0]}`,config=w.transitConfig?.[id]||{},fleet=config.fleet??1,fare=config.fare??1;
  const legs=[];for(let i=1;i<stations.length;i++){const path=trackPath(w,stations[i-1],stations[i],line.mode);if(path)legs.push({from:stations[i-1],to:stations[i],path});}
  const path=legs.flatMap((l,i)=>i?l.path.slice(1):l.path),model=MODES[line.mode];
  const roundTripMinutes=Math.max(2,2*(legs.reduce((sum,l)=>sum+Math.max(0,l.path.length-1)*model.minutes+1,0)));
  return {...line,id,stations,legs,path,fleet,fare,headway:fleet?roundTripMinutes/fleet:Infinity,roundTripMinutes,seats:model.seats,capacity:fleet*model.seats*4,operatingCost:fleet*model.upkeep};
 });
}
export function configureLine(w,id,field,value){
 if(typeof id!=='string'||!/^(rail|metro|lrt|tram):\d+$/.test(id)||!['fleet','fare'].includes(field)||!Number.isInteger(value)||value<0||value>(field==='fleet'?8:10))return {ok:false,reason:'Fleet must be 0–8 and fare $0–10.'};
 w.transitConfig??={};const config=w.transitConfig[id]??{fleet:1,fare:1};w.transitConfig[id]={...config,[field]:value};return {ok:true,reason:field==='fleet'&&value===0?'Service suspended. Stations and track still require maintenance.':'Transit service updated.'};
}
class Heap{
 items=[];
 push(value){let i=this.items.length;this.items.push(value);while(i){const p=(i-1)>>1;if(this.items[p][0]<=value[0])break;this.items[i]=this.items[p];i=p;}this.items[i]=value;}
 pop(){const first=this.items[0],last=this.items.pop();if(this.items.length){let i=0;while(i*2+1<this.items.length){let c=i*2+1;if(c+1<this.items.length&&this.items[c+1][0]<this.items[c][0])c++;if(this.items[c][0]>=last[0])break;this.items[i]=this.items[c];i=c;}this.items[i]=last;}return first;}
}
function routeTree(w,a,mode){
 const n=w.tiles.length,stationIds=[...new Set(a.lines.flatMap(l=>l.stations))],nodes=new Map(stationIds.map((s,i)=>[s,n+i])),edges=new Map();
 let nextNode=n+stationIds.length;
 // Store reversed directed edges because the search starts at workplaces.
 const add=(from,to,cost,ride=null,boarding=null)=>{if(!edges.has(to))edges.set(to,[]);edges.get(to).push({to:from,cost,ride,boarding});};
 if(mode==='walk'){
  for(const station of stationIds)for(const front of neighbors(station,w.size).filter(i=>FRONT.has(w.tiles[i].road))){add(nodes.get(station),front,1);add(front,nodes.get(station),1);}
  for(const line of a.lines)if(line.fleet){
   const onboard=new Map(line.stations.map(station=>[station,nextNode++]));
   for(const station of line.stations){add(nodes.get(station),onboard.get(station),line.headway/2+line.fare*.5,null,line.id);add(onboard.get(station),nodes.get(station),0);}
   for(const leg of line.legs){const time=Math.max(0,leg.path.length-1)*MODES[line.mode].minutes+1;add(onboard.get(leg.from),onboard.get(leg.to),time,{line:line.id,path:leg.path});add(onboard.get(leg.to),onboard.get(leg.from),time,{line:line.id,path:[...leg.path].reverse()});}
  }
 }
 const size=nextNode,distance=new Float64Array(size).fill(Infinity),parent=new Int32Array(size).fill(-1),destination=new Int32Array(size).fill(-1),rideToParent=new Map(),boardingToParent=new Map(),heap=new Heap();
 const canUse=t=>t.road&&(mode==='car'||t.road!=='highway');
 for(const [i,s]of a.status)if(s.active&&(JOBS[w.tiles[i].building]||civicJobs(w,w.tiles[i].building)))for(const f of neighbors(i,w.size).filter(j=>FRONT.has(w.tiles[j].road))){const cost=mode==='car'?6:mode==='bike'?2:1;if(cost<distance[f]){distance[f]=cost;destination[f]=s.component;heap.push([cost,f]);}}
 while(heap.items.length){const [cost,i]=heap.pop();if(cost!==distance[i])continue;
  const next=i<n?neighbors(i,w.size).filter(j=>canUse(w.tiles[j])).map(j=>({to:j,cost:mode==='car'?((w.tiles[j].road==='highway'?.3:.8)+(w.tiles[i].road==='highway'?.3:.8))/2:mode==='bike'?((w.tiles[j].road==='avenue'?.5:1.6)+(w.tiles[i].road==='avenue'?.5:1.6))/2:2})):[];
  if(edges.has(i))next.push(...edges.get(i));
  for(const edge of next){const nextCost=cost+edge.cost;if(nextCost<distance[edge.to]){distance[edge.to]=nextCost;parent[edge.to]=i;destination[edge.to]=destination[i];if(edge.ride)rideToParent.set(edge.to,{line:edge.ride.line,path:edge.ride.path});else rideToParent.delete(edge.to);if(edge.boarding)boardingToParent.set(edge.to,edge.boarding);else boardingToParent.delete(edge.to);heap.push([nextCost,edge.to]);}}
 }
 return {mode,distance,parent,destination,rideToParent,boardingToParent,n};
}
function journey(tree,front){
 const path=[],lines=new Set(),boardings=[];let cursor=front,limit=tree.parent.length;
 while(cursor>=0&&limit--){if(cursor<tree.n)path.push(cursor);if(tree.boardingToParent.has(cursor))boardings.push(tree.boardingToParent.get(cursor));const ride=tree.rideToParent.get(cursor);if(ride){lines.add(ride.line);path.push(...ride.path);}cursor=tree.parent[cursor];}
 return {path,lines:[...lines],boardings};
}
export function planTransport(w,a,{growth=false}={}){
 const jobs=a.groups.map(g=>g.jobs),lineSlots=new Map(a.lines.map(l=>[l.id,l.capacity]));
 const homes=[...a.status].filter(([i])=>w.tiles[i].building==='home');
 const report={requested:0,served:0,unserved:0,walk:0,bike:0,car:0,transit:0,fares:0,operatingCost:a.lines.reduce((sum,l)=>sum+l.operatingCost,0),meanMinutes:0,workersByComponent:{},lines:a.lines.map(l=>({id:l.id,passengers:0,capacity:l.capacity*2})),journeys:[]};
 const supportedPopulation=new Map();
 if(!homes.length||!jobs.some(Boolean))return {report:{...report,requested:homes.reduce((sum,[i])=>sum+Math.ceil(w.tiles[i].pop/2),0),unserved:homes.reduce((sum,[i])=>sum+Math.ceil(w.tiles[i].pop/2),0)},supportedPopulation};
 const trees=['walk','bike','car'].map(mode=>routeTree(w,a,mode));let weightedTime=0;
 // Existing residents have priority over growth reservations; occupied homes precede empty sites.
 homes.sort((a,b)=>w.tiles[b[0]].pop-w.tiles[a[0]].pop||a[0]-b[0]);
 for(const [i,status]of homes){const group=a.groups[status.component],capacity=20+(group?.park?2:0)+(group?.clinic?4:0);const workers=growth?Math.min(Math.ceil(capacity/2),Math.ceil(w.tiles[i].pop/2)+2):Math.ceil(w.tiles[i].pop/2);report.requested+=workers;let remaining=workers,served=0;
  const fronts=neighbors(i,w.size).filter(j=>FRONT.has(w.tiles[j].road));const options=[];
  for(const tree of trees)for(const front of fronts)if(status.active&&Number.isFinite(tree.distance[front]))options.push({tree,front,time:tree.distance[front]+1});
  options.sort((a,b)=>a.time-b.time);
  for(const option of options){if(!remaining)break;const dest=option.tree.destination[option.front];if(!jobs[dest])continue;const route=journey(option.tree,option.front),usage=new Map();for(const id of route.boardings)usage.set(id,(usage.get(id)||0)+1);const slots=usage.size?Math.min(...[...usage].map(([id,n])=>Math.floor(lineSlots.get(id)/n))):Infinity;const count=Math.min(remaining,jobs[dest],slots);if(!count)continue;
   jobs[dest]-=count;report.workersByComponent[dest]=(report.workersByComponent[dest]||0)+count;remaining-=count;served+=count;const mode=route.lines.length?'transit':option.tree.mode;
   const minutes=option.time-route.boardings.reduce((sum,id)=>sum+a.lines.find(l=>l.id===id).fare*.5,0);report[mode]+=count;weightedTime+=minutes*count;for(const [id,n] of usage){lineSlots.set(id,lineSlots.get(id)-count*n);const stats=report.lines.find(l=>l.id===id);stats.passengers+=count*2*n;report.fares+=count*2*n*(a.lines.find(l=>l.id===id).fare);}
   if(!growth&&report.journeys.length<120)report.journeys.push({home:i,workers:count,mode,path:route.path.slice(0,2048),lines:route.lines,minutes});
  }
  report.served+=served;report.unserved+=remaining;supportedPopulation.set(i,served*2);
 }
 report.meanMinutes=report.served?weightedTime/report.served:0;
 return {report,supportedPopulation};
}
export function validTransportReport(report,size){
 const number=n=>typeof n==='number'&&Number.isFinite(n)&&n>=0;
 const tile=n=>Number.isInteger(n)&&n>=0&&n<size*size;
 const id=s=>typeof s==='string'&&/^(rail|metro|lrt|tram):\d+$/.test(s);
 return report&&(report.workersByComponent===undefined||typeof report.workersByComponent==='object'&&report.workersByComponent!==null&&!Array.isArray(report.workersByComponent)&&Object.entries(report.workersByComponent).every(([k,v])=>/^\d+$/.test(k)&&number(v)))&&['requested','served','unserved','walk','bike','car','transit','fares','operatingCost','meanMinutes'].every(k=>number(report[k]))&&Array.isArray(report.lines)&&report.lines.length<=size*size&&report.lines.every(l=>l&&id(l.id)&&number(l.passengers)&&number(l.capacity))&&Array.isArray(report.journeys)&&report.journeys.length<=120&&report.journeys.every(j=>j&&tile(j.home)&&number(j.workers)&&number(j.minutes)&&['walk','bike','car','transit'].includes(j.mode)&&Array.isArray(j.lines)&&j.lines.every(id)&&Array.isArray(j.path)&&j.path.length<=2048&&j.path.every(tile));
}
