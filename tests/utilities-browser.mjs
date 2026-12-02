import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 const status=async()=>{const s=await(await page.request.get(BASE_URL+'/api/state')).json();return s.analysis.status[63*128+24];};
 const near=(a,b)=>assert.ok(Math.abs(a-b)<1e-7,`${a} != ${b}`);
 const balance=w=>{const p=w.last.utilities.power,q=w.last.utilities.water;near(p.generated+p.discharged,p.delivered+p.charged);near(q.pumped+q.discharged,q.delivered+q.charged);};
 for(let x=21;x<=30;x++)await place(x,64);
 for(const[group,tool,x,y]of [['Services','power',18,63],['Services','water',19,63],['Food','farm',22,63],['Direct build','factory',23,63],['Direct build','home',24,63],['Direct build','home',25,63],['Direct build','shop',26,63],['Utilities','battery',20,65],['Utilities','tank',21,65]]){await choose(group,tool);await place(x,y);}
 for(const tool of ['cable','pipe','sewer']){await choose('Utilities',tool);for(let x=18;x<=30;x++)await place(x,64);}
 assert.ok((await status()).active);
 await choose('Utilities','cutCable');await place(22,64);let s=await status();assert.equal(s.power,false);assert.equal(s.water,true);assert.equal(s.sewer,true);
 await choose('Utilities','cable');await place(22,64);assert.ok((await status()).active);
 await choose('Utilities','cutPipe');await place(22,64);s=await status();assert.equal(s.power,true);assert.equal(s.water,false);near(s.sewageDemand,0);
 await choose('Utilities','pipe');await place(22,64);assert.ok((await status()).active);
 await choose('Utilities','cutSewer');await place(22,64);s=await status();assert.equal(s.power,true);assert.equal(s.water,true);assert.equal(s.sewer,false);
 await choose('Utilities','sewer');await place(22,64);assert.ok((await status()).active);
 const battery=65*128+20,tank=65*128+21;
 for(let n=0;n<3;n++){await step();const w=await snap();balance(w);near(w.last.utilities.power.discharged,0);near(w.last.utilities.water.discharged,0);}
 let w=await snap();near(w.tiles[battery].energy,24);near(w.tiles[tank].storedWater,24);
 await page.locator('#save').click();await settled(page);const saved=await snap();
 await choose('Tools','bulldoze');await place(18,63);await step();w=await snap();balance(w);near(w.last.utilities.power.generated,0);assert.ok(w.last.utilities.power.discharged>0);near(w.tiles[battery].energy,24+w.last.utilities.power.charged-w.last.utilities.power.discharged);
 for(let n=0;n<2;n++){await step();w=await snap();balance(w);}
 near(w.tiles[battery].energy||0,0);
 const live=await(await page.request.get(BASE_URL+'/api/state')).json();near(live.analysis.utilities.report.power.discharged,0);assert.ok(w.last.utilities.power.discharged>0);
 await page.locator('[data-panel=services]').click();assert.match(await page.locator('#panel-content').innerText(),/live discharge preview/);assert.match(await page.locator('#storage-completed').innerText(),/Battery charge \/ discharge.*completed/);
 await page.locator('#load').click();await settled(page);w=await snap();assert.equal(w.tiles[63*128+18].building,'power');near(w.tiles[battery].energy,24);near(w.tiles[tank].storedWater,24);
 await choose('Tools','bulldoze');await place(19,63);await step();w=await snap();balance(w);near(w.last.utilities.water.pumped,0);assert.ok(w.last.utilities.water.discharged>0);near(w.tiles[tank].storedWater,24+w.last.utilities.water.charged-w.last.utilities.water.discharged);
 await page.locator('#load').click();await settled(page);assert.deepEqual((await snap()).tiles,saved.tiles);
 await page.reload();await page.locator('[data-tool=road]').waitFor();w=await snap();near(w.tiles[battery].energy,24);near(w.tiles[tank].storedWater,24);
 await page.locator('[data-panel=services]').click();assert.match(await page.locator('#panel-content').innerText(),/Sewage treated/);await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/utilities-browser.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['independent cable/pipe/sewer cuts and repair','live supply charges reserves without discharging','battery and tank fill to24','power and water outage conservation','completed storage flows remain distinct from depleted-stock previews','checkpoint restores sources and stored quantities','reload preserves independent utility state'],pageErrors:errors},null,2));
}finally{await browser.close();}
