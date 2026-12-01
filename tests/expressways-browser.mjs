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
 const snapshot=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=24;x++)await place(x,64);
 for(let x=34;x<=38;x++)await place(x,64);
 for(const [g,t,x]of [['Services','power',18],['Services','water',19],['Direct build','home',23],['Direct build','factory',35],['Direct build','shop',36]]){await choose(g,t);await place(x,63);}
 for(const t of ['cable','pipe','sewer']){await choose('Utilities',t);for(let x=18;x<=38;x++)await place(x,64);}
 await choose('Streets','highway');for(let x=24;x<=34;x++)await place(x,60);for(let y=61;y<=63;y++){await place(24,y);await place(34,y);}
 await step();assert.equal((await snapshot()).population,0,'merely touching highway must not provide access to remote jobs');
 assert.match(await page.locator('#panel-content').innerText(),/have no direct entrance/);await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/expressways-blocked.png'});
 await choose('Streets','ramp');await place(24,63);await step();assert.equal((await snapshot()).population,0,'destination still requires ramp');
 await place(34,63);for(let i=0;i<4;i++)await step();let w=await snapshot();assert.ok(w.population>0);assert.ok(w.last.transport.car>0);
 await choose('Tools','inspect');await place(34,63);assert.match(await page.locator('#inspector').innerText(),/Expressway access connected/);
 await page.locator('#save').click();await settled(page);await choose('Tools','bulldoze');await place(34,63);await step();assert.equal((await snapshot()).last.transport.served,0);
 await page.locator('#load').click();await settled(page);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.equal((await snapshot()).tiles[63*128+34].road,'ramp');await step();assert.ok((await snapshot()).last.transport.car>0);
 await choose('Streets','ramp');await place(30,55);await choose('Tools','inspect');await place(30,55);assert.match(await page.locator('#inspector').innerText(),/both a local street and an expressway/);
 await page.locator('#tile-x').fill('29');await page.locator('#tile-y').fill('62');await page.locator('#go').click();await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/expressways-browser.png'});assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',checks:['no access from highway/street touch','ramps required at both ends','remote housing growth and car commutes','connected ramp inspector','demolition removes access','checkpoint/reload restores access'],population:w.population,carWorkers:w.last.transport.car,pageErrors:errors},null,2));
}finally{await browser.close();}
