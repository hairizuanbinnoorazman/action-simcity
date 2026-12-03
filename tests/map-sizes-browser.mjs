import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir,readFile} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),other=await browser.newPage(),errors=[];
 for(const p of [page,other]){p.on('pageerror',e=>errors.push(e.message));p.on('dialog',d=>d.accept());}
 await resetServer(page.request);await page.goto(BASE_URL);await other.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const size=async n=>{await page.locator('#new-map-size').selectOption(String(n));await page.locator('#new-city').click();await settled(page);await page.waitForFunction(n=>window.citySnapshot().size===n,n);await other.waitForFunction(n=>window.citySnapshot().size===n,n);};
 await page.locator('#new-map-size').selectOption('256');assert.equal((await snap()).size,128,'selection alone must not reset city');await size(256);
 await choose('Utilities','power');assert.equal(await page.locator('[data-tool=water]').count(),1);
 assert.equal((await snap()).tiles.length,65536);assert.equal(await page.locator('#tile-x').getAttribute('max'),'255');assert.match(await page.locator('#map-summary').innerText(),/65,536/);assert.equal(await other.locator('#tile-y').getAttribute('max'),'255');
 await page.locator('#tile-x').fill('255');await page.locator('#tile-y').fill('255');await page.locator('#go').click();
 await page.waitForFunction(()=>{const v=window.cityViewSnapshot();return v?.right<=256.001&&v.bottom<=256.001&&v.left>200;});
 assert.ok((await page.locator('#minimap').boundingBox()).width>=180);
 await page.locator('#tile-x').fill('256');await page.locator('#go').click();assert.match(await page.locator('#toast').innerText(),/0 to 255/);
 await page.locator('#tile-x').fill('0');await page.locator('#tile-y').fill('0');await page.locator('#go').click();
 await page.waitForFunction(()=>{const v=window.cityViewSnapshot();return v?.left>=-.001&&v.top>=-.001&&v.left<1;});
 // Physically connect the starting food reserve before an unstaffed remote farm can harvest.
 await choose('Streets','road');for(let x=21;x<=255;x++)await place(x,128);for(let y=129;y<=244;y++)await place(255,y);
 await choose('Streets','road');for(let x=236;x<=255;x++)await place(x,244);
 for(const[g,t,x]of [['Services','power',237],['Services','water',238],['Food','farm',239],['Direct build','factory',240],['Direct build','home',241],['Direct build','shop',242]]){await choose(g,t);await place(x,243);}
 for(let n=0;n<3;n++)await step();let w=await snap();assert.equal(w.population,12);assert.equal(w.last.goodsLogistics.movements[0].from,243*256+240);
 await choose('Districts','zoneResidential');await place(247,243);for(let n=0;n<4;n++)await step();w=await snap();assert.equal(w.tiles[243*256+247].building,'home');assert.ok(w.tiles[243*256+247].pop>0);assert.ok(w.last.transport.served>0);
 await choose('Rail','rail');for(let x=246;x<=253;x++)await place(x,242);await choose('Rail','stationRail');await place(246,243);await place(253,243);
 await choose('Tools','inspect');await place(241,243);await page.locator('#compare-commute').click();await page.locator('.commute-preview .ledger').first().waitFor();const ride=page.locator('.commute-preview .ledger').filter({hasText:'Best itinerary requiring a ride'});assert.equal(await ride.count(),1);await ride.locator('button').click();
 await page.locator('#go').click();await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/map-size-256.png'});
 await page.locator('#save').click();await settled(page);const saved=await snap();await size(128);assert.equal(await page.locator('#coordinate-range').innerText(),'(0–127)');
 await page.locator('#load').click();await settled(page);await page.waitForFunction(()=>window.citySnapshot().size===256);assert.deepEqual((await snap()).tiles,saved.tiles);assert.equal(await page.locator('#coordinate-range').innerText(),'(0–255)');
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.equal((await snap()).size,256);assert.equal(await page.locator('#new-map-size').inputValue(),'256');assert.deepEqual((await snap()).tiles,saved.tiles);
 const downloadPromise=page.waitForEvent('download');await page.locator('#export').click();const download=await downloadPromise;const exported='reports/map-size-256-export.json';await download.saveAs(exported);const data=JSON.parse(await readFile(exported,'utf8'));assert.equal(data.size,256);
 await size(128);await page.locator('#import').setInputFiles(exported);await settled(page);await page.waitForFunction(()=>window.citySnapshot().size===256);assert.deepEqual((await snap()).tiles,saved.tiles);
 await other.waitForFunction(()=>window.citySnapshot().size===256);await other.waitForFunction(n=>window.citySnapshot().population===n,saved.population);
 await page.setViewportSize({width:390,height:844});await page.screenshot({path:'reports/map-size-mobile.png'});assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'mobile header must fit');assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',population:saved.population,checks:['explicit map selection leaves live city intact until New','256-square world and dynamic coordinate/camera metadata','two browser views follow map-size changes','deep-grid utilities, sourced goods and arrivals','zoned housing develops and fills beyond old bounds','deep rail and ride-required commute preview','cross-size checkpoint recovery and page reload','256 export/import through UI','viewport stays within map edges at normal zoom','larger minimap and utility-source discovery','mobile layout'],pageErrors:errors},null,2));
}finally{await browser.close();}
