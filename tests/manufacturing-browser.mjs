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
 const factory=63*128+23;
 const near=(a,b)=>assert.ok(Math.abs(a-b)<1e-7,`${a} != ${b}`);
 const stock=w=>(w.goodsStocks||[]).filter(s=>s.origin===factory).reduce((n,s)=>n+s.amount,0);
 for(let x=21;x<=30;x++)await place(x,64);
 for(const[g,t,x]of [['Services','power',20],['Services','water',21],['Food','farm',22],['Direct build','factory',23]]){await choose(g,t);await place(x,63);}
 await step();let w=await snap();near(w.last.goodsProduction||0,0);near(w.last.goodsLogistics.factories[factory].staffing.staff,0);near(w.last.goodsLogistics.factories[factory].staffing.laborBlocked,10);
 await choose('Tools','inspect');await place(23,63);assert.match(await page.locator('#inspector').innerText(),/Industry staff at month start: 0 \/ 24/);
 await choose('Direct build','home');await place(24,63);await place(25,63);
 for(let n=0;n<30&&stock(await snap())<60-1e-7;n++)await step();w=await snap();near(stock(w),60);assert.ok(w.last.goodsLogistics.factories[factory].staffing.staff>0);
 const live=async()=> (await(await page.request.get(BASE_URL+'/api/state')).json()).analysis;
 let a=await live();near(a.pollution.report.carbon.sources.Industry,2);near(a.status[factory].powerDemand,1);near(a.status[factory].waterDemand,.5);
 await step();w=await snap();near(w.last.pollution.carbon.sources.Industry,2);near(stock(w),60);near(w.last.goodsProduction||0,0);near(w.last.goodsLogistics.factories[factory].blocked+w.last.goodsLogistics.factories[factory].staffing.laborBlocked,10);
 await choose('Tools','inspect');await place(23,63);assert.match(await page.locator('#inspector').innerText(),/Services ready; Output store full/);assert.match(await page.locator('#inspector').innerText(),/60 \/ 60 goods/);assert.match(await page.locator('#inspector').innerText(),/0 produced \/ 10 potential/);
 assert.match(await page.locator('#inspector').innerText(),/Storage-based load ceiling: 0.0% · utility request 25.0% · emissions 10.0%/);
 assert.match(await page.locator('#inspector').innerText(),/missing workers do not yet reduce them/);
 await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/manufacturing-full.png'});
 await page.locator('#save').click();await settled(page);const saved=await snap();
 await choose('Direct build','shop');await place(26,63);await step();w=await snap();near(w.last.goodsProduction||0,0);near(stock(w),57);near(w.last.goodsConsumption,3);near(w.goods,saved.goods-3);a=await live();near(a.status[factory].powerDemand,1.9);near(a.status[factory].waterDemand,.95);near(w.last.pollution.carbon.sources.Industry,2);
 await step();w=await snap();near(w.last.goodsProduction,3);near(w.last.pollution.carbon.sources.Industry,7.4);near(w.last.goodsLogistics.factories[factory].blocked+w.last.goodsLogistics.factories[factory].staffing.laborBlocked,7);near(stock(w),57);near(w.goods,saved.goods-3);
 await choose('Tools','inspect');await place(23,63);assert.match(await page.locator('#inspector').innerText(),/3 produced \/ 10 potential/);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#panel-content').innerText(),/Factory output \/ storage-held/);
 await page.locator('#load').click();await settled(page);assert.deepEqual((await snap()).tiles,saved.tiles);near(stock(await snap()),60);
 await page.reload();await page.locator('[data-tool=road]').waitFor();near(stock(await snap()),60);
 await choose('Streets','sharedPath');await place(0,60);await page.locator('[data-panel=strategy]').click();assert.equal(await page.locator('#goods-gateway option[value="7680"]').count(),0,'boundary paths are not import gateways');
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',checks:['unsold factory fills and stops','idle and partial utility requests','live and completed industrial emissions retain correct month timing','inspector explains live and completed production','sales free storage before next monthly production','partial production conserves goods','guide reports held output','checkpoint and reload retain full store','boundary paths excluded from goods import selector'],pageErrors:errors},null,2));
}finally{await browser.close();}
