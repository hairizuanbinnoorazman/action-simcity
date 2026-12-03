import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=65;x++)await place(x,64);
 for(const[group,tool,x]of [['Services','power',18],['Services','water',19],['Food','farm',21]]){await choose(group,tool);await place(x,63);}
 const before=(await snap()).money;
 await choose('Districts','zoneResidential');assert.equal(await page.locator('#overlay').inputValue(),'zoning');assert.equal(await page.locator('#zone-controls').isVisible(),true);
 for(let x=24;x<=28;x++)await place(x,63);
 await choose('Districts','zoneCommercial');await place(32,63);await choose('Districts','zoneIndustrial');await place(60,63);
 let w=await snap();assert.equal(w.money,before-14);assert.equal(w.population,0);assert.equal(w.tiles[63*128+24].building,null);assert.equal(w.tiles[63*128+60].building,null);
 await step();w=await snap();assert.ok(w.last.zones.started>0);assert.equal(w.last.zones.completed,0);assert.equal(w.tiles[63*128+60].zoneBuild,2);
 await page.locator('#save').click();await settled(page);const saved=await snap();
 await choose('Utilities','cutPipe');await place(40,64);await step();assert.equal((await snap()).tiles[63*128+60].zoneBuild,2);
 await choose('Tools','inspect');await place(60,63);const shortage=await page.locator('#inspector').innerText();assert.match(shortage,/delivered\/needed/);assert.equal(shortage.split('delivered/needed').length-1,1,'inspector must not repeat the full projection failure');
 const held=await snap(),at=63*128+60;assert.equal(held.zoneBlockers[at].tile,at);assert.equal(held.zoneBlockers[at].scope,'parcel');
 await page.locator('[data-panel=guide]').click();const hold=page.locator('.zone-utility-holds .zone-utility-hold').filter({has:page.locator('[data-incident="'+at+'"]')}).first();assert.match(await hold.innerText(),/Projected delivered \/ needed/);assert.match(await page.locator('.zone-utility-holds').innerText(),/not exact pipe\/cable bottlenecks/);
 await choose('Tools','bulldoze');await hold.getByRole('button',{name:'Affected site (60, 63)',exact:true}).click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect');assert.deepEqual(await snap(),held,'diagnostic links must never mutate the city');
 assert.equal(await page.locator('#inspector>b').first().innerText(),'Industrial construction');assert.match(await page.locator('.zone-utility-holds').innerText(),/not current outage counts/);const inside=page.locator('#inspector .zone-utility-hold');await inside.getByRole('button',{name:'Affected site (60, 63)',exact:true}).click();assert.equal(await page.locator('.tool.active').getAttribute('data-tool'),'inspect');
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual((await snap()).zoneBlockers,held.zoneBlockers);
 await page.locator('#load').click();await settled(page);w=await snap();assert.equal(w.month,saved.month);assert.deepEqual(w.zoneBlockers||{},saved.zoneBlockers||{});assert.deepEqual(w.tiles[63*128+60],saved.tiles[63*128+60]);
 await step();await step();w=await snap();assert.equal(w.tiles[63*128+60].building,'factory');assert.equal(w.tiles[63*128+32].building,'shop');assert.equal(w.last.goodsProduction||0,0,'a just-completed factory must not produce retroactively');
 for(let m=0;m<9;m++)await step();w=await snap();assert.ok(w.population>0);assert.ok(w.last.goodsProduction>0);const production=w.last.goodsLogistics.factories[63*128+60];assert.equal(production.capacity,60);assert.equal(production.potential,10);assert.ok(production.staffing.staff>0);assert.ok(Math.abs(production.produced+production.blocked+production.staffing.laborBlocked-production.potential)<1e-7);assert.ok(w.last.transport.served>0);
 await choose('Tools','inspect');await place(24,63);assert.match(await page.locator('#inspector').innerText(),/residential zone · density limit 1/);assert.match(await page.locator('#inspector').innerText(),/Developed at the permitted density limit/);
 await choose('Districts','zoneResidential');await page.locator('#zone-brush').selectOption('3');
 await page.locator('#tile-x').fill('33');await page.locator('#tile-y').fill('63');await page.locator('#go').click();const mapBox=await page.locator('#map').boundingBox();await page.mouse.move(mapBox.x+mapBox.width/2,mapBox.y+mapBox.height/2);await page.waitForFunction(()=>document.querySelector('#tool-info').textContent.includes('Brush:'));
 assert.match(await page.locator('#tool-info').innerText(),/3 without frontage/);await place(33,63);assert.match(await page.locator('#toast').innerText(),/Zoned 5 tiles.*4 skipped; example:.*3 zoned parcel/s);
 await page.locator('#zone-brush').selectOption('1');await place(70,70);await step();w=await snap();assert.equal(w.tiles[70*128+70].building,null);assert.equal(w.tiles[70*128+70].zoneBuild||0,0);
 await choose('Tools','inspect');await place(70,70);assert.match(await page.locator('#inspector').innerText(),/No local road frontage/);
 await choose('Districts','zoneIndustrial');await page.locator('#zone-density').selectOption('3');await page.locator('#zone-brush').selectOption('3');await place(75,75);w=await snap();for(let y=74;y<=76;y++)for(let x=74;x<=76;x++){assert.equal(w.tiles[y*128+x].zone,'industrial');assert.equal(w.tiles[y*128+x].density,3);}
 await choose('Districts','dezone');await page.locator('#zone-brush').selectOption('1');await place(24,63);w=await snap();assert.equal(w.tiles[63*128+24].zone,undefined);assert.equal(w.tiles[63*128+24].building,'home');const pop=w.tiles[63*128+24].pop;
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.equal((await snap()).tiles[63*128+24].pop,pop);
 assert.deepEqual(errors,[]);await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/zoning-browser.png'});
 console.log(JSON.stringify({result:'pass',population:w.population,checks:['RCI painting does not create immediate buildings/jobs/residents','private construction delay','structured utility holds and safe overview/inspector affected-site links','checkpoint retains commitments','new factories operate next month','zoned town grows population and employment','parcel inspection explains limits and missing access','density and 3x3 brush','dezoning retains occupied buildings','reload preserves zoning'],pageErrors:errors},null,2));
}finally{await browser.close();}
