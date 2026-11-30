export const CIVIC={school:{name:'School',staff:8,capacity:60,vehicles:0},police:{name:'Police station',staff:6,capacity:160,vehicles:2},fire:{name:'Fire station',staff:8,capacity:240,vehicles:2}};
const fronts=(w,i)=>neighbors(i,w.size).filter(j=>['road','avenue'].includes(w.tiles[j].road));
function neighbors(i,s){const n=[];if(i%s)n.push(i-1);if(i%s<s-1)n.push(i+1);if(i>=s)n.push(i-s);if(i<s*(s-1))n.push(i+s);return n;}
export const civicBudget=(w,type)=>w.civicBudget?.[type]??100;
export const civicJobs=(w,type)=>Object.hasOwn(CIVIC,type)?Math.ceil(CIVIC[type].staff*civicBudget(w,type)/100):0;
export function configureCivic(w,type,value){if(!Object.hasOwn(CIVIC,type)||!Number.isInteger(value)||value<0||value>150)return {ok:false,reason:'Service funding must be 0–150%.'};w.civicBudget??={};w.civicBudget[type]=value;return {ok:true,reason:'Funding updated. Staffing and coverage update next month.'};}
function reach(w,i){const distance=new Int16Array(w.tiles.length).fill(-1),previous=new Int32Array(w.tiles.length).fill(-1),queue=fronts(w,i);for(const j of queue){distance[j]=0;previous[j]=j;}for(let q=0;q<queue.length;q++){const at=queue[q];if(distance[at]>=24)continue;for(const j of neighbors(at,w.size))if(w.tiles[j].road&&distance[j]<0){distance[j]=distance[at]+1;previous[j]=at;queue.push(j);}}return {distance,previous};}
function route(w,facility,home){let target=-1;for(const f of fronts(w,home))if(facility.reach.distance[f]>=0&&(target<0||facility.reach.distance[f]<facility.reach.distance[target]))target=f;if(target<0)return null;const path=[target];while(facility.reach.previous[path.at(-1)]!==path.at(-1))path.push(facility.reach.previous[path.at(-1)]);return {distance:facility.reach.distance[target],path:path.reverse()};}
export function planCivics(w,a,transport){
 const facilities=[];for(const [i,status] of a.status){const type=w.tiles[i].building,spec=CIVIC[type];if(!spec)continue;const budget=civicBudget(w,type)/100,workers=transport?.workersByComponent?.[status.component]||0,jobs=a.groups[status.component]?.jobs||0,staffing=jobs?Math.min(1,workers/jobs):0,active=status.active&&budget>0;
  facilities.push({i,type,active,staffing:active?staffing:0,staffRequired:civicJobs(w,type),staffed:active?staffing*civicJobs(w,type):0,capacity:active&&(type!=='fire'||Math.floor(spec.vehicles*budget*staffing)>0)?Math.floor(spec.capacity*budget*staffing):0,load:0,vehicles:active?Math.floor(spec.vehicles*budget*staffing):0,reach:reach(w,i)});
 }
 const coverage={};for(const [i,t] of w.tiles.entries())if(t.building==='home'&&t.pop>0){const c={children:Math.ceil(t.pop*.2),students:0,police:0,fire:0};coverage[i]=c;
  for(const type of Object.keys(CIVIC)){let needed=type==='school'?c.children:t.pop,provided=0;const candidates=facilities.filter(f=>f.type===type&&f.capacity>f.load).map(f=>({f,route:route(w,f,i)})).filter(c=>c.route).sort((a,b)=>a.route.distance-b.route.distance||a.f.i-b.f.i);
   for(const {f}of candidates){const amount=Math.min(needed,f.capacity-f.load);f.load+=amount;needed-=amount;provided+=amount;if(!needed)break;}
   if(type==='school')c.students=provided;else c[type]=provided/t.pop;
  }
 }
 return {facilities,coverage};
}
export function stepCivics(w,a,transport,month){
 const plan=planCivics(w,a,transport),homes=Object.keys(plan.coverage).map(Number),incidents=[],dispatches=[];let enrolled=0,children=0,educationTotal=0,crimeLoss=0,displaced=0;
 for(const i of homes){const tile=w.tiles[i],c=plan.coverage[i];children+=c.children;enrolled+=c.students;tile.education=Math.max(0,Math.min(100,(tile.education||0)+(c.students?2*c.students/c.children:-.5)));educationTotal+=tile.education*tile.pop;}
 const occupiedPopulation=homes.reduce((n,i)=>n+w.tiles[i].pop,0);
 if(occupiedPopulation>=40&&month%5===0){const i=homes[(month*7)%homes.length],c=plan.coverage[i],protectedHome=c.police>=.75;crimeLoss=protectedHome?0:40;incidents.push({type:'crime',i,outcome:protectedHome?'prevented':'theft',month,loss:crimeLoss});if(protectedHome){const f=plan.facilities.find(f=>f.type==='police'&&f.vehicles>0&&route(w,f,i));if(f){dispatches.push({type:'police',from:f.i,to:i,path:route(w,f,i).path});f.vehicles--;}}}
 if(occupiedPopulation>=60&&month%9===0){const i=homes[(month*11)%homes.length];if(!w.tiles[i].fire)w.tiles[i].fire=1;}
 for(const [i,t] of w.tiles.entries())if(t.building==='home'&&t.fire){const candidates=plan.facilities.filter(f=>f.type==='fire'&&f.vehicles>0).map(f=>({f,route:route(w,f,i)})).filter(c=>c.route).sort((a,b)=>a.route.distance-b.route.distance||a.f.i-b.f.i);if(candidates.length){const {f,route:r}=candidates[0];f.vehicles--;delete t.fire;incidents.push({type:'fire',i,outcome:'extinguished',month,loss:0});dispatches.push({type:'fire',from:f.i,to:i,path:r.path});}else if(t.fire>=3){displaced+=t.pop;t.building=null;t.pop=0;delete t.fire;delete t.education;incidents.push({type:'fire',i,outcome:'destroyed',month,loss:0});}else {t.fire++;incidents.push({type:'fire',i,outcome:'burning',month,loss:0});}}
 w.incidents??=[];w.incidents.push(...incidents);if(w.incidents.length>80)w.incidents.splice(0,w.incidents.length-80);
 return {children,enrolled,meanEducation:occupiedPopulation?educationTotal/occupiedPopulation:0,policeCovered:homes.reduce((n,i)=>n+plan.coverage[i].police*w.tiles[i].pop,0),fireCovered:homes.reduce((n,i)=>n+plan.coverage[i].fire*w.tiles[i].pop,0),crimeLoss,displaced,coverage:plan.coverage,facilities:plan.facilities.map(({reach,...f})=>f),dispatches,incidents};
}
export function validCivicReport(r,size){const num=n=>typeof n==='number'&&Number.isFinite(n)&&n>=0,tile=n=>Number.isInteger(n)&&n>=0&&n<size*size;if(!r||!['children','enrolled','meanEducation','policeCovered','fireCovered','crimeLoss','displaced'].every(k=>num(r[k]))||!r.coverage||typeof r.coverage!=='object'||!Array.isArray(r.facilities)||!Array.isArray(r.dispatches)||!Array.isArray(r.incidents))return false;
 return Object.entries(r.coverage).every(([i,c])=>tile(Number(i))&&c&&['children','students','police','fire'].every(k=>num(c[k])))&&r.facilities.every(f=>f&&tile(f.i)&&Object.hasOwn(CIVIC,f.type)&&['staffing','staffRequired','staffed','capacity','load','vehicles'].every(k=>num(f[k]))&&typeof f.active==='boolean')&&r.dispatches.every(d=>d&&['police','fire'].includes(d.type)&&tile(d.from)&&tile(d.to)&&Array.isArray(d.path)&&d.path.length<=25&&d.path.every(tile))&&r.incidents.every(i=>validIncident(i,size));
}
export function validIncident(i,size){return i&&['crime','fire'].includes(i.type)&&Number.isInteger(i.i)&&i.i>=0&&i.i<size*size&&['prevented','theft','extinguished','destroyed','burning'].includes(i.outcome)&&Number.isInteger(i.month)&&i.month>=0&&Number.isFinite(i.loss)&&i.loss>=0;}
