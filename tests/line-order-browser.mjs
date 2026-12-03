import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const state=async()=>{const r=await page.request.get(BASE_URL+'/api/state');return r.json();};
 for(let x=21;x<=55;x++)await place(x,64);
 for(const [g,t,x]of [['Services','power',20],['Services','water',21],['Direct build','home',22],['Direct build','factory',40],['Direct build','farm',51]]){await choose(g,t);await place(x,63);}
 await choose('Rail','tram');for(let x=22;x<=40;x++)await place(x,64);
 await choose('Rail','stationTram');for(const[x,y]of [[22,65],[40,65],[24,63]])await place(x,y);
 await page.locator('[data-panel=guide]').click();await page.locator('[data-config=fleet]').fill('4');await page.locator('[data-config=fare]').fill('0');await page.locator('[data-apply-line]').click();await settled(page);
 const before=(await state()).analysis.lines[0],id=before.id;const label=await page.locator('.transit-card > b').innerText();
 await page.locator('details[data-disclosure^="stop-order-"] summary').click();
 await page.locator('[data-reorder-line][data-stop-position="0"][data-direction="1"]').click();await settled(page);
 let after=(await state()).analysis.lines[0];const desired=[before.stations[1],before.stations[0],before.stations[2]];
 assert.equal(await page.locator('.transit-card > b').innerText(),label,'reordering must keep the displayed service name');assert.equal(after.id,id);assert.deepEqual(after.stations,desired);assert.ok(after.roundTripMinutes<before.roundTripMinutes);assert.ok(after.headway<before.headway);assert.equal(after.fleet,4);assert.equal(after.fare,0);
 assert.match(await page.locator('details[data-disclosure^="stop-order-"] summary').innerText(),/custom/);
 await page.locator('[data-show-line]').click();assert.equal(await page.locator('[data-show-line]').innerText(),'Hide');
 await page.locator('#step').click();await settled(page);assert.ok((await page.evaluate(()=>window.citySnapshot())).last.transport.transit>0);
 await page.locator('[data-panel=traffic]').click();await page.locator('[data-traffic-order]').click();assert.equal(await page.locator('details[data-disclosure^="stop-order-"]').evaluate(el=>el.open),true);
 await page.locator('#save').click();await settled(page);const checkpoint=await page.evaluate(()=>window.citySnapshot());
 await page.locator('[data-auto-order]').click();await settled(page);assert.deepEqual((await state()).analysis.lines[0].stations,before.stations);
 await page.locator('#load').click();await settled(page);assert.deepEqual(await page.evaluate(()=>window.citySnapshot()),checkpoint);
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await state()).analysis.lines[0].stations,desired);
 await choose('Tools','bulldoze');await place(30,64);await choose('Rail','tram');await place(30,64);assert.deepEqual((await state()).analysis.lines[0].stations,desired);
 assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',roundTripBefore:before.roundTripMinutes,roundTripAfter:after.roundTripMinutes,checks:['UI edits change real legs and headway','stable service ID, displayed name and fleet/fare','Traffic shortcut opens ordering controls','actual passengers','route highlight','automatic reset','exact checkpoint restoration','reload and track cut/repair retain order'],pageErrors:errors},null,2));
}finally{await browser.close();}
