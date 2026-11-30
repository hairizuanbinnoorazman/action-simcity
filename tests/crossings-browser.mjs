import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const snapshot=()=>page.evaluate(()=>window.citySnapshot());
 await place(25,66);let before=(await snapshot()).money;
 await choose('Rail','rail');await place(25,66);let world=await snapshot();assert.equal(world.money,before-85);assert.equal(world.tiles[66*128+25].road,'road');assert.equal(world.tiles[66*128+25].track,'rail');
 await place(27,66);before=(await snapshot()).money;await choose('Streets','road');await place(27,66);assert.equal((await snapshot()).money,before-62);
 await choose('Tools','inspect');await place(25,66);assert.match(await page.locator('#inspector').innerText(),/Level crossing/);assert.match(await page.locator('#inspector').innerText(),/road wait 1.5 min/);
 before=(await snapshot()).money;await choose('Streets','highway');await place(25,66);assert.equal((await snapshot()).money,before);assert.match(await page.locator('#toast').innerText(),/local road on dry land/);
 await page.locator('#save').click();await settled(page);await choose('Tools','bulldoze');await place(25,66);assert.match(await page.locator('#toast').innerText(),/Track removed; road/);world=await snapshot();assert.equal(world.tiles[66*128+25].track,null);assert.equal(world.tiles[66*128+25].road,'road');
 await page.locator('#load').click();await settled(page);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.equal((await snapshot()).tiles[66*128+25].track,'rail');
 await page.locator('#tile-x').fill('25');await page.locator('#tile-y').fill('66');await page.locator('#go').click();await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/crossings-browser.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['both construction orders and surcharge','inspector waits/costs','expressway rejected without charge','demolition retains street','checkpoint and reload retain crossing'],pageErrors:errors},null,2));
}finally{await browser.close();}
