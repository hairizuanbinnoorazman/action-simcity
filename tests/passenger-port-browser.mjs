import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];
 page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 const initial=await snap();
 const cell=(x,y)=>initial.tiles[y*128+x];
 let portX=-1;
 for(let x=30;x<110;x++){
  const land=[cell(x,62),cell(x+1,62),cell(x,63),cell(x+1,63)];
  if(land.every(t=>t.terrain==='land'&&(t.elevation||0)===(land[0].elevation||0)) && [cell(x+2,62),cell(x+2,63)].some(t=>t.terrain==='water')){portX=x;break;}
 }
 assert.ok(portX>=30,'no accessible level waterfront found');
 await choose('Air & Sea','passengerPort');
 const before=(await snap()).money;
 await place(30,60);assert.match(await page.locator('#toast').innerText(),/adjacent.*river|navigable/i);assert.equal((await snap()).money,before);
 await place(portX,62);let w=await snap();const at=62*128+portX;
 assert.equal(w.tiles[at].building,'passengerPort');assert.equal(w.tiles[at+129].partOf,at+1);
 await page.locator('#tile-x').fill(String(portX));await page.locator('#tile-y').fill('62');await page.locator('#go').click();assert.match(await page.locator('#inspector').innerText(),/Sewer: no demand/);
 await choose('Streets','road');
 for(let x=21;x<=portX+1;x++)await place(x,64);
 for(const[tool,x]of [['power',18],['water',19]]){await choose('Services',tool);await place(x,63);}
 await page.locator('#step').click();await settled(page);w=await snap();assert.equal(w.last.maritime.passengerPorts,1);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#panel-content').innerText(),/Local transit lines running/);assert.match(await page.locator('.metric').filter({hasText:'Passenger seaports ready · live'}).innerText(),/1/);
 await page.locator('[data-panel=venues]').click();assert.match(await page.locator('#panel-content').innerText(),/Active passenger seaports/);assert.match(await page.locator('#panel-content').innerText(),/Immigration ships operate in even-numbered months/);
 const state=await(await page.request.get(BASE_URL+'/api/state')).json();
 assert.ok(state.analysis.passengerGateways.some(g=>g.anchor===at&&g.kind==='passengerPort'&&g.eligible));
 await page.locator('#tile-x').fill(String(portX+1));await page.locator('#tile-y').fill('63');await page.locator('#go').click();assert.match(await page.locator('#inspector').innerText(),/International passenger gateway.*physical access ready/);
 await page.locator('#save').click();await settled(page);
 await choose('Tools','bulldoze');await place(portX+1,63);assert.ok(!(await snap()).tiles[at].building);
 await page.locator('#load').click();await settled(page);assert.equal((await snap()).tiles[at].building,'passengerPort');
 await page.reload();await page.locator('[data-tool=road]').waitFor();assert.equal((await snap()).last.maritime.passengerPorts,1);
 assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',portX,checks:['UI tool','inland rejection without charge','waterfront 2x2 placement','zero sewage demand is labeled accurately','active monthly report','scheduled immigration service explanation','backend gateway eligibility','satellite-cell demolition','checkpoint recovery and reload'],pageErrors:errors},null,2));
}finally{await browser.close();}
