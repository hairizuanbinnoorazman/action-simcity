import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
import {chromium} from 'playwright';
import assert from 'node:assert/strict';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));await resetServer(page.request);await page.goto(BASE_URL);
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool=${t}]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 for(let x=21;x<=35;x++)await place(x,64);
 for(const [t,x]of [['power',20],['water',21]]){await choose('Services',t);await place(x,63);}
 for(const [t,x]of [['factory',22],['farm',23],['home',24]]){await choose('Direct build',t);await place(x,63);}
 await choose('Rail','rail');for(let x=25;x<=35;x++)await place(x,66);await choose('Rail','stationRail');await place(25,65);await place(35,65);await page.locator('#step').click();await settled(page);await page.locator('[data-show-line]').click();
 await choose('Tools','inspect');await place(25,65);assert.match(await page.locator('#inspector').innerText(),/Passenger service: 1 vehicle ·/);
 await page.locator('#tile-x').fill('30');await page.locator('#tile-y').fill('66');await page.locator('#go').click();
 const box=await page.locator('#map').boundingBox(),clip={x:box.x,y:box.y+box.height/2-9,width:box.width,height:18};
 await page.locator('#pause').click();await settled(page);await page.waitForTimeout(100);const first=await page.screenshot({clip});await page.waitForTimeout(700);const second=await page.screenshot({clip});await page.locator('#pause').click();await settled(page);
 assert.notDeepEqual(first,second,'train must visibly move on the rail-only strip while running');await page.waitForTimeout(100);const stopped=await page.screenshot({clip});await page.waitForTimeout(500);assert.deepEqual(await page.screenshot({clip}),stopped,'train must stop while paused');assert.deepEqual(errors,[]);
 const fleet=page.locator('[data-config=fleet]');await fleet.fill('0');await page.locator('[data-apply-line]').click();await settled(page);await page.locator('#step').click();await settled(page);assert.equal((await page.evaluate(()=>window.citySnapshot())).last.transport.operatingCost,0);assert.match(await page.locator('.metric').filter({hasText:'Local transit lines running'}).innerText(),/0/);await page.screenshot({path:'reports/transport-browser.png'});console.log(JSON.stringify({result:'pass',animation:'rail-only image strip changes within one month while running and stays unchanged while paused',fleetSuspension:'zero running cost',pageErrors:errors}));
}finally{await browser.close();}
