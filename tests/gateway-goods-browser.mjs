import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=89;x++)await place(x,64);
 for(const [group,tool,x,y]of [['Services','power',18,63],['Services','water',19,63],['Direct build','shop',40,63],['Direct build','shop',86,63],['Air & Sea','cargoAirport',45,62],['Air & Sea','cargoPort',88,62]]){await choose(group,tool);await place(x,y);}
 const order=async(tile)=>{await page.locator('[data-panel=strategy]').click();await page.locator('#goods-gateway').selectOption(String(tile));await page.locator('#goods-amount').fill('12');await page.locator('#order-goods').click();await settled(page);};
 await order(62*128+45);await step();let w=await snap();
 assert.equal(w.last.aviation.airCargoImported,12);assert.equal(w.last.aviation.cargoArrivalFlights,4);assert.equal(w.last.aviation.flightsHandled,4);assert.equal(w.last.aviation.airCargoExported,0);
 assert.ok(w.last.goodsLogistics.movements.some(m=>m.from===62*128+45&&m.to===63*128+40));
 await page.locator('[data-panel=venues]').click();assert.match(await page.locator('#panel-content').innerText(),/Air cargo imported \/ arrival flights/);assert.match(await page.locator('#panel-content').innerText(),/12 goods · 4 flights/);
 await order(62*128+88);await step();await step();w=await snap();assert.equal(w.last.maritime.cargoImported,0);await step();w=await snap();
 assert.equal(w.last.maritime.cargoImported,12);assert.equal(w.last.maritime.cargoExported,0);assert.ok(w.last.goodsLogistics.movements.some(m=>m.from===62*128+88&&m.to===63*128+86));
 await page.locator('[data-panel=venues]').click();assert.match(await page.locator('#panel-content').innerText(),/Port cargo imported/);
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',checks:['UI constructs active cargo gateways','airport import creates four arriving flights','airport-to-shop road delivery','sea arrival delay','port-to-shop road delivery','gateway dashboards report imports','no automatic re-export'],pageErrors:errors},null,2));
}finally{await browser.close();}
