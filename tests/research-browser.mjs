import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];
 page.on('pageerror',e=>errors.push(e.message));
 await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 const choose=async(g,t)=>{await page.locator(`[data-group="${g}"]`).click();await page.locator(`[data-tool="${t}"]`).click();};
 const place=async(x,y)=>{await page.locator('#tile-x').fill(String(x));await page.locator('#tile-y').fill(String(y));await page.locator('#place').click();await settled(page);};
 const step=async()=>{await page.locator('#step').click();await settled(page);};
 const snap=()=>page.evaluate(()=>window.citySnapshot());
 for(let x=21;x<=36;x++)await place(x,64);
 for(const[g,t,x]of [['Services','power',18],['Services','water',19],['Food','farm',20],['Direct build','factory',21],['Services','lab',33]]){await choose(g,t);await place(x,63);}
 for(const t of ['cable','pipe','sewer']){await choose('Utilities',t);for(let x=18;x<=36;x++)await place(x,64);}
 await page.locator('[data-panel=strategy]').click();await page.locator('#funding').focus();await page.locator('#funding').press('End');await settled(page);
 await step();let w=await snap();assert.equal(w.last.researchActivity.population,0);assert.equal(w.research,0);assert.equal(w.last.researchActivity.spent,0);
 const lab=63*128+33;
 await choose('Tools','inspect');await place(33,63);assert.match(await page.locator('#inspector').innerText(),/Allocated research staff share at month start: 0 \/ 12/);
 await choose('Direct build','home');for(let x=22;x<=25;x++)await place(x,63);
 await step();w=await snap();assert.equal(w.last.researchActivity.population,0);assert.equal(w.research,0,'new arrivals must wait until next month to research');
 for(let n=0;n<5&&!(w.research>0);n++){await step();w=await snap();}
 assert.ok(w.research>0);assert.ok(w.last.researchActivity.labs[lab].staff>0);assert.ok(w.last.researchActivity.spent>0);
 await choose('Tools','bulldoze');await place(29,64);const before=w.research;
 await step();w=await snap();assert.equal(w.research,before);assert.equal(w.last.researchActivity.spent,0);assert.equal(w.last.researchActivity.capacity,0);
 const state=await(await page.request.get(BASE_URL+'/api/state')).json();assert.equal(state.analysis.status[lab].active,true,'staff cut must retain lab frontage and services');
 await choose('Tools','inspect');await place(33,63);assert.match(await page.locator('#inspector').innerText(),/No reachable research workers/);assert.match(await page.locator('#inspector').innerText(),/Local road frontage: connected/);assert.match(await page.locator('#inspector').innerText(),/Services ready for research; worker access is separate/);
 await page.locator('[data-panel=strategy]').click();assert.match(await page.locator('#panel-content').innerText(),/No staffed, serviced laboratory capacity/);assert.match(await page.locator('#panel-content').innerText(),/spent \$0 \/ \$500/);
 await choose('Streets','road');await place(29,64);await step();w=await snap();assert.ok(w.research>before);assert.ok(w.last.researchActivity.spent>0);
 await page.locator('#save').click();await settled(page);const saved=await snap();await step();await page.locator('#load').click();await settled(page);
 assert.deepEqual(await snap(),saved);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual(await snap(),saved);
 // Protect the town before the longer discovery run.
 await choose('Services','fire');await place(26,63);
 w=await snap();for(let n=0;n<35&&!w.tech;n++){await step();w=await snap();}
 assert.equal(w.tech,true,'staffed funded laboratories must complete discovery');assert.equal(w.research,100);
 assert.ok(w.last.researchActivity.spent>0&&w.last.researchActivity.spent<=500);
 const completedSpend=w.last.researchActivity.spent;
 await page.locator('[data-panel=strategy]').click();assert.match(await page.locator('#panel-content').innerText(),/Unlocked/);assert.equal(await page.locator('#funding').isDisabled(),true);
 const unlocked=await(await page.request.get(BASE_URL+'/api/state')).json();assert.equal(unlocked.analysis.factories[63*128+21].nominal,14,'discovery must unlock advanced factory output');
 await step();w=await snap();assert.equal(w.research,100);assert.equal(w.last.researchActivity.spent,0);
 assert.deepEqual(errors,[]);console.log(JSON.stringify({result:'pass',checks:['zero-worker labs do not research or charge','new arrivals wait until next month','resident workers produce progress','worker-road cut preserves services but stops progress and charges','dated inspector and Strategy diagnostics','road recovery resumes research','exact checkpoint and reload state','actual discovery unlocks advanced factory output','research charges stop after completion'],pageErrors:errors},null,2));
}finally{await browser.close();}
