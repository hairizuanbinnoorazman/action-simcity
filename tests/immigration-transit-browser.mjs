import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,k)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${k}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=25;x++)await place(x,64);
 for(let x=55;x<=70;x++)await place(x,64);
 for(const[g,k,x]of [['Services','power',18],['Services','water',19],['Services','power',55],['Services','water',56],['Direct build','factory',57],['Food','farm',58],['Food','foodStore',59],['Direct build','home',62]]){await choose(g,k);await place(x,63);}
 // Establish resident farm workers and a real local reserve over a temporary road.
 await choose('Streets','road');for(let x=26;x<=54;x++)await place(x,64);
 for(let n=0;n<5;n++)await step();assert.equal((await snap()).tiles[63*128+62].pop,20);
 assert.ok((await snap()).foodStocks.some(s=>s.kind==='foodStore'&&s.amount>0));
 await choose('Tools','bulldoze');await place(40,64);await choose('Direct build','home');await place(60,63);
 await choose('Rail','metro');for(let x=20;x<=65;x++)await place(x,66);
 await choose('Rail','stationMetro');await place(20,64);assert.match(await page.locator('#toast').innerText(),/clear land beside a local road/);await place(20,65);await place(65,65);
 await page.locator('[data-panel=guide]').click();
 const configure=async(fleet)=>{await page.locator('[data-config=fleet]').fill(String(fleet));await page.locator('[data-config=fare]').fill('3');await page.locator('[data-apply-line]').click();await settled(page);};
 await configure(1);await step();let w=await snap();const home=63*128+60;
 assert.equal(w.tiles[home].pop,4);assert.equal(w.last.immigration.transitSettled,4);assert.equal(w.last.immigration.transitFares,12);
 assert.equal(w.last.transport.lines[0].immigrationPassengers,4);assert.ok(w.last.transport.lines[0].passengers<=w.last.transport.lines[0].capacity);
 assert.equal(Object.keys(w.last.immigration.roadPasses).length,1);assert.equal(w.last.immigration.roadPasses[64*128],2);assert.equal(w.last.immigration.journeys[0].mode,'transit');assert.deepEqual(w.last.immigration.journeys[0].stops,[65*128+20,65*128+65]);
 assert.match(await page.locator('.transit-card').innerText(),/4 immigration boardings/);assert.match(await page.locator('#immigration-summary').innerText(),/4 by transit/);
 await choose('Tools','bulldoze');await page.locator('#tile-x').fill('60');await page.locator('#tile-y').fill('63');await page.locator('#go').click();
 const beforeRoute=await snap();await page.locator('[data-arrival-route]').click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect');assert.deepEqual(await snap(),beforeRoute);assert.match(await page.locator('[data-arrival-route]').innerText(),/Hide/);assert.match(await page.locator('#inspector').innerText(),/Stops:.*20, 65.*65, 65/);
 await mkdir('reports',{recursive:true});await page.evaluate(()=>new Promise(requestAnimationFrame));await page.screenshot({path:'reports/immigration-transit-route.png'});
 assert.doesNotMatch(await page.locator('[data-config=fleet]').getAttribute('aria-label'),/metro:[0-9]/);
 await page.locator('#save').click();await settled(page);const saved=await snap();await step();await page.locator('#load').click();await settled(page);assert.deepEqual((await snap()).last.immigration,saved.last.immigration);
 await configure(0);await step();w=await snap();assert.equal(w.tiles[home].pop,4);assert.equal(w.last.immigration.settled,0);assert.match(w.last.immigration.homes[home].reason,/suspended.*fleet 0/);assert.doesNotMatch(await page.locator('.objective').filter({hasText:'Run a passenger service'}).getAttribute('class'),/done/);await page.locator('#immigration-summary [data-traffic-fleet]').click();assert.ok(await page.locator('[data-config=fleet]').evaluate(el=>document.activeElement===el));
 await configure(1);await step();assert.equal((await snap()).last.immigration.transitSettled,4);
 await choose('Tools','bulldoze');await place(40,66);await step();assert.equal((await snap()).last.immigration.settled,0);
 await choose('Rail','metro');await place(40,66);await step();assert.equal((await snap()).last.immigration.transitSettled,4);
 await choose('Air & Sea','airport');await place(22,62);await choose('Tools','bulldoze');await place(10,64);await step();w=await snap();
 assert.equal(w.last.immigration.transitSettled,4);assert.equal(Object.keys(w.last.immigration.roadPasses).length,0);assert.equal(w.last.aviation.immigrationFlights,1);assert.equal(w.last.immigration.journeys[0].gateway,62*128+22);
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await snap()).last.immigration,w.last.immigration);
 await page.locator('[data-panel=guide]').click();await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/immigration-transit-browser.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['metro reaches a road-disconnected home','shared one-way occupancy and immigrant fares','border traffic counts only entry cars','save/load retains transit ledger','suspension and track cuts hold growth','repair resumes arrivals','airport-to-metro arrives without fabricated cars','historical arrival map is safe and shows exact stops','suspension names the service and links its fleet control','running milestone and readable control labels','reload preserves allocation'],pageErrors:errors},null,2));
}finally{await browser.close();}
