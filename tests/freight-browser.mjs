import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}), errors=[];
 page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snapshot=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=56;x++) await place(x,64);
 for(const [group,tool,x] of [['Services','power',18],['Services','water',19],['Direct build','factory',23],['Food','farm',20],['Direct build','home',26],['Direct build','home',27]]){await choose(group,tool);await place(x,63);}
 for(const tool of ['cable','pipe','sewer']) {await choose('Utilities',tool);for(let x=18;x<=56;x++)await place(x,64);}
 // Build a real staffed reserve before introducing the receiving customers.
 const factory=63*128+23;
 const stock=w=>(w.goodsStocks||[]).filter(s=>s.origin===factory).reduce((n,s)=>n+s.amount,0);
 for(let n=0;n<30&&stock(await snapshot())<60-1e-7;n++)await step();
 assert.ok(stock(await snapshot())>=60-1e-7,'resident workers must fill the source store');
 await choose('Direct build','shop');for(let x=52;x<=54;x++)await place(x,63);
 await choose('Rail','rail');for(let x=24;x<=54;x++)await place(x,66);
 await choose('Rail','freightTerminal');await place(24,65);await place(54,65);await step();
 let world=await snapshot();assert.equal(world.last.freight.loaded,12);assert.equal(world.last.freight.unloaded,0);assert.equal(world.freight.orders.length,1);
 await choose('Tools','bulldoze');await place(40,66);await step();world=await snapshot();assert.equal(world.last.freight.blocked,1);assert.equal(world.last.freight.unloaded,0);
 const hold=page.locator('#panel-content button').filter({hasText:'Inspect hold'});await hold.click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect','Inspect hold must disarm Bulldoze');assert.match(await page.locator('#inspector').innerText(),/\(40, 66\)/);
 await page.locator('#save').click();await settled(page);const checkpoint=await snapshot();await step();await page.locator('#load').click();await settled(page);world=await snapshot();assert.equal(world.month,checkpoint.month);assert.deepEqual(world.freight,checkpoint.freight);
 await choose('Rail','rail');await place(40,66);await step();assert.equal((await snapshot()).last.freight.unloaded,0);await step();world=await snapshot();assert.equal(world.last.freight.unloaded,12);assert.equal(world.last.freight.railSales,9);assert.equal(world.last.freight.roadSales,0);assert.equal(world.tiles[65*128+54].cargoGoods,3);
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.equal((await snapshot()).tiles[65*128+54].cargoGoods,3);
 await page.locator('#tile-x').fill('40');await page.locator('#tile-y').fill('66');await page.locator('#go').click();
 await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/freight-browser.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['UI terminal construction','real cargo reservation and travel delay','track cut holds cargo','inspect hold points to cut','checkpoint retains shipments','repair resumes delivery','rail stocks replace road-pool shop sales','reload preserves terminal goods'],railSales:9,roadPoolSales:0,pageErrors:errors},null,2));
}finally{await browser.close();}
