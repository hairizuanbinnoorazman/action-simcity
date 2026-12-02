import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];
 page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=30;x++)await place(x,64);
 for(const [group,tool,x]of [['Services','power',18],['Services','water',19],['Direct build','shop',26]]){await choose(group,tool);await place(x,63);}
 await page.locator('[data-panel=strategy]').click();
 const money=(await snap()).money;
 await page.locator('#goods-gateway').selectOption(String(64*128));await page.locator('#goods-amount').fill('12');
 await page.locator('#order-goods').click();await settled(page);
 let w=await snap();assert.equal(w.money,money-72);assert.equal(w.goods,80);assert.equal(w.goodsImports[0].status,'transit');
 await step();w=await snap();assert.equal(w.last.goodsLogistics.imported,0);assert.equal(w.last.goodsLogistics.movements[0].from,64*128);assert.equal(w.last.goodsLogistics.movements[0].to,63*128+26);
 await page.locator('#save').click();await settled(page);const saved=await snap();
 await step();w=await snap();assert.equal(w.last.goodsLogistics.imported,12);assert.equal(w.goodsImports[0].status,'delivered');
 await page.locator('#load').click();await settled(page);w=await snap();assert.deepEqual(w.goodsStocks,saved.goodsStocks);assert.deepEqual(w.goodsImports,saved.goodsImports);
 await choose('Direct build','factory');await place(23,63);
 await choose('Tools','bulldoze');await place(22,64);await step();w=await snap();
 assert.equal(w.last.goodsLogistics.imported,12);assert.equal(w.last.goodsLogistics.movements.length,1);assert.equal(w.last.goodsLogistics.movements[0].from,63*128+23,'island shop must draw from its real factory, not stranded border stock');
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#panel-content').innerText(),/Goods origins & road deliveries/);
 await page.locator('#panel-content details').filter({hasText:'Last month’s road delivery sample'}).locator('summary').click();
 const inspect=page.locator('#panel-content button').filter({hasText:'From Industry (23, 63)'});
 await inspect.click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect');assert.match(await page.locator('#inspector').innerText(),/Next output preview: 10 \/ 10 goods/);assert.match(await page.locator('#inspector').innerText(),/local frontage.*customer access/);
 await choose('Tools','bulldoze');await place(25,64);await step();w=await snap();assert.equal(w.last.goodsLogistics.delivered,0);assert.equal(w.last.goodsLogistics.unmet,3);assert.deepEqual(w.last.goodsLogistics.roadPasses,{});
 await page.locator('#tile-x').fill('26');await page.locator('#tile-y').fill('63');await page.locator('#go').click();assert.match(await page.locator('#inspector').innerText(),/3 goods unmet last month/);
 await page.locator('[data-panel=strategy]').click();await page.locator('#goods-amount').fill('60');await page.locator('#order-goods').click();await settled(page);w=await snap();const beforeRefund=w.money;
 await page.locator('[data-cancel-import="2"]').click();await settled(page);w=await snap();assert.equal(w.money,beforeRefund+360);assert.equal(w.goodsImports[1].status,'cancelled');assert.equal(await page.locator('[data-cancel-import="2"]').count(),0);
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await snap()).goodsStocks,w.goodsStocks);
 assert.deepEqual(errors,[]);await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/goods-browser.png'});
 console.log(JSON.stringify({result:'pass',checks:['paid border import','arrival delay','stock and pending order checkpoint recovery','connected border deliveries','road cut leaves only actual island-factory sourcing','inspect source disarms bulldoze','cut holds known stock and exposes unmet demand','undelivered cancellation refunds once','reload preserves provenance'],pageErrors:errors},null,2));
}finally{await browser.close();}
