import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 for(let x=21;x<=35;x++)await place(x,64);
 for(const[g,t,x,y]of [['Services','power',18,63],['Services','water',19,63],['Rail','busDepot',28,63],['Rail','busStop',24,65],['Rail','busStop',35,65]]){await choose(g,t);await place(x,y);}
 await page.locator('[data-panel=guide]').click();
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 const preview=async()=>{const reply=page.waitForResponse(r=>r.url().includes('/api/fleet-pressure?'));await page.locator('[data-preview-fleet]').click();const p=await(await reply).json();await page.waitForFunction(()=>!document.querySelector('[data-preview-fleet]').disabled);return p;};
 const before=await snap(),revision=await page.evaluate(()=>window.serverSnapshot().revision);
 await page.locator('[data-config=fleet]').fill('4');let p=await preview();assert.equal(p.currentFleet,1);assert.ok(p.overloadedCells>0);assert.equal(p.maxFleet,3);assert.equal(p.worst[0].units,64);assert.match(await page.locator('.fleet-pressure').innerText(),/Public fleets alone exceed capacity/);assert.deepEqual(await snap(),before);assert.equal(await page.evaluate(()=>window.serverSnapshot().revision),revision);assert.equal(await page.locator('[data-config=fleet]').inputValue(),'4');
 await page.locator('[data-config=fleet]').fill('3');assert.match(await page.locator('.fleet-pressure').innerText(),/Fleet changed/);p=await preview();assert.equal(p.overloadedCells,0);
 await page.locator('[data-config=fleet]').fill('4');p=await preview();await page.locator('[data-apply-line]').click();await settled(page);assert.match(await page.locator('.fleet-pressure').innerText(),/Preview is stale/);
 await page.locator('#step').click();await settled(page);const actual=await snap(),tile=p.worst[0].tile;assert.equal(actual.last.traffic.cells[tile].arrived.public,p.worst[0].passes);assert.equal(actual.last.traffic.cells[tile].after.public,2);assert.equal(actual.last.transport.transit,0);
 await choose('Streets','busLane');for(let x=24;x<=35;x++)await place(x,64);await page.locator('[data-config=fleet]').fill('8');p=await preview();assert.equal(p.overloadedCells,0);assert.equal(p.worst[0].reserved,120);assert.equal(p.maxFleet,8);assert.match(await page.locator('.fleet-pressure').innerText(),/Cars, freight, old backlog/);
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',checks:['unapplied draft fleet preview changes no state or revision','four empty buses exceed local capacity','three buses fit public-only budget','draft and revision changes invalidate preview','actual empty-fleet passes and queues match preview','BRT protected capacity supports eight in public-only scenario','limitations remain visible'],pageErrors:errors},null,2));
}finally{await browser.close();}
