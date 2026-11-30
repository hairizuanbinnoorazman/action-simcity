import assert from 'node:assert/strict';
export const BASE_URL=process.env.CITY_BASE_URL||'http://127.0.0.1:8080';
export async function resetServer(request){if(!process.env.CITY_BASE_URL)throw Error("Set CITY_BASE_URL to an isolated QA server; this check resets its city.");const state=await(await request.get(BASE_URL+'/api/state')).json();const response=await request.post(BASE_URL+'/api/command',{data:{type:'reset',requestId:'qa-reset-'+Date.now()+'-'+Math.random(),expectedRevision:state.runtime.revision}});assert.ok(response.ok());assert.equal((await response.json()).ok,true);}
export async function settled(page){await page.waitForFunction(()=>document.body.dataset.serverBusy==='false');}
