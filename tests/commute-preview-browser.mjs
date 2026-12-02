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
 const configure=async(fare)=>{await page.locator('[data-config=fleet]').fill('4');await page.locator('[data-config=fare]').fill(String(fare));await page.locator('[data-apply-line]').click();await settled(page);};
 const compare=async()=>{await page.locator('#compare-commute').click();await page.locator('.commute-preview .ledger').first().waitFor();};
 for(let x=21;x<=55;x++)await place(x,64);
 for(const [g,t,x]of [['Services','power',20],['Services','water',21],['Direct build','home',22],['Direct build','factory',40],['Direct build','farm',51]]){await choose(g,t);await place(x,63);}
 await choose('Rail','tram');for(let x=22;x<=40;x++)await place(x,64);await choose('Rail','stationTram');await place(22,65);await place(40,65);await configure(0);
 await choose('Tools','inspect');await place(22,63);const before=await page.evaluate(()=>window.serverSnapshot().revision);await compare();assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Public transit/);assert.equal(await page.evaluate(()=>window.serverSnapshot().revision),before,'comparison must not mutate city');
 await choose('Direct build','home');await page.locator('[data-preview-route="0"]').click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect','Show route must switch away from construction');assert.equal(await page.locator('[data-preview-route="0"]').innerText(),'Hide route');await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/commute-preview.png'});
 await page.locator('#step').click();await settled(page);assert.ok((await page.evaluate(()=>window.citySnapshot())).last.transport.transit>0,'actual riders must use free frequent tram');assert.match(await page.locator('.commute-preview').innerText(),/Refresh to compare against the latest server snapshot/);
 await configure(10);await compare();assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Driving/);
 await page.locator('#step').click();await settled(page);assert.ok((await page.evaluate(()=>window.citySnapshot())).last.transport.car>0,'actual commuters must switch with high fare');
 await configure(0);await compare();assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Public transit/);await choose('Direct build','factory');await place(24,63);await choose('Tools','inspect');await place(22,63);await compare();assert.equal(await page.locator('.commute-preview .ledger').count(),4);assert.match(await page.locator('.commute-preview .ledger b').first().innerText(),/Preferred: Walking/);const losing=page.locator('.commute-preview .ledger').filter({hasText:'Best itinerary requiring a ride'});assert.equal(await losing.count(),1);await losing.locator('button').click();assert.equal(await losing.locator('button').innerText(),'Hide route');await page.screenshot({path:'reports/commute-losing-transit.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['read-only housing preview','free frequent tram preferred and used by actual riders','map route toggle','stale preview after revision','high fare favors driving and actual car commute','refresh after fare restoration','losing transit itinerary shown beside faster walking'],pageErrors:errors},null,2));
}finally{await browser.close();}
