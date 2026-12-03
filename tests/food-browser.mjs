import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=42;x++)await place(x,64);
 for(const[g,t,x]of [['Services','power',18],['Services','water',19],['Direct build','farm',22],['Services','power',30],['Services','water',31],['Direct build','factory',32],['Direct build','shop',33],['Direct build','home',34],['Direct build','home',35]]){await choose(g,t);await place(x,63);}
 for(let n=0;n<3;n++)await step();let w=await snap();assert.ok(w.population>=16);assert.equal(w.last.foodLogistics.unmet,0);assert.ok(w.last.foodLogistics.movements.every(m=>m.from===63*128+22));assert.ok(w.last.foodLogistics.delivered>0);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('.food-logistics').innerText(),/Food origins & household supply/);
 await choose('Tools','bulldoze');await place(27,64);const before=(await snap()).population;await step();w=await snap();assert.ok(w.food>0);assert.ok(w.last.foodLogistics.unmet>0);assert.equal(w.last.foodLogistics.delivered,0);assert.deepEqual(w.last.foodLogistics.roadPasses,{});assert.equal(w.population,before-4);
 await choose('Tools','inspect');await place(34,63);assert.match(await page.locator('#inspector').innerText(),/FOOD SHORTAGE/);
 await page.locator('#save').click();await settled(page);const checkpoint=await snap();await choose('Streets','road');await place(27,64);await step();assert.equal((await snap()).last.foodLogistics.unmet,0);await page.locator('#load').click();await settled(page);assert.deepEqual(await snap(),checkpoint);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual(await snap(),checkpoint);
 await choose('Streets','road');await place(27,64);await step();w=await snap();assert.equal(w.last.foodLogistics.unmet,0);assert.ok(w.last.foodLogistics.delivered>0);
 const farm=63*128+22,stock=w.foodStocks.filter(s=>s.origin===farm).reduce((n,s)=>n+s.amount,0),food=w.food;await choose('Tools','bulldoze');await place(22,63);w=await snap();assert.ok(Math.abs(w.food-(food-stock))<1e-6);assert.ok(w.foodStocks.every(s=>s.origin!==farm));assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['farm-sourced household food and lorries','high citywide food does not feed road-disconnected homes','local shortages reduce affected households only','inspector explains food route shortage','exact stock/report checkpoint and reload','repair restores delivery','farm demolition removes its stored food'],pageErrors:errors},null,2));
}finally{await browser.close();}
