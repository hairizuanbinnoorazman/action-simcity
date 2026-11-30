import {CIVIC,civicJobs,civicBudget,configureCivic,stepCivics,validCivicReport,validIncident} from './civics.mjs';
export {configureCivic};
import {analyzeUtilities,advanceStorage,bundleRoad,setUtility,utilityLevel,validUtilityReport} from './utilities.mjs';
import {completeLines,planTransport,configureLine,validTransportReport} from './transport.mjs';
export {configureLine};
export const SIZE = 128;
export const TOOLS = {
 road:{name:'Local road',cost:12,upkeep:.15,kind:'road',color:'#a7acb5',hint:'Drag to connect. Buildings need local road frontage.'},
 avenue:{name:'Bike avenue',cost:24,upkeep:.25,kind:'road',color:'#7cc9ac',hint:'Road access plus protected cycling. Faster, safer cycling routes to jobs.'},
 highway:{name:'Expressway',cost:45,upkeep:.5,kind:'road',color:'#c2c6d0',hint:'Regional corridor. Connect to local roads; buildings cannot front onto it.'},
 rail:{name:'Railway',cost:35,upkeep:.3,kind:'track',color:'#e8b56a',hint:'Lay a continuous route, then place two Rail stations beside it.'},
 metro:{name:'Metro',cost:65,upkeep:.5,kind:'track',color:'#b09ef3',hint:'Underground track can pass beneath roads/buildings. Needs two Metro stations.'},
 lrt:{name:'LRT',cost:40,upkeep:.3,kind:'track',color:'#71c5ed',hint:'Reserved light-rail track. Needs two LRT stations.'},
 tram:{name:'Street tram',cost:28,upkeep:.25,kind:'track',color:'#ed91b7',hint:'Embedded railway: lay on local roads or bike avenues. Needs two Tram stops.'},
 home:{name:'Housing',cost:120,upkeep:.5,color:'#6fba88',hint:'Needs road, power, water, food and jobs. Grows over time.'},
 shop:{name:'Commerce',cost:250,upkeep:1,color:'#5ca9d1',hint:'Provides 12 jobs. Consumes manufactured goods.'},
 factory:{name:'Industry',cost:800,upkeep:4,color:'#d99e59',hint:'Provides 24 jobs and produces goods. Needs road, power and water.'},
 farm:{name:'Farm',cost:450,upkeep:2,color:'#b0c96b',hint:'Produces 24 food/month. Needs road, power and water.'},
 power:{name:'Power plant',cost:1800,upkeep:12,color:'#ecc76b',hint:'Generates 30 power units/month. Needs road access and a cable connection.'},
 water:{name:'Water works',cost:1400,upkeep:10,color:'#6dd4df',hint:'Pumps 30 water and treats 30 sewage units/month. Requires road, cable, pipe and sewer connections.'},
 cable:{name:'Power main',cost:18,upkeep:.1,kind:'utility',field:'cable',color:'#f4d36f',hint:'Drag to upgrade a corridor. 120 units/month underground cable. Connect power sources to consumers, independently of roads.'},
 pipe:{name:'Water main',cost:15,upkeep:.08,kind:'utility',field:'pipe',color:'#69d2e4',hint:'Drag to upgrade a corridor. 60 units/month underground pipe. Connect pumps and tanks to consumers.'},
 sewer:{name:'Sewer main',cost:15,upkeep:.08,kind:'utility',field:'sewer',color:'#c5a287',hint:'Drag to upgrade a corridor. 60 units/month sewer. Connect wastewater consumers to powered treatment.'},
 cutCable:{name:'Remove cable',cost:5,kind:'erase',field:'cable',color:'#f4d36f',hint:'Removes only the cable layer. Roads, pipes and buildings remain.'},
 cutPipe:{name:'Remove pipe',cost:5,kind:'erase',field:'pipe',color:'#69d2e4',hint:'Removes only the water-pipe layer.'},
 cutSewer:{name:'Remove sewer',cost:5,kind:'erase',field:'sewer',color:'#c5a287',hint:'Removes only the sewer layer; untreated wastewater blocks consumers.'},
 solar:{name:'Solar farm',cost:1200,upkeep:3,color:'#e6bf65',hint:'Generates 2.4–8 power units/month across a 12-month seasonal cycle. Needs road and cable.'},
 battery:{name:'Battery',cost:900,upkeep:2,color:'#e6bf65',hint:'Stores up to 24 energy units, charging/discharging at most 8 per month. Starts empty.'},
 well:{name:'Well pump',cost:1000,upkeep:7,color:'#69d2e4',hint:'Pumps 60 water units/month with road and power. Separate sewage treatment required.'},
 sewage:{name:'Sewage treatment',cost:1400,upkeep:9,color:'#c5a287',hint:'Treats 80 sewage units/month. Needs road, cable and sewer connection.'},
 tank:{name:'Water tank',cost:700,upkeep:2,color:'#69d2e4',hint:'Stores 24 water units, filling/draining at most 8 per month. Starts empty; gravity discharge needs no power.'},
 school:{name:'School',cost:1400,upkeep:10,color:'#c7bc7b',hint:'60 student places at full staffing/funding. Needs road and utilities; education builds over time.'},
 police:{name:'Police station',cost:1200,upkeep:10,color:'#8aaee1',hint:'Protects 160 residents, up to 24 road steps away. Staffing and budget limit coverage.'},
 fire:{name:'Fire station',cost:1600,upkeep:12,color:'#e99a7e',hint:'Protects 240 residents, up to 24 road steps away. Two engines at full staffing/funding.'},
 clinic:{name:'Clinic',cost:900,upkeep:7,color:'#ec9691',hint:'Adds 20% housing capacity on its connected road network.'},
 park:{name:'Park',cost:250,upkeep:1,color:'#90b889',hint:'Adds 10% housing capacity on its connected road network.'},
 lab:{name:'Research lab',cost:1600,upkeep:6,color:'#b6a3e5',hint:'Fund research in the Strategy panel. Requires utilities and 24 residents.'},
 stationRail:{name:'Rail station',cost:700,upkeep:4,color:'#e8b56a',mode:'rail',hint:'Place beside railway AND a local road. Two connected stations activate a service.'},
 stationMetro:{name:'Metro station',cost:900,upkeep:5,color:'#b09ef3',mode:'metro',hint:'Place beside metro track AND a local road.'},
 stationLrt:{name:'LRT station',cost:600,upkeep:3,color:'#71c5ed',mode:'lrt',hint:'Place beside LRT track AND a local road.'},
 stationTram:{name:'Tram stop',cost:300,upkeep:2,color:'#ed91b7',mode:'tram',hint:'Place beside embedded tram track AND a local road.'},
 bulldoze:{name:'Bulldoze',cost:5,color:'#e88c80',hint:'Removes a building first, then track, then road. No construction refund.'},
 inspect:{name:'Inspect',cost:0,color:'#ffffff',hint:'Select a tile for connections, services and residents.'}
};
export const GROUPS = {Streets:['road','avenue','highway'],Rail:['rail','metro','lrt','tram','stationRail','stationMetro','stationLrt','stationTram'],Districts:['home','shop','factory','farm'],Services:['power','water','school','police','fire','clinic','park','lab'],Utilities:['cable','pipe','sewer','cutCable','cutPipe','cutSewer','solar','battery','well','sewage','tank'],Tools:['inspect','bulldoze']};
const ROADS = new Set(['road','avenue','highway']);
const LANDFRONT = new Set(['road','avenue']);
export function createWorld(){
 const tiles=Array.from({length:SIZE*SIZE},(_,i)=>{const x=i%SIZE,y=Math.floor(i/SIZE);return {terrain:x>94+Math.sin(y/12)*5&&x<102+Math.sin(y/12)*5?'water':'land',road:null,track:null,building:null,pop:0};});
 for(let x=0;x<=20;x++){tiles[64*SIZE+x].road='road';bundleRoad(tiles[64*SIZE+x]);}
 return {version:1,utilityVersion:1,size:SIZE,tiles,money:50000,month:0,food:200,goods:80,population:0,research:0,tech:false,funding:0,tax:10,civicBudget:{school:100,police:100,fire:100},incidents:[],transitConfig:{},shipments:[],neighbors:{Harbor:0,Highland:0},history:[],last:{income:0,expense:0,foodDelta:0,goodsDelta:0},message:'Welcome. Extend the west connection and build your first neighborhood.'};
}
export const at=(w,x,y)=>x>=0&&y>=0&&x<SIZE&&y<SIZE?w.tiles[y*SIZE+x]:null;
export function adjacent(i){const x=i%SIZE,y=Math.floor(i/SIZE);return [[x-1,y],[x+1,y],[x,y-1],[x,y+1]].filter(([a,b])=>a>=0&&b>=0&&a<SIZE&&b<SIZE).map(([a,b])=>b*SIZE+a);}
export function build(w,x,y,type){
 const t=at(w,x,y),def=Object.hasOwn(TOOLS,type)?TOOLS[type]:null;if(!t||!def||type==='inspect')return {ok:false,reason:'Select a construction tool.'};
 if(def.kind==='utility'||def.kind==='erase'){
  const level=def.kind==='erase'?0:2;
  if(utilityLevel(t,def.field)===level)return {ok:false,reason:level?'Main already installed.':'No utility layer to remove.'};
  if(w.money<def.cost)return {ok:false,reason:`Need $${def.cost}.`};
  setUtility(t,def.field,level);w.money-=def.cost;return {ok:true,reason:`${def.name}: utility layer updated.`};
 }
 if(type==='bulldoze'){
  if(!t.building&&!t.track&&!t.road)return {ok:false,reason:'Nothing to remove.'};
  if(w.money<5)return {ok:false,reason:'Need $5 to demolish.'};
  if(t.building){w.population=Math.max(0,w.population-t.pop);t.building=null;t.pop=0;delete t.energy;delete t.storedWater;delete t.education;delete t.fire;}else if(t.track)t.track=null;else t.road=null;
  w.money-=5;return {ok:true,reason:'Removed. Check disconnected services.'};
 }
 if(t.terrain==='water' && !(def.kind==='road'||def.kind==='track'))return {ok:false,reason:'Buildings require dry land.'};
 if(def.kind==='road'){
  if(t.building)return {ok:false,reason:'Clear the building first.'};
  if(t.road===type)return {ok:false,reason:'Already built.'};
  if(t.track&&t.track!=='metro'&&t.track!=='tram')return {ok:false,reason:'Reserved railway occupies this tile.'};
  if(t.track==='tram'&&type==='highway')return {ok:false,reason:'Expressways cannot contain street tram tracks.'};
 }else if(def.kind==='track'){
  if(t.track)return {ok:false,reason:'Track already occupies this tile.'};
  if(type==='tram'&&!LANDFRONT.has(t.road))return {ok:false,reason:'Street tram requires an existing local road or bike avenue.'};
  if(type!=='metro'&&type!=='tram'&&(t.building||t.road))return {ok:false,reason:'Rail/LRT need a reserved corridor.'};
 }else if(t.road||t.building||(t.track&&t.track!=='metro'))return {ok:false,reason:'Tile is occupied. Select clear land.'};
 if(w.money<def.cost)return {ok:false,reason:`Need $${def.cost}. Lower costs or wait for revenue.`};
 w.money-=def.cost;
 if(def.kind==='road'){t.road=type;if(type!=='highway')bundleRoad(t);}else if(def.kind==='track')t.track=type;else {t.building=type;if(type==='battery')t.energy=0;if(type==='tank')t.storedWater=0;}
 return {ok:true,reason:`${def.name} built.`};
}
function components(w,predicate){
 const labels=new Int32Array(w.tiles.length).fill(-1),groups=[];
 for(let i=0;i<w.tiles.length;i++)if(labels[i]===-1&&predicate(w.tiles[i])){
  const id=groups.length,queue=[i];labels[i]=id;
  for(let j=0;j<queue.length;j++)for(const n of adjacent(queue[j]))if(labels[n]===-1&&predicate(w.tiles[n])){labels[n]=id;queue.push(n);}
  groups.push(queue);
 }
 return {labels,groups};
}
export function analyze(w){
 const net=components(w,t=>ROADS.has(t.road));const groups=net.groups.map(cells=>({cells,buildings:[],power:0,water:0,demand:0,jobs:0,bikes:cells.filter(i=>w.tiles[i].road==='avenue').length,park:false,clinic:false,external:cells.some(i=>i%SIZE===0||i%SIZE===SIZE-1||i<SIZE||i>=SIZE*(SIZE-1))}));
 const status=new Map();
 w.tiles.forEach((t,i)=>{if(!t.building)return;const fronts=adjacent(i).filter(n=>LANDFRONT.has(w.tiles[n].road));const component=fronts.length?net.labels[fronts[0]]:-1;
  const s={component,road:component>=0,power:false,water:false,active:false,reason:'No local road access'};status.set(i,s);
  if(component>=0){const g=groups[component];g.buildings.push(i);if(t.building==='power')g.power+=30;else {g.demand++;if(t.building==='water')g.water+=30;}}
 });
 const utilities=analyzeUtilities(w,status);
 for(const [i,s] of status){const service=utilities.services.get(i);Object.assign(s,service);s.active=s.road&&s.power&&s.water&&s.sewer;
  s.reason=!s.road?'No local road access':!s.power?'Cable disconnected or power delivery below demand':!s.water?'Pipe disconnected or water delivery below demand':!s.sewer?'Sewer disconnected or treatment capacity insufficient':'Operational';
  if(s.active){const g=groups[s.component],type=w.tiles[i].building;if(type==='shop')g.jobs+=12;if(type==='factory')g.jobs+=24;if(type==='farm')g.jobs+=8;if(type==='lab')g.jobs+=12;g.jobs+=civicJobs(w,type);if(type==='park')g.park=true;if(type==='clinic')g.clinic=true;}
 }
 const lines=[];
 for(const mode of ['rail','metro','lrt','tram']){
  const tracks=components(w,t=>t.track===mode);const routes=new Map();
  for(const [i,s]of status){if(TOOLS[w.tiles[i].building]?.mode!==mode)continue;
   const candidates=[i,...adjacent(i)].filter(n=>w.tiles[n].track===mode);const id=candidates.length?tracks.labels[candidates[0]]:-1;
   s.track=id>=0;if(id<0){s.active=false;s.reason=`No adjacent ${mode} track`;continue;}
   if(!s.active)continue;if(!routes.has(id))routes.set(id,[]);routes.get(id).push(i);
  }
  for(const [id,stations]of routes)if(stations.length>=2){lines.push({mode,stations,length:tracks.groups[id].length,capacity:mode==='metro'?600:mode==='rail'?400:mode==='lrt'?180:90});}
  for(const [i,s]of status)if(TOOLS[w.tiles[i].building]?.mode===mode&&s.active&&!lines.some(l=>l.mode===mode&&l.stations.includes(i))){s.active=false;s.reason='Needs a second serviced station on the same track';}
 }
 const population=w.tiles.reduce((sum,t)=>sum+t.pop,0);
 return {groups,status,utilities,lines:completeLines(w,lines),roadLabels:net.labels,population,jobs:groups.reduce((sum,g)=>sum+g.jobs,0),external:groups.some(g=>g.external),active: [...status.values()].filter(s=>s.active).length};
}
export function step(w){
 const a=analyze(w),beforeFood=w.food,beforeGoods=w.goods;let upkeep=0,foodProduction=0,goodsProduction=0,commercial=0,labs=0;
 for(let i=0;i<w.tiles.length;i++){
  const t=w.tiles[i];if(t.road)upkeep+=TOOLS[t.road].upkeep;if(t.track)upkeep+=TOOLS[t.track].upkeep;for(const field of ['cable','pipe','sewer'])if(utilityLevel(t,field))upkeep+=TOOLS[field].upkeep;
  if(!t.building)continue;upkeep+=CIVIC[t.building]?2+TOOLS[t.building].upkeep*civicBudget(w,t.building)/100:TOOLS[t.building].upkeep;const s=a.status.get(i);if(!s.active)continue;
  if(t.building==='farm')foodProduction+=24;if(t.building==='factory')goodsProduction+=w.tech?14:10;if(t.building==='shop')commercial++;if(t.building==='lab')labs++;
 }
 w.food+=foodProduction;w.goods+=goodsProduction;
 // Housing grows only when actual road/cycle/walk/transit paths reach staffed jobs.
 const growthAccess=planTransport(w,a,{growth:true}).supportedPopulation;
 let projectedPopulation=a.population;
 for(const g of a.groups){let used=g.buildings.reduce((n,i)=>n+w.tiles[i].pop,0);
  for(const i of g.buildings){const t=w.tiles[i];if(t.building!=='home')continue;const s=a.status.get(i);const cap=Math.floor(20*(1+(g.park?.1:0)+(g.clinic?.2:0)));
   if(s.active&&w.food>=Math.max(1,(projectedPopulation+1)*.12)&&t.pop<(growthAccess.get(i)||0)&&t.pop<cap&&w.tax<=18){const growth=Math.min(4,cap-t.pop,(growthAccess.get(i)||0)-t.pop,Math.max(0,Math.floor(w.food/.12)-projectedPopulation));t.pop+=growth;used+=growth;projectedPopulation+=growth;}
   else if(!s.active||w.food<1||w.tax>18||t.pop>(growthAccess.get(i)||0)){const leaving=Math.min(2,t.pop);t.pop-=leaving;used-=leaving;projectedPopulation-=leaving;}
  }
 }
 // All prototype freight uses a shared city stock; component-only goods routing is future work.
 let population=w.tiles.reduce((n,t)=>n+t.pop,0);const foodNeed=population*.12;const served=Math.min(w.food,foodNeed);w.food-=served;
 if(served<foodNeed){for(const t of w.tiles)if(t.pop)t.pop=Math.max(0,t.pop-2);population=w.tiles.reduce((n,t)=>n+t.pop,0);}
 const sold=Math.min(w.goods,commercial*3);w.goods-=sold;
 const afterGrowth=a,transport=planTransport(w,afterGrowth).report;
 const civic=stepCivics(w,afterGrowth,transport,w.month+1);population=w.tiles.reduce((n,t)=>n+t.pop,0);
 upkeep+=transport.operatingCost+civic.crimeLoss;
 const income=population*w.tax*.32+sold*8+goodsProduction*2+transport.fares;
 const funding=Math.min(w.funding,Math.max(0,w.money+income-upkeep));
 const wasTech=w.tech;
 if(labs&&population>=24&&!w.tech){w.research=Math.min(100,w.research+funding/50*Math.min(labs,3)*(1+civic.meanEducation/200));if(w.research>=100){w.tech=true;w.message='Breakthrough: advanced manufacturing! Industry now produces 40% more goods.';}}
 const researchExpense=labs&&population>=24&&w.research>0&&!wasTech?funding:0;
 w.money=Math.round((w.money+income-upkeep-researchExpense)*100)/100;
 w.month++;w.population=population;
 for(const s of w.shipments)if(s.status==='transit'&&s.arrival<=w.month){s.status='delivered';w.neighbors[s.to]+=s.amount;}
 w.last={income,expense:upkeep+researchExpense,foodDelta:w.food-beforeFood,goodsDelta:w.goods-beforeGoods,foodProduction,foodConsumption:served,goodsProduction,goodsConsumption:sold,transport,civic,utilities:a.utilities.report};
 advanceStorage(w,a.utilities);
 w.history.push({month:w.month,population,money:w.money,food:w.food,goods:w.goods});if(w.history.length>120)w.history.shift();
 return analyze(w);
}
export function redirect(w,to,resource,amount){
 if(!['Harbor','Highland'].includes(to)||!['food','goods'].includes(resource)||!Number.isFinite(amount)||amount<=0)return {ok:false,reason:'Choose a valid city, resource and positive quantity.'};
 const a=analyze(w),reserve=resource==='food'?Math.ceil(a.population*.12*3):0;
 const exportAccess=a.groups.some(g=>g.external&&g.buildings.some(i=>a.status.get(i).active&&['farm','factory','shop'].includes(w.tiles[i].building)));
 if(!exportAccess)return {ok:false,reason:'Connect a working farm, industry or shop to the map edge with roads.'};
 if(w[resource]-amount<reserve)return {ok:false,reason:`Protecting ${reserve} ${resource} as a three-month civilian reserve. Not enough surplus.`};
 const cost=amount*2;if(w.money<cost)return {ok:false,reason:`Transport costs $${cost}. Insufficient funds.`};
 w[resource]-=amount;w.money-=cost;w.shipments.push({id:w.shipments.length+1,to,resource,amount,status:'transit',arrival:w.month+3});
 return {ok:true,reason:`Dispatched ${amount} ${resource} to ${to}; arrival in 3 months. Transport $${cost}.`};
}
export function save(w,{compact=false}={}){
 if(!compact)return JSON.stringify(w);
 const roads=[null,'road','avenue','highway'],tracks=[null,'rail','metro','lrt','tram'],buildings=[null,...Object.keys(TOOLS).filter(k=>!TOOLS[k].kind&&!['inspect','bulldoze'].includes(k))];
 const tiles=w.tiles.map(t=>{const row=[t.terrain==='water'?1:0,roads.indexOf(t.road),tracks.indexOf(t.track),buildings.indexOf(t.building),t.pop,t.u??null,t.energy??null,t.storedWater??null,t.education??null,t.fire??null];while(row.length>5&&row.at(-1)===null)row.pop();return row;});
 return JSON.stringify({format:'civic-tuples-1',buildings,city:{...w,tiles}});
}
export function load(text){
 let w=JSON.parse(text);const finite=n=>typeof n==='number'&&Number.isFinite(n);
 if(w?.format==='civic-tuples-1'){
  const table=w.buildings,city=w.city,roads=[null,'road','avenue','highway'],tracks=[null,'rail','metro','lrt','tram'];
  if(!Array.isArray(table)||table[0]!==null||table.slice(1).some(k=>typeof k!=='string'||!Object.hasOwn(TOOLS,k)||TOOLS[k].kind||['inspect','bulldoze'].includes(k))||!city||!Array.isArray(city.tiles)||city.tiles.length!==SIZE*SIZE)throw Error('Invalid compact save.');
  city.tiles=city.tiles.map(row=>{if(!Array.isArray(row)||row.length<5||row.length>10||![0,1].includes(row[0])||!Number.isInteger(row[1])||row[1]<0||row[1]>=roads.length||!Number.isInteger(row[2])||row[2]<0||row[2]>=tracks.length||!Number.isInteger(row[3])||row[3]<0||row[3]>=table.length)throw Error('Invalid compact tile.');const t={terrain:row[0]?'water':'land',road:roads[row[1]],track:tracks[row[2]],building:table[row[3]],pop:row[4]};for(const [n,k]of [[5,'u'],[6,'energy'],[7,'storedWater'],[8,'education'],[9,'fire']])if(row[n]!==null&&row[n]!==undefined)t[k]=row[n];return t;});w=city;
 }

 if(w.version!==1||w.size!==SIZE||!Array.isArray(w.tiles)||w.tiles.length!==SIZE*SIZE)throw Error('Unsupported or incomplete save.');
 if(!['money','food','goods','month','research','funding','tax','population'].every(k=>finite(w[k]))||w.food<0||w.goods<0||w.month<0||w.research<0||w.research>100||w.funding<0||w.funding>500||w.tax<5||w.tax>20||typeof w.tech!=='boolean')throw Error('Invalid city values.');
 for(const t of w.tiles)if(!t||!['land','water'].includes(t.terrain)||!(t.road===null||ROADS.has(t.road))||!(t.track===null||['rail','metro','lrt','tram'].includes(t.track))||!(t.building===null||(Object.hasOwn(TOOLS,t.building)&&!TOOLS[t.building].kind&&!['inspect','bulldoze'].includes(t.building)))||!finite(t.pop)||t.pop<0||t.pop>100||(!t.building&&t.pop))throw Error('Invalid map tile.');
 if(w.utilityVersion!==undefined&&w.utilityVersion!==1)throw Error('Unsupported utility model.');
 for(const t of w.tiles){if(t.u!==undefined&&(!Number.isInteger(t.u)||t.u<0||t.u>63||['cable','pipe','sewer'].some(f=>utilityLevel(t,f)>2)))throw Error('Invalid utility layer.');if(t.energy!==undefined&&(!finite(t.energy)||t.energy<0||t.energy>24||t.building!=='battery'))throw Error('Invalid battery storage.');if(t.storedWater!==undefined&&(!finite(t.storedWater)||t.storedWater<0||t.storedWater>24||t.building!=='tank'))throw Error('Invalid water storage.');}
 if(!w.utilityVersion){for(const t of w.tiles)if(LANDFRONT.has(t.road))bundleRoad(t);w.utilityVersion=1;}
 if(!['income','expense','foodDelta','goodsDelta'].every(k=>finite(w.last?.[k])))throw Error('Invalid accounting values.');
 if(!Array.isArray(w.history)||w.history.length>120||w.history.some(h=>!h||!['month','population','money','food','goods'].every(k=>finite(h[k]))))throw Error('Invalid history.');
 if(!w.neighbors||!['Harbor','Highland'].every(k=>finite(w.neighbors[k])&&w.neighbors[k]>=0)||!Array.isArray(w.shipments)||!Array.isArray(w.history)||!w.last)throw Error('Invalid ledger.');
 for(const s of w.shipments)if(!s||!['Harbor','Highland'].includes(s.to)||!['food','goods'].includes(s.resource)||!finite(s.amount)||s.amount<=0||!finite(s.arrival)||!['transit','delivered'].includes(s.status))throw Error('Invalid shipment.');
 w.civicBudget??={school:100,police:100,fire:100};if(typeof w.civicBudget!=='object'||w.civicBudget===null||Array.isArray(w.civicBudget)||!Object.keys(CIVIC).every(type=>Number.isInteger(w.civicBudget[type])&&w.civicBudget[type]>=0&&w.civicBudget[type]<=150))throw Error('Invalid civic funding.');
 w.incidents??=[];if(!Array.isArray(w.incidents)||w.incidents.length>80||!w.incidents.every(i=>validIncident(i,SIZE)))throw Error('Invalid incident log.');
 if(w.last.utilities!==undefined&&!validUtilityReport(w.last.utilities))throw Error('Invalid utility report.');
 if(w.last.civic!==undefined&&!validCivicReport(w.last.civic,SIZE))throw Error('Invalid civic report.');
 for(const t of w.tiles){if(t.education!==undefined&&(!finite(t.education)||t.education<0||t.education>100||t.building!=='home'))throw Error('Invalid education.');if(t.fire!==undefined&&(!Number.isInteger(t.fire)||t.fire<1||t.fire>3||t.building!=='home'))throw Error('Invalid fire state.');}
 if(w.last.transport!==undefined&&!validTransportReport(w.last.transport,SIZE))throw Error('Invalid transport ledger.');
 w.transitConfig??={};
 if(typeof w.transitConfig!=='object'||Array.isArray(w.transitConfig)||w.transitConfig===null)throw Error('Invalid transit configuration.');
 for(const [id,c]of Object.entries(w.transitConfig))if(!c||!configureLine({...w,transitConfig:{}},id,'fleet',c.fleet).ok||!configureLine({...w,transitConfig:{}},id,'fare',c.fare).ok)throw Error('Invalid transit service.');
 return w;
}
