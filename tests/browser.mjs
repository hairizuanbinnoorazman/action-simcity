import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
const executablePath=process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome';
const browser=await chromium.launch({executablePath,headless:true,args:['--no-sandbox']});
try{
 const page=await browser.newPage({viewport:{width:1440,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(group,tool)=>{await page.locator(`[data-group="${group}"]`).click();await page.locator(`[data-tool="${tool}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 await place(21,64);await choose('Services','power');await place(18,63);await choose('Services','water');await place(19,63);await choose('Direct build','farm');await place(20,63);await choose('Direct build','factory');await place(21,63);await choose('Direct build','home');await place(19,65);await place(20,65);await choose('Direct build','shop');await place(18,65);
 for(let i=0;i<7;i++)await page.locator('#step').click();await settled(page);
 const before=await page.evaluate(()=>window.citySnapshot());assert.equal(before.population,40);assert.ok(before.money>0);await page.locator('#save').click();await settled(page);await page.locator('#step').click();await settled(page);await page.locator('#load').click();await settled(page);const after=await page.evaluate(()=>window.citySnapshot());assert.equal(after.month,before.month,'server checkpoint survives later automatic updates');
 await mkdir('reports',{recursive:true});await page.screenshot({path:'reports/browser-desktop.png'});
 await page.locator('[data-panel=help]').click();assert.ok(await page.locator('#panel-content').innerText().then(t=>t.includes('Prototype boundaries')));
 await page.setViewportSize({width:390,height:844});await page.waitForTimeout(150);assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'mobile page should fit horizontally');await page.screenshot({path:'reports/browser-mobile.png',fullPage:true});
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',population:before.population,month:after.month,desktop:'1440x900',mobile:'390x844',pageErrors:errors,notes:'UI construction, growth, save/load with monthly autosave, help, responsive layout.'},null,2));
}finally{await browser.close();}
