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
 for(let x=21;x<=35;x++)await place(x,64);
 for(const[group,tool,x,y]of [['Services','power',18,63],['Services','water',19,63],['Rail','busDepot',28,63],['Rail','busStop',24,65],['Rail','busStop',35,65]]){await choose(group,tool);await place(x,y);}
 await choose('Rail','busStop');await page.locator('#tile-x').fill('30');await page.locator('#tile-y').fill('64');await page.locator('#go').click();const mapBox=await page.locator('#map').boundingBox();await page.mouse.move(mapBox.x+mapBox.width/2,mapBox.y+mapBox.height/2);await page.waitForFunction(()=>document.querySelector('#tool-info').textContent.includes('clear land beside a local road'));await place(30,64);assert.match(await page.locator('#toast').innerText(),/clear land beside a local road/);
 await page.locator('[data-panel=guide]').click();await page.locator('[data-config=fleet]').fill('8');await page.locator('[data-apply-line]').click();await settled(page);await step();
 let w=await snap();const tile=64*128+30;assert.equal(w.last.transport.transit,0);assert.equal(w.last.traffic.cells[tile].arrived.public,64);assert.equal(w.traffic.queues[tile].load.public,34);
 await page.locator('#save').click();await settled(page);const saved=await snap();await step();assert.ok((await snap()).traffic.queues[tile].load.public>34);await page.locator('#load').click();await settled(page);assert.deepEqual((await snap()).traffic,saved.traffic);
 await choose('Tools','bulldoze');await page.locator('[data-panel=traffic]').click();assert.match(await page.locator('#panel-content').innerText(),/Road traffic & congestion/);assert.ok((await page.locator('#traffic-equation').innerText()).includes('Previous backlog + new demand = all service')); assert.match(await page.locator('#panel-content').innerText(),/No riders last month/);await page.locator('[data-traffic-tile]').first().click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect');assert.equal(await page.locator('#overlay').inputValue(),'traffic');assert.match(await page.locator('#inspector').innerText(),/JAM:/);
 await choose('Streets','busLane');for(let x=24;x<=35;x++)await place(x,64);assert.equal((await snap()).traffic.queues[tile].load.public,34,'upgrade must preserve old requests');
 for(let m=0;m<3;m++)await step();w=await snap();assert.deepEqual(w.traffic.queues,{});assert.equal(w.last.traffic.cells[tile].arrived.public,64);assert.equal(w.last.traffic.cells[tile].reserved,120);
 await choose('Streets','road');for(let x=24;x<=35;x++)await place(x,64);await step();assert.equal((await snap()).traffic.queues[tile].load.public,34);
 await choose('Tools','bulldoze');await place(30,64);w=await snap();assert.equal(w.traffic.queues[tile],undefined);assert.equal(w.traffic.cancelled[tile].public,34);await page.locator('[data-panel=traffic]').click();assert.match(await page.locator('#panel-content').innerText(),/cancelled by road removal/);
 await step();w=await snap();assert.equal(w.last.traffic.cancelled.public,34);assert.equal(w.last.traffic.arrived.public,0);assert.match(await page.locator('#panel-content').innerText(),/Earlier public-service demand is still draining/);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await snap()).traffic,w.traffic);
 assert.deepEqual(errors,[]);await mkdir('reports',{recursive:true});await page.locator('[data-panel=traffic]').click();await page.screenshot({path:'reports/traffic-browser.png'});
 console.log(JSON.stringify({result:'pass',checks:['real operated fleet creates road demand even empty','monthly capacity produces persistent queues','checkpoint retains queues','inspect jam disarms bulldoze and shows overlay','BRT upgrade retains then drains backlog','road removal records cancellation','broken line creates no new demand','reload preserves ledger'],pageErrors:errors},null,2));
}finally{await browser.close();}
