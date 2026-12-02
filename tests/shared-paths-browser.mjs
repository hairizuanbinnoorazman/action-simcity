import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 const compare=async()=>{await choose('Tools','inspect');await place(24,63);await page.locator('#compare-commute').click();await page.locator('.commute-preview .ledger').first().waitFor();};
 for(let x=21;x<=50;x++)await place(x,64);
 for(const[g,t,x]of [['Services','power',40],['Services','water',41],['Food','farm',42],['Direct build','factory',43],['Direct build','home',24]]){await choose(g,t);await place(x,63);}
 for(let n=0;n<3;n++)await step();let w=await snap();assert.ok(w.population>0);
 await compare();assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Driving/);
 await choose('Tools','bulldoze');for(let x=26;x<40;x++)await place(x,64);
 await choose('Streets','sharedPath');for(let x=26;x<40;x++)await place(x,64);
 w=await snap();for(let x=26;x<40;x++){assert.equal(w.tiles[64*128+x].road,'sharedPath');assert.ok(w.tiles[64*128+x].u>0,'independent conduits remain');}
 await compare();assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Cycling/);assert.equal(await page.locator('.commute-preview .ledger').count(),2);
 await page.locator('[data-preview-route="0"]').click();await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/shared-paths-commute.png'});
 await step();w=await snap();assert.ok(w.last.transport.bike>0);assert.equal(w.last.transport.car,0);assert.equal(w.last.transport.unserved,0);
 assert.ok(w.last.transport.journeys.some(j=>j.mode==='bike'&&j.path.includes(64*128+32)));
 assert.equal(w.last.traffic.cells[64*128+32],undefined,'path has no motor demand');
 await page.locator('#save').click();await settled(page);const saved=await snap();assert.match(await page.locator('.commute-preview').innerText(),/Refresh to compare against the latest server snapshot/);assert.doesNotMatch(await page.locator('.commute-preview').innerText(),/Pause for a stable/);assert.equal(await page.locator('#place').innerText(),'Inspect here');
 await choose('Tools','bulldoze');await place(32,64);await choose('Tools','inspect');await place(24,63);await page.locator('#compare-commute').click();await page.waitForFunction(()=>document.querySelector('.commute-preview')?.innerText.includes('No operational jobs are reachable'));
 await choose('Streets','sharedPath');await place(32,64);await compare();assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Cycling/);
 await page.locator('#load').click();await settled(page);assert.deepEqual((await snap()).tiles,saved.tiles);
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await snap()).tiles,saved.tiles);
 await choose('Tools','inspect');await place(32,64);assert.match(await page.locator('#inspector').innerText(),/no motor traffic, frontage or automatic conduits/);
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',population:w.population,checks:['driving before path conversion','cycling preferred and used across separate road districts','conduits retained','no motor traffic on paths','cut and repair change live commute reachability','save/load/reload preserve paths','path inspector explains service access'],pageErrors:errors},null,2));
}finally{await browser.close();}
