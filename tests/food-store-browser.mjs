import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};const step=async()=>{await page.locator('#step').click();await settled(page);};const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=42;x++)await place(x,64);
 for(const[g,t,x]of [['Services','power',18],['Services','water',19],['Food','farm',22],['Services','power',30],['Services','water',31],['Direct build','factory',32],['Direct build','shop',33],['Direct build','home',34],['Direct build','home',35],['Food','foodStore',36]]){await choose(g,t);await place(x,63);}
 for(let n=0;n<3;n++)await step();let w=await snap();const store=63*128+36,stored=w=>w.foodStocks.filter(s=>s.origin===store&&s.kind==='foodStore').reduce((n,s)=>n+s.amount,0);assert.ok(stored(w)>0);assert.ok(w.last.foodLogistics.stored>0);assert.ok(w.last.foodLogistics.movements.some(m=>m.purpose==='food storage'&&m.to===store));
 await choose('Tools','inspect');await place(36,63);assert.match(await page.locator('#inspector').innerText(),/Food store · live:.*\/ 240 food/);
 await choose('Tools','bulldoze');await place(27,64);const stockBefore=stored(await snap());await step();w=await snap();assert.equal(w.last.foodLogistics.unmet,0);assert.equal(w.last.foodLogistics.stored||0,0);assert.ok(stored(w)<stockBefore);assert.ok(w.last.foodLogistics.movements.some(m=>m.from===store&&m.purpose==='food'));
 await page.locator('#save').click();await settled(page);const checkpoint=await snap();await step();await page.locator('#load').click();await settled(page);assert.deepEqual(await snap(),checkpoint);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual(await snap(),checkpoint);
 await choose('Utilities','cutCable');await place(36,64);await step();w=await snap();assert.ok(w.last.foodLogistics.unmet>0);assert.ok(!w.last.foodLogistics.movements.some(m=>m.from===store||m.to===store));
 await choose('Utilities','cable');await place(36,64);await step();assert.equal((await snap()).last.foodLogistics.unmet,0);
 await choose('Streets','road');await place(27,64);const before=await snap();await step();w=await snap();assert.equal(w.last.foodLogistics.stored,48);assert.ok(Math.abs(w.food-before.food-w.last.foodProduction+w.last.foodConsumption)<1e-6);
 const food=w.food,stock=stored(w);await choose('Tools','bulldoze');await place(36,63);w=await snap();assert.ok(Math.abs(w.food-(food-stock))<1e-6);assert.ok(!w.foodStocks.some(s=>s.origin===store));assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['UI builds serviced finite food store','real farm-surplus intake and transfer samples','local store feeds homes across farm-road cut','store/refill/household transfers conserve city food','exact checkpoint/reload retains reserve','unpowered store stops handling','power and source-road repair restore service','48-unit intake limit','demolition retires stored food'],pageErrors:errors},null,2));
}finally{await browser.close();}
