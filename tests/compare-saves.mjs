// Compare complete exported city states, preserving array order and tolerating
// only small floating-point accumulation differences (not rounded game values).
import {readFile} from 'node:fs/promises';
const [beforePath,afterPath]=process.argv.slice(2);
if(!beforePath||!afterPath)throw Error('Usage: node tests/compare-saves.mjs before.json after.json');
const [before,after]=await Promise.all([beforePath,afterPath].map(async path=>JSON.parse(await readFile(path,'utf8'))));
let numericFields=0,differenceCount=0;const differences=[];
const mismatch=(path,a,b)=>{differenceCount++;if(differences.length<20)differences.push({path,before:a,after:b});};
function compare(a,b,path='$'){
 if(typeof a==='number'&&typeof b==='number'){
  numericFields++;
  if(Math.abs(a-b)>1e-7)mismatch(path,a,b);
 }else if(a===null||b===null||typeof a!=='object'||typeof b!=='object'){
  if(a!==b)mismatch(path,a,b);
 }else if(Array.isArray(a)||Array.isArray(b)){
  if(!Array.isArray(a)||!Array.isArray(b)){mismatch(path,'array type',Array.isArray(b));return;}
  if(a.length!==b.length)mismatch(path+'.length',a.length,b.length);
  for(let i=0;i<Math.min(a.length,b.length);i++)compare(a[i],b[i],`${path}[${i}]`);
 }else{
  const aKeys=Object.keys(a).sort(),bKeys=Object.keys(b).sort();
  if(JSON.stringify(aKeys)!==JSON.stringify(bKeys))mismatch(path+'.keys',aKeys,bKeys);
  for(const key of aKeys)if(Object.hasOwn(b,key))compare(a[key],b[key],path+'.'+key);
 }
}
compare(before,after);
console.log(JSON.stringify({result:differenceCount?'different':'match',numericFields,differenceCount,differences},null,2));
process.exitCode=differenceCount?1:0;
