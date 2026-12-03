import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);page.on('dialog',d=>d.accept());await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 await page.locator('[data-panel=strategy]').click();await page.locator('#goods-gateway').selectOption(String(64*128));
 const money=(await snap()).money;await page.locator('#goods-amount').fill('60');await page.locator('#order-food').click();await settled(page);
 let w=await snap();assert.equal(w.money,money-180);assert.equal(w.goodsImports[0].resource,'food');assert.equal(w.goodsImports[0].remaining,60);assert.equal(w.food,200);
 await page.locator('#goods-amount').fill('12');await page.locator('#order-goods').click();await settled(page);assert.equal((await snap()).money,money-252);
 await choose('Tools','bulldoze');await place(0,64);await step();await step();w=await snap();assert.equal(w.goodsImports[0].status,'waiting');assert.equal(w.last.foodLogistics.imported||0,0);assert.equal(w.food,200);
 await choose('Streets','road');await place(0,64);await step();w=await snap();assert.equal(w.last.foodLogistics.imported,48);assert.equal(w.last.goodsLogistics.imported||0,0);assert.equal(w.goodsImports[0].remaining,12);assert.equal(w.goodsImports[1].remaining,12);assert.equal(w.food,248);
 assert.equal(w.foodStocks.find(s=>s.origin===64*128&&s.kind==='border').amount,248);await choose('Tools','inspect');await place(0,64);assert.match(await page.locator('#inspector').innerText(),/Border food reserve · live: 248 food/);
 await page.locator('#save').click();await settled(page);const saved=await snap();
 await page.locator('[data-panel=strategy]').click();const beforeCancel=w.money;await page.locator('[data-cancel-import="1"]').click();await settled(page);w=await snap();assert.equal(w.money,beforeCancel+36);assert.equal(w.food,248);assert.equal(w.goodsImports[0].status,'cancelled');
 await step();w=await snap();assert.equal(w.last.goodsLogistics.imported,12);assert.equal(w.last.foodLogistics.imported||0,0);
 await page.locator('#load').click();await settled(page);assert.deepEqual(await snap(),saved);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual(await snap(),saved);
 await choose('Streets','road');for(let x=21;x<=40;x++)await place(x,64);
 await choose('Services','power');await place(18,63);await choose('Services','water');await place(19,63);
 await choose('Districts','zoneIndustrial');await place(35,63);await choose('Districts','zoneResidential');await place(24,63);
 for(let n=0;n<8;n++)await step();w=await snap();assert.ok(w.population>0);assert.ok(w.last.foodLogistics.delivered>0);assert.ok(w.last.foodLogistics.movements.every(m=>m.from===64*128));assert.equal(w.last.foodProduction||0,0);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#panel-content').innerText(),/Food unloaded from imports/);
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',checks:['food order payment and no premature stock','shared food/goods FIFO unloading','missing gateway holds food then road repair resumes','declared border stock provenance','refund only undelivered food','exact checkpoint/reload retains mixed queue','zoned homes receive border food without farm harvest'],pageErrors:errors},null,2));
}finally{await browser.close();}
