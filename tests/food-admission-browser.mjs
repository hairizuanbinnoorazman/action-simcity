import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {BASE_URL,resetServer,settled} from './browser-helpers.mjs';
// Deterministic edge-case fixture generated locally by the native regression:
// CITY_FOOD_ADMISSION_SAVE=/tmp/civic-food-admission-fixture.json go test -run '^TestMonthlyImmigrationReservesReachableFoodBeforeCarsAndSeats$'
const fixture=process.env.CITY_FOOD_ADMISSION_FIXTURE||'/tmp/civic-food-admission-fixture.json';
const browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_PATH||'/home/hairizuan-tw/.cache/ms-playwright/chromium-1228/chrome-linux64/chrome',args:['--no-sandbox']});
try {
 const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));await resetServer(page.request);await page.goto(BASE_URL);await page.locator('[data-tool=road]').waitFor();
 await page.locator('#import').setInputFiles(fixture);await page.waitForFunction(()=>window.citySnapshot().population===4&&Math.abs(window.citySnapshot().food-1000.72)<1e-7);await settled(page);
 const snap=()=>page.evaluate(()=>window.citySnapshot());const step=async()=>{await page.locator('#step').click();await settled(page);};
 await step();let w=await snap();assert.equal(w.population,6);assert.equal(w.last.immigration.settled,2);assert.ok(w.last.foodLogistics.unmet<1e-7);assert.equal(w.last.populationChange.departed,0);assert.equal(w.last.immigration.journeys[0].people,2);assert.equal(w.last.immigration.journeys[0].cars,1);assert.equal(w.last.immigration.roadPasses[64*128],1);assert.equal(w.food,1000);
 await page.locator('[data-panel=guide]').click();assert.match(await page.locator('#panel-content').innerText(),/Reachable food reserved for existing residents/);assert.match(await page.locator('.food-logistics').innerText(),/0\.72/);assert.equal(await page.locator('.food-logistics .alert').count(),0);
 await page.locator('#save').click();await settled(page);const saved=await snap();await step();w=await snap();assert.equal(w.last.immigration.settled,0);assert.ok(w.last.foodLogistics.unmet>0);await page.locator('#load').click();await settled(page);assert.deepEqual(await snap(),saved);await page.reload();await page.locator('[data-tool=road]').waitFor();assert.deepEqual(await snap(),saved);assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'pass',fixture:'native-generated edge-case imported through UI',checks:['existing residents fed before newcomers','only two newcomers admitted against tiny reachable reserve','stranded 1000 food does not expand intake','car booking matches admitted headcount','food hold and fractional meals are readable','no false shortage alert for floating-point residue','exact checkpoint and reload retain food/cohorts'],pageErrors:errors},null,2));
}finally{await browser.close();}
