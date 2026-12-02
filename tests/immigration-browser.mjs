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
 for(let x=21;x<=40;x++)await place(x,64);
 for(const[g,k,x,y]of [['Services','power',18,63],['Services','water',19,63],['Food','farm',22,63],['Direct build','factory',23,63],['Direct build','home',24,63],['Direct build','home',25,63],['Direct build','shop',26,63]]){await choose(g,k);await place(x,y);}
 await choose('Tools','bulldoze');await place(10,64);await step();let w=await snap();assert.equal(w.population,0);assert.equal(w.last.immigration.settled,0);assert.match(w.last.immigration.homes[63*128+24].reason,/No available passenger gateway/);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#immigration-ledger').innerText(),/0 settled/);assert.match(await page.locator('#immigration-summary').innerText(),/roads reach 0 home/);assert.match(await page.locator('#immigration-summary').innerText(),/Arrival holds/);await page.locator('#immigration-summary button').filter({hasText:'Inspect held home'}).click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect');assert.match(await page.locator('#inspector').innerText(),/No available passenger gateway/);
 await choose('Streets','road');await place(10,64);await step();w=await snap();assert.equal(w.population,8);assert.equal(w.last.immigration.settled,8);assert.equal(w.last.populationChange.arrived,8);
 const road=64*128+10;assert.equal(w.last.immigration.roadPasses[road],4);assert.ok(w.last.traffic.cells[road].served.cars>=4);assert.ok(w.last.immigration.journeys.every(j=>j.gateway===64*128&&j.path.includes(road)));
 for(const[g,k,x,y]of [['Direct build','home',27,63],['Rail','busDepot',28,63],['Rail','busStop',8,65],['Rail','busStop',35,65]]){await choose(g,k);await place(x,y);}
 await page.locator('[data-panel=guide]').click();await page.locator('[data-config=fleet]').fill('8');await page.locator('[data-apply-line]').click();await settled(page);await step();
 const beforeHold=(await snap()).population;
 await page.locator('[data-config=fleet]').fill('0');await page.locator('[data-apply-line]').click();await settled(page);
 await step();w=await snap();assert.equal(w.last.immigration.settled,0);assert.ok(w.last.immigration.waiting>0);assert.equal(w.population,beforeHold);assert.ok(w.immigration.queue.length>0);
 await page.locator('#save').click();await settled(page);const saved=await snap();await step();await page.locator('#load').click();await settled(page);w=await snap();assert.deepEqual(w.immigration,saved.immigration);assert.deepEqual(w.last.immigration,saved.last.immigration);
 await page.locator('[data-config=fleet]').fill('0');await page.locator('[data-apply-line]').click();await settled(page);
 let resumed=false;for(let n=0;n<4;n++){await step();w=await snap();if(w.last.immigration.settled>0){resumed=true;break;}}assert.ok(resumed,'queued arrivals never resumed after road capacity returned');
 await choose('Air & Sea','airport');await place(32,62);await choose('Tools','bulldoze');await place(10,64);await step();w=await snap();
 assert.ok(w.last.immigration.settled>0);assert.ok(w.last.immigration.journeys.every(j=>j.gateway===62*128+32));assert.equal(w.last.aviation.immigrationFlights,1);assert.ok(w.last.aviation.flightsHandled<=w.last.aviation.runwaySlots);
 const queue=w.immigration;await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await snap()).immigration,queue);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#immigration-ledger').innerText(),/settled.*cancelled.*remaining/);
 await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/immigration-browser.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['no teleport growth after border road cut','gateway reconnection admits residents','sourced one-way car reservations are served','operated buses create a real arrival hold','queue and ledger survive save/load','capacity restoration resumes queued cohorts','airport admits residents after border road isolation and shares runway slots','reload preserves queue'],pageErrors:errors},null,2));
}finally{await browser.close();}
