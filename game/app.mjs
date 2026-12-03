// The Go server is authoritative. This module only sends commands and renders snapshots.
async function readAPI(path) {
  const response = await fetch(path, { cache: 'no-store' });
  if (!response.ok) throw Error('Go backend unavailable (' + response.status + ').');
  return response.json();
}
let catalog, initial;
try {
  [catalog, initial] = await Promise.all([readAPI('/api/catalog'), readAPI('/api/state')]);
} catch (error) {
  document.body.textContent = 'Start the Go backend with go run . and open its URL. ' + error.message;
  throw error;
}

const escHtml = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const TOOLS = catalog.tools;
let SIZE = initial.world.size;
const GROUPS = Object.fromEntries((catalog.groupOrder || Object.keys(catalog.groups)).map(k => [k, catalog.groups[k]]));
const GROUP_LABELS = { Districts:'Zoning', 'Direct build':'Direct build (legacy)', Rail: 'Rail & Bus', 'Air & Sea': 'Air, Sea & Space' };
const DEFAULT_LAND = Object.freeze({ terrain: 'land' });
const DEFAULT_WATER = Object.freeze({ terrain: 'water', elevation: -1 });
function defaultTileAt(size, x, y) {
  const s = size / 128;
  const wave = Math.sin(y / 12) * 5;
  return (x > 94 * s + wave && x < 102 * s + wave) ? DEFAULT_WATER : DEFAULT_LAND;
}
function hydrateWorld(w) {
  if (!Array.isArray(w.tiles) || w.tiles.length === 0) {
    const entries = Object.entries(w.sparseTiles || {});
    const map = new Map();
    for (let k = 0; k < entries.length; k++) {
      map.set(Number(entries[k][0]), entries[k][1]);
    }
    w._sparse = map;
  } else {
    w._sparse = null;
  }
  return w;
}
function tileAt(w, i) {
  if (i < 0 || i >= w.size * w.size) return null;
  if (w._sparse) {
    const t = w._sparse.get(i);
    if (t !== undefined) return t;
    return defaultTileAt(w.size, i % w.size, Math.floor(i / w.size));
  }
  return w.tiles[i];
}
const at = (w, x, y) => (x >= 0 && y >= 0 && x < w.size && y < w.size ? tileAt(w, y * w.size + x) : null);
function eachActiveTile(w, fn) {
  if (w._sparse) {
    for (const [i, t] of w._sparse) fn(t, i);
  } else if (w.tiles) {
    for (let i = 0; i < w.tiles.length; i++) fn(w.tiles[i], i);
  }
}
function someActiveTile(w, pred) {
  if (w._sparse) {
    for (const [i, t] of w._sparse) if (pred(t, i)) return true;
    return false;
  }
  return Boolean(w.tiles && w.tiles.some(pred));
}
function filterActiveTiles(w, pred) {
  const out = [];
  eachActiveTile(w, (t, i) => { if (pred(t, i)) out.push({ t, i }); });
  return out;
}
const footprintOf = kind => {
  const fp = TOOLS[kind]?.footprint;
  return fp && fp.length === 2 ? [Math.max(1,fp[0]),Math.max(1,fp[1])] : [1, 1];
};
const anchorOf = (w, i) => {
  const t = tileAt(w, i);
  return t && t.partOf > 0 ? t.partOf - 1 : i;
};
const tileElevation = t => (t.terrain === 'water' && !t.elevation ? -1 : t.elevation || 0);
function utilityLevel(t, field) {
  return ((t.u || 0) >> ({ cable: 0, pipe: 2, sewer: 4 }[field])) & 3;
}
function roadLabelAt(a, i) {
  if (a.roadLabels?.length) return a.roadLabels[i];
  const v = a._sparseRoadLabels?.get(i);
  return v === undefined ? -1 : v;
}
function hydrate(a) {
  a.status = new Map(Object.entries(a.status || {}).map(([k, v]) => [Number(k), v]));
  a.utilities.services = new Map(Object.entries(a.utilities.services || {}).map(([k, v]) => [Number(k), v]));
  for (const f of ['cable', 'pipe', 'sewer']) {
    a.utilities.networkUsage[f] = new Map(Object.entries(a.utilities.networkUsage[f] || {}).map(([k, v]) => [Number(k), v]));
  }
  if (a.pollution) {
    a.pollution.tiles = new Map(Object.entries(a.pollution.tiles || {}).map(([k, v]) => [Number(k), v]));
  }
  a._sparseRoadLabels = a.sparseRoadLabels ? new Map(Object.entries(a.sparseRoadLabels).map(([k, v]) => [Number(k), v])) : null;
  return a;
}

const $ = id => document.getElementById(id);
const canvas = $('map'), ctx = canvas.getContext('2d'), mini = $('minimap'), mc = mini.getContext('2d');
const MAX_OVERVIEW_PX = 512;
const overviewDim = (size = SIZE) => Math.min(size, MAX_OVERVIEW_PX);
const miniCache = document.createElement('canvas');
miniCache.width = 150;
miniCache.height = 150;
const mcc = miniCache.getContext('2d');
const overviewCache = document.createElement('canvas');
overviewCache.width = overviewDim(SIZE);
overviewCache.height = overviewDim(SIZE);
const occ = overviewCache.getContext('2d');
let overviewKey = '';
const colorU32Cache = new Map();
function colorU32(hex) {
  let v = colorU32Cache.get(hex);
  if (v !== undefined) return v;
  const h = hex.startsWith('#') ? hex.slice(1) : hex;
  const r = parseInt(h.slice(0, 2), 16) || 0;
  const g = parseInt(h.slice(2, 4), 16) || 0;
  const b = parseInt(h.slice(4, 6), 16) || 0;
  v = ((255 << 24) | (b << 16) | (g << 8) | r) >>> 0;
  colorU32Cache.set(hex, v);
  return v;
}
function blendU32(base, overlayHex, alpha) {
  const o = colorU32(overlayHex);
  const inv = 1 - alpha;
  const r = Math.round((base & 255) * inv + (o & 255) * alpha);
  const g = Math.round(((base >> 8) & 255) * inv + ((o >> 8) & 255) * alpha);
  const b = Math.round(((base >> 16) & 255) * inv + ((o >> 16) & 255) * alpha);
  return ((255 << 24) | (b << 16) | (g << 8) | r) >>> 0;
}

let world = hydrateWorld(initial.world);
let analysis = hydrate(initial.analysis);
let runtime = initial.runtime;
let connected = true, pendingCount = 0, commandQueue = Promise.resolve(), syncing = false;
let tool = 'road', group = 'Streets', panel = 'guide', paused = initial.runtime.paused;
let selected = null, hover = null, zoom = 23, camera = { x: 22, y: SIZE/2 }, viewportBounds = null;
let drag = null, lastCell = null, toastTimer, visualClock = 0, previousFrame = 0, focusedLine = null;
let arrivalPreview = null;
let commutePreview = null, previewPendingHome = null, previewRequest = 0, previewRoute = null;
let terrainRadius = 0, terrainTarget = 0, terrainPreviewText = '', previewAbort = null, lastPreviewKey = '';
let userOverlay = 'normal', autoOverlayActive = false, showAllAttention = false, inspectorFlashTimer = null;
let dragStartedNoOp = false, dragBuiltCount = 0;
const draftInputs = new Map();
const fleetPressurePreviews = new Map();
const openDisclosures = new Set();
let draggingRange = false, pendingPanelRender = false;
window.addEventListener('pointerdown', e => { if (e.target?.matches?.('input[type=range]')) draggingRange = true; }, true);
const endRangeDrag = () => { if (draggingRange) { draggingRange = false; if (pendingPanelRender) { pendingPanelRender = false; renderPanel(); } } };
window.addEventListener('pointerup', endRangeDrag, true);
window.addEventListener('pointercancel', endRangeDrag, true);

function connectionStatus() {
  const element = $('connection-status');
  if (element) element.textContent = !connected ? 'SERVER OFFLINE' : pendingCount ? 'UPDATING CITY' : 'SERVER CONNECTED';
  document.body.dataset.serverBusy = pendingCount ? 'true' : 'false';
}

function syncMapDimensions() {
  document.body.dataset.mapSize=String(SIZE);
  const ov = overviewDim(SIZE);
  const miniDim = Math.min(MAX_OVERVIEW_PX, Math.max(150, SIZE));
  mini.width=mini.height=miniCache.width=miniCache.height=miniDim;
  overviewCache.width=overviewCache.height=ov;
  overviewKey='';
  $('coordinate-range').textContent=`(0–${SIZE-1})`;
  $('map-dimensions').textContent=`${SIZE} × ${SIZE}`;
  $('map-summary').textContent=`Temperate region · ${(SIZE*SIZE).toLocaleString()} map cells (${SIZE} × ${SIZE})`;
  $('tile-x').max=$('tile-y').max=String(SIZE-1);
  $('tile-x').value='21';$('tile-y').value=String(SIZE/2);
  const choice=$('new-map-size');
  if(!choice.options.length)choice.innerHTML=(catalog.mapSizes||[catalog.size]).map(s=>`<option value="${s}">${s} × ${s}</option>`).join('');
  choice.value=String(SIZE);
}
function applyState(state) {
  if (runtime.instance && state.runtime.instance !== runtime.instance) {
    location.reload();
    return;
  }
  if (state.runtime.revision < runtime.revision) return;
  const changedMonth = state.world.month !== world.month;
  const changedSize=state.world.size!==world.size;
  world = hydrateWorld(state.world);
  if(changedSize) {
    SIZE=world.size;selected=null;hover=null;drag=null;lastCell=null;focusedLine=null;
    arrivalPreview=null;commutePreview=null;previewRoute=null;draftInputs.clear();
    camera={x:22,y:SIZE/2};syncMapDimensions();
  }
  analysis = hydrate(state.analysis);
  runtime = state.runtime;
  paused = runtime.paused;
  connected = true;
  if (changedMonth) visualClock = world.month;
  $('speed').value = String(runtime.speed);
  syncPlay();
  refresh();
  connectionStatus();
  if (runtime.error) toast(runtime.error);
  else if (changedMonth && someActiveTile(world, t => t.fire > 0)) {
    toast('FIRE: open City care or inspect the burning home.');
  } else if (changedMonth && world.unrestStage === 'riot') {
    toast('CIVIL UNREST: open City care to inspect grievances and restore stability.');
  }
  const loadBtn = $('load');
  if (loadBtn) {
    loadBtn.disabled = !runtime.hasCheckpoint;
    loadBtn.title = runtime.hasCheckpoint ? 'Restore the server checkpoint' : 'Save a server checkpoint first';
  }
}

function sendCommand(type, payload = {}) {
  pendingCount++;
  connectionStatus();
  const id = globalThis.crypto?.randomUUID?.() || Date.now() + '-' + Math.random();
  const task = commandQueue.then(async () => {
    try {
      const response = await fetch('/api/command', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ type, requestId: id, expectedRevision: runtime.revision, ...payload })
      });
      const contentType = response.headers.get('content-type') || '';
      if (!contentType.includes('application/json')) {
        const text = (await response.text()).trim();
        connected = true;
        toast(text || `Server rejected request (${response.status}).`);
        return { ok: false, reason: text || `HTTP ${response.status}` };
      }
      const result = await response.json();
      if (result.state) applyState(result.state);
      if (!result.ok) toast(result.reason || 'Command rejected by the server.');
      connected = true;
      return result;
    } catch (error) {
      connected = false;
      toast('Connection lost. Command outcome is unknown; reconnect and inspect the city before retrying.');
      return { ok: false, reason: error.message };
    } finally {
      pendingCount--;
      connectionStatus();
    }
  });
  commandQueue = task.then(() => {}, () => {});
  return task;
}

async function syncState() {
  if (syncing || pendingCount) return;
  syncing = true;
  try {
    const response = await fetch('/api/state?since=' + runtime.revision + '&instance=' + encodeURIComponent(runtime.instance || ''), { cache: 'no-store' });
    if (response.status !== 204) {
      if (!response.ok) throw Error('Server unavailable');
      applyState(await response.json());
    }
    connected = true;
  } catch {
    connected = false;
  } finally {
    syncing = false;
    connectionStatus();
  }
}

const icons = {
  zoneResidential:'R',zoneCommercial:'C',zoneIndustrial:'I',dezone:'×',
  sharedPath: '♧', road: '═', avenue: '♧', busLane: 'B', highway: '≋', ramp: '↔',
  rail: '╫', metro: 'M', lrt: 'L', tram: 'T',
  busStop: 'B', busDepot: 'D', freightTerminal: '▧',
  home: '⌂', shop: '▤', factory: '▥', farm: '≡', foodStore:'▧',
  power: 'ϟ', water: '◉', clinic: '+', park: '♣', lab: '⚗',
  stationRail: 'R', stationMetro: 'M', stationLrt: 'L', stationTram: 'T',
  cable: 'ϟ', pipe: '≈', sewer: '≋', cutCable: '×', cutPipe: '×', cutSewer: '×',
  solar: '☀', battery: '▣', well: '◉', tank: '▥', sewage: '≋',
  school: 'S', police: 'P', fire: 'F',
  hotel: 'H', mall: 'M', expo: 'E', concert: '♫', landmark: '★',
  ferryTerminal: '⚓', passengerPort: '🚢', marina: '⛵', cargoPort: '⛴',
  airport: '✈', cargoAirport: '✈', privateJet: '✦',
  spaceCampus: '◎', launchComplex: '▲', recoveryPad: '▼',
  raise: '▲', lower: '▼', flatten: '▬', smooth: '∿', canal: '≈', trees: '♣', plaza: '▫', clearLandscape: '×',
  inspect: '⌕', bulldoze: '×'
};

const lineColors = {
  rail: '#e8b56a', metro: '#b09ef3', lrt: '#71c5ed', tram: '#ed91b7',
  bus: '#f0a96b', brt: '#ff9642', ferry: '#62b9e3'
};

function toast(text) {
  $('toast').textContent = text;
  $('toast').classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $('toast').classList.remove('show'), 3800);
}

function isTerrainTool(t) {
  return TOOLS[t]?.kind === 'terrain' || TOOLS[t]?.kind === 'landscape';
}

function renderTerrainControls() {
  const el = $('terrain-controls');
  if (!el) return;
  if (!isTerrainTool(tool)) {
    el.hidden = true;
    return;
  }
  el.hidden = false;
  el.innerHTML = `<label>Brush size <select id="brush-radius"><option value="0" ${terrainRadius === 0 ? 'selected' : ''}>1×1</option><option value="1" ${terrainRadius === 1 ? 'selected' : ''}>3×3</option><option value="2" ${terrainRadius === 2 ? 'selected' : ''}>5×5</option></select></label>` +
    (tool === 'flatten' ? `<label>Target height <input id="flatten-target" type="number" min="0" max="6" value="${terrainTarget}"></label>` : '') +
    `<div id="terrain-preview" class="terrain-preview">${terrainPreviewText || 'Hover a tile to preview earthworks cost and conflicts.'}</div>`;
  $('brush-radius').onchange = e => { terrainRadius = Number(e.target.value); lastPreviewKey = ''; };
  if ($('flatten-target')) $('flatten-target').onchange = e => { terrainTarget = Math.max(0, Math.min(6, Number(e.target.value) || 0)); lastPreviewKey = ''; };
}

async function fetchTerrainPreview(x, y) {
  if (!isTerrainTool(tool) || !at(world, x, y)) return;
  const key = `${tool}:${x}:${y}:${terrainRadius}:${terrainTarget}:${runtime.revision}`;
  if (key === lastPreviewKey) return;
  lastPreviewKey = key;
  try {
    if (previewAbort) previewAbort.abort();
    previewAbort = new AbortController();
    const res = await fetch(`/api/terrain-preview?x=${x}&y=${y}&radius=${terrainRadius}&tool=${encodeURIComponent(tool)}&target=${terrainTarget}`, { signal: previewAbort.signal, cache: 'no-store' });
    if (!res.ok) return;
    const p = await res.json();
    terrainPreviewText = escHtml((p.ok ? '✓ ' : '! ') + p.reason) + (p.warnings?.length ? '<br>' + p.warnings.map(escHtml).join(' · ') : '');
    const box = $('terrain-preview');
    if (box) box.innerHTML = terrainPreviewText;
  } catch {}
}

function clearToast() {
  clearTimeout(toastTimer);
  $('toast')?.classList.remove('show');
}

function focusInspector(scroll = true) {
  renderInspector();
  if (!scroll) return;
  const box = $('inspector-box');
  if (box) {
    const summary=$('inspector').querySelector('.store-summary');
    (summary || box).scrollIntoView({ behavior: 'smooth', block: summary?'center':'nearest' });
    box.classList.add('flash');
    clearTimeout(inspectorFlashTimer);
    inspectorFlashTimer = setTimeout(() => box.classList.remove('flash'), 900);
  }
}

function isLocalFront(r) {
  return r === 'road' || r === 'avenue' || r === 'busLane';
}

function adjacentCoords(x, y) {
  const out = [];
  if (x > 0) out.push([x - 1, y]);
  if (x < SIZE - 1) out.push([x + 1, y]);
  if (y > 0) out.push([x, y - 1]);
  if (y < SIZE - 1) out.push([x, y + 1]);
  return out;
}

const isLevelCrossing = t => t?.terrain === 'land' && isLocalFront(t.road) && ['rail', 'lrt'].includes(t.track);

function maxSlopeClient(x, y) {
  const t = at(world, x, y);
  if (!t) return 0;
  const e = tileElevation(t);
  let m = 0;
  for (const [nx, ny] of adjacentCoords(x, y)) {
    const nb = at(world, nx, ny);
    if (!nb || nb.terrain === 'water') continue;
    m = Math.max(m, Math.abs(tileElevation(nb) - e));
  }
  return m;
}

function previewPlacement(x, y, kind) {
  const def = TOOLS[kind];
  if (!def || kind === 'inspect' || kind === 'bulldoze' || isTerrainTool(kind)) return null;
  const [fw, fh] = footprintOf(kind);
  const blockedCells = [];
  let reason = '';
  let tip = '';
  if (def.kind==='zone'||def.kind==='dezone') {
    const t=at(world,x,y);if(!t)return null;
    if(def.kind==='dezone') return {ok:Boolean(t.zone)&&!t.abandoned,reason:t.abandoned?'Restore or clear the abandoned building before removing zoning':t.zone?'':'No zoning here',blockedCells:[],fw:1,fh:1};
    const expected={residential:'home',commercial:'shop',industrial:'factory'}[def.field];
    const density=Number($('zone-density').value);
    if(t.zone===def.field&&t.density===density)return {ok:false,noOp:true,reason:'Already zoned at this density limit',blockedCells:[],fw:1,fh:1};
    const reason=t.terrain!=='land'||t.road||t.partOf||t.surface||(t.track&&t.track!=='metro')?'Zone clear dry land':t.building&&t.building!==expected?'Clear the different existing land use first':(t.level||0)>density?'Existing building exceeds chosen density limit':'';
    const noFront=!adjacentCoords(x,y).some(([nx,ny])=>isLocalFront(at(world,nx,ny)?.road));
    return {ok:!reason,reason,noFront,tip:noFront?'No local road frontage: parcel stays vacant until connected':'Permits future private development; creates no immediate jobs or residents',blockedCells:reason?[[x,y]]:[],fw:1,fh:1};
  }
  if (def.kind === 'utility' || def.kind === 'erase') {
    const t = at(world, x, y);
    if (!t) return null;
    const targetLevel = def.kind === 'erase' ? 0 : 2;
    if (utilityLevel(t, def.field) === targetLevel) {
      return { ok: false, noOp: true, reason: 'Already at this utility level', blockedCells: [[x, y]], fw: 1, fh: 1 };
    }
    return { ok: true, reason: '', blockedCells: [], fw: 1, fh: 1 };
  }
  if (def.kind === 'road') {
    const t = at(world, x, y);
    if (!t) return null;
    if (t.building || t.partOf) return { ok: false, reason: 'Clear building first', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (t.road === kind) return { ok: false, noOp: true, reason: 'Already built', blockedCells: [], fw: 1, fh: 1 };
    if (kind === 'sharedPath' && ((t.road && t.road !== 'sharedPath') || (t.track && t.track !== 'metro'))) return {ok:false,reason:'Clear the existing road or surface track before laying a shared path',blockedCells:[[x,y]],fw:1,fh:1};
    if (['rail', 'lrt'].includes(t.track) && (['highway', 'ramp'].includes(kind) || t.terrain === 'water')) return { ok: false, reason: 'Surface crossing needs a local road on dry land', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (t.track === 'tram' && ['highway', 'ramp'].includes(kind)) return { ok: false, reason: 'Expressways cannot hold tram tracks', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (t.terrain !== 'water' && maxSlopeClient(x, y) > 1) return { ok: false, reason: 'Slope too steep (>1 level)', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (kind === 'ramp' && isLocalFront(t.road)) tip = 'Ramp replaces local frontage; underground utilities are retained';
    if (['rail', 'lrt'].includes(t.track) && !t.road) tip = 'Level crossing: +$50 works, +$0.40/month; road/rail waits apply';
    if (t.terrain === 'water') tip = 'Builds bridge over waterway';
    return { ok: true, reason: '', tip, blockedCells: [], fw: 1, fh: 1 };
  }
  if (def.kind === 'track') {
    const t = at(world, x, y);
    if (!t) return null;
    if (t.track === kind) return { ok: false, noOp: true, reason: 'Track already here', blockedCells: [], fw: 1, fh: 1 };
    if (t.track) return { ok: false, reason: 'Another track occupies tile', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (kind === 'tram' && !isLocalFront(t.road)) return { ok: false, reason: 'Needs local road, bike avenue or bus lane', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (kind !== 'metro' && kind !== 'tram' && (t.building || t.partOf)) return { ok: false, reason: 'Clear the building for surface rail', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (['rail', 'lrt'].includes(kind) && t.road && (!isLocalFront(t.road) || t.terrain === 'water')) return {ok:false, reason:'Surface crossing needs a local road on dry land', blockedCells:[[x,y]], fw:1, fh:1};
    if (['rail', 'lrt'].includes(kind) && isLocalFront(t.road)) tip = 'Level crossing: +$50 works, +$0.40/month; road/rail waits apply';
    if (kind !== 'metro' && t.terrain !== 'water' && maxSlopeClient(x, y) > 1) return { ok: false, reason: 'Slope too steep (>1 level)', blockedCells: [[x, y]], fw: 1, fh: 1 };
    if (t.terrain === 'water' && kind !== 'metro') tip = 'Builds bridge over waterway';
    return { ok: true, reason: '', tip, blockedCells: [], fw: 1, fh: 1 };
  }
  // Building (1x1 or 2x2)
  if (x + fw > SIZE || y + fh > SIZE) {
    return { ok: false, reason: 'Extends beyond map edge', blockedCells: [[x, y]], fw, fh };
  }
  const baseTile = at(world, x, y);
  const baseElev = baseTile ? tileElevation(baseTile) : 0;
  let hasLocalRoad = false, hasHighway = false, hasWater = false, hasTrack = false;
  for (let dy = 0; dy < fh; dy++) {
    for (let dx = 0; dx < fw; dx++) {
      const cx = x + dx, cy = y + dy;
      const ct = at(world, cx, cy);
      if (!ct) { blockedCells.push([cx, cy]); continue; }
      let cellBad = false;
      if (ct.terrain === 'water') {
        cellBad = true;
        if (!reason) reason = 'Requires dry land';
      } else if (ct.road || ct.building || ct.partOf || (ct.track && ct.track !== 'metro')) {
        cellBad = true;
        if (!reason) reason = kind==='busStop'&&ct.road?'Place a Bus/BRT stop on clear land beside a local road':['rail','metro','lrt','tram'].includes(def.mode)&&!ct.building&&!ct.partOf?`Place ${def.name} on clear land beside a local road and matching track; metro may run underneath the station`:'Tile is occupied';
      } else if (tileElevation(ct) !== baseElev) {
        cellBad = true;
        if (!reason) reason = 'Uneven terrain — flatten footprint first';
      } else if (maxSlopeClient(cx, cy) > 1) {
        cellBad = true;
        if (!reason) reason = 'Slope too steep (>1 level)';
      }
      if (cellBad) blockedCells.push([cx, cy]);
      if (def.mode && ct.track === def.mode) hasTrack = true;
      for (const [nx, ny] of adjacentCoords(cx, cy)) {
        if (nx >= x && nx < x + fw && ny >= y && ny < y + fh) continue;
        const nb = at(world, nx, ny);
        if (!nb) continue;
        if (isLocalFront(nb.road)) hasLocalRoad = true;
        else if (['highway', 'ramp'].includes(nb.road)) hasHighway = true;
        if (nb.terrain === 'water') hasWater = true;
        if ((def.mode && nb.track === def.mode) || (kind === 'freightTerminal' && nb.track === 'rail')) hasTrack = true;
      }
    }
  }
  if (!reason && (kind === 'ferryTerminal' || kind === 'marina' || kind === 'cargoPort' || kind === 'passengerPort') && !hasWater) {
    reason = 'Must border navigable river or canal';
    for (let dy = 0; dy < fh; dy++) for (let dx = 0; dx < fw; dx++) blockedCells.push([x + dx, y + dy]);
  }
  if (!reason) {
    if (!hasLocalRoad && hasHighway) tip = 'Warning: Expressways do not allow building frontage';
    else if (!hasLocalRoad) tip = 'Tip: Connect an adjacent local road to operate';
    else if ((kind === 'freightTerminal' || def.mode === 'rail' || def.mode === 'metro' || def.mode === 'lrt' || def.mode === 'tram') && !hasTrack) tip = `Tip: Place beside ${def.mode || 'heavy railway'} track to connect`;
  }
  return { ok: blockedCells.length === 0 && !reason, reason, tip, blockedCells, fw, fh };
}

function updateToolInfo() {
  $('place').textContent = tool === 'inspect' ? 'Inspect here' : tool === 'bulldoze' ? 'Remove here' : 'Build here';
  const [fw, fh] = footprintOf(tool);
  const fpLabel = fw > 1 || fh > 1 ? ` · ${fw}×${fh}` : '';
  let statusHtml = '';
  if (hover && at(world, hover.x, hover.y) && !isTerrainTool(tool) && tool !== 'inspect' && tool !== 'bulldoze') {
    const pv = previewPlacement(hover.x, hover.y, tool);
    if (pv) {
      if (!pv.ok && !pv.noOp) statusHtml = `<div class="hover-status bad">✕ ${escHtml(pv.reason)}</div>`;
      else if (pv.tip) statusHtml = `<div class="hover-status warn">! ${escHtml(pv.tip)}</div>`;
      else if (pv.ok && (fw > 1 || fh > 1)) statusHtml = `<div class="hover-status ok">✓ ${fw}×${fh} footprint clear at (${hover.x}, ${hover.y})</div>`;
    }
  }
  if(hover&&['zone','dezone'].includes(TOOLS[tool].kind)&&Number($('zone-brush').value)>1) {
    const radius=Math.floor(Number($('zone-brush').value)/2);let eligible=0,skipped=0,noFront=0,outside=0;
    for(let dy=-radius;dy<=radius;dy++)for(let dx=-radius;dx<=radius;dx++){
      const x=hover.x+dx,y=hover.y+dy;if(!at(world,x,y)){outside++;continue;}
      const p=previewPlacement(x,y,tool);if(p?.ok){eligible++;if(p.noFront)noFront++;}else skipped++;
    }
    statusHtml+=`<div class="hover-status ${noFront||skipped?'warn':'ok'}">Brush: ${eligible} eligible · ${skipped} skipped${noFront?' · '+noFront+' without frontage':''}${outside?' · '+outside+' outside map':''}</div>`;
  }
  $('tool-info').innerHTML = `<b>${icons[tool] || '■'} ${escHtml(TOOLS[tool].name)}${fpLabel} ${TOOLS[tool].cost ? '· $' + TOOLS[tool].cost : ''}</b><small>${escHtml(TOOLS[tool].hint)}</small>${statusHtml}`;
}

$('zone-density').onchange=()=>updateToolInfo();
$('zone-brush').onchange=()=>updateToolInfo();

function setTool(t) {
  tool = t;
  if (TOOLS[t].kind==='zone'||TOOLS[t].kind==='dezone') {
    $('overlay').value='zoning';autoOverlayActive=true;renderOverlayLegend();
  } else if (TOOLS[t].field) {
    $('overlay').value = TOOLS[t].field;
    autoOverlayActive = true;
    renderOverlayLegend();
  } else if (TOOLS[t].kind === 'terrain') {
    $('overlay').value = 'elevation';
    autoOverlayActive = true;
    renderOverlayLegend();
  } else if (autoOverlayActive) {
    $('overlay').value = userOverlay;
    autoOverlayActive = false;
    renderOverlayLegend();
  }
  if (!GROUPS[group].includes(t)) {
    group = Object.keys(GROUPS).find(g => GROUPS[g].includes(t));
    renderTools();
  } else {
    renderTools();
  }
  renderTerrainControls();
  $('zone-controls').hidden=!['zone','dezone'].includes(TOOLS[t].kind);
  updateToolInfo();
}

function toolSublabel(t) {
  const def = TOOLS[t];
  if(def.kind==='zone')return 'LAND USE / PRIVATE DEVELOPMENT';
  if(def.kind==='dezone')return 'REMOVE LAND USE / KEEP BUILDING';
  if (def.kind === 'utility') return 'UNDERGROUND / PER TILE';
  if (def.kind === 'erase') return 'REMOVE UTILITY LAYER';
  if (def.kind === 'track') return 'NETWORK / PER TILE';
  if (def.kind === 'road') return t === 'sharedPath' ? 'SHARED PATH / PER TILE' : 'STREET / PER TILE';
  if (def.kind === 'terrain') return 'EARTHWORKS / BRUSH';
  if (def.kind === 'landscape') return 'PUBLIC REALM / SURFACE';
  if (def.mode) return 'TRANSIT / STOP';
  if (t === 'inspect') return 'TILE INFORMATION';
  if (t === 'bulldoze') return 'REMOVE / PER TILE';
  const [fw, fh] = footprintOf(t);
  return fw > 1 || fh > 1 ? `BUILDING · ${fw}×${fh} CELLS` : 'BUILDING / PER TILE';
}

function renderTools() {
  $('categories').innerHTML = Object.keys(GROUPS).map(g => `<button class="${g === group ? 'selected' : ''}" data-group="${escHtml(g)}">${escHtml(GROUP_LABELS[g] || g)}</button>`).join('');
  $('tools').innerHTML = GROUPS[group].map(t => `<button class="tool ${t === tool ? 'active' : ''}" data-tool="${escHtml(t)}" title="${escHtml(TOOLS[t].hint)}"><span class="tool-icon" style="color:${TOOLS[t].color}">${icons[t] || '■'}</span><span><b>${escHtml(TOOLS[t].name)}</b><small>${toolSublabel(t)}</small></span><em>${TOOLS[t].cost ? '$' + TOOLS[t].cost : 'Free'}</em></button>`).join('');
  $('categories').querySelectorAll('button').forEach(b => (b.onclick = () => { group = b.dataset.group; setTool(GROUPS[group][0]); }));
  $('tools').querySelectorAll('button').forEach(b => (b.onclick = () => setTool(b.dataset.tool)));
}

function refresh() {
  renderStats();
  if (draggingRange) pendingPanelRender = true;
  else renderPanel();
  renderInspector();
  drawMini();
}
const fmt = n => Math.round(n).toLocaleString();
const fmtMoney = n => {
  const r = Math.round(n);
  return r < 0 ? '−$' + Math.abs(r).toLocaleString() : '$' + r.toLocaleString();
};
function renderStats() {
  const foodUnmet=world.last.foodLogistics?.unmet||0;
  $('stats').innerHTML = [
    ['TREASURY', fmtMoney(world.money), world.money < 0 ? 'negative' : 'accent', 'Available city funds'],
    ['RESIDENTS', fmt(analysis.population), '', 'Total living residents'],
    ['JOBS · LIVE', fmt(analysis.jobs), '', 'Current operational job positions; employment in City care describes last month'],
    ['FOOD · STORED', fmt(world.food), foodUnmet>1e-7?'negative':'', 'Total food across all origins; stock may be stranded. '+(foodUnmet>1e-7?foodFmt(foodUnmet)+' food unmet in completed month '+world.month:'Household supply is shown in City guide')],
    ['GOODS', fmt(world.goods), '', 'Available goods; excludes reserved train cargo and freight terminal stores']
  ].map(([l, v, c, tip]) => `<div class="stat" title="${escHtml(tip)}"><small>${l}</small><b class="${c}">${v}</b>${l==='FOOD · STORED'&&foodUnmet>1e-7?`<button id="food-shortage" class="food-shortage" aria-label="Inspect ${foodFmt(foodUnmet)} food unmet in completed month ${world.month}">SHORTAGE · M${world.month}</button>`:''}</div>`).join('');
  if($('food-shortage'))$('food-shortage').onclick=()=>{setTool('inspect');document.querySelector('[data-panel="guide"]').click();const section=document.querySelector('.food-logistics'),details=section?.querySelector('[data-disclosure="food-shortages"]');if(details){details.open=true;openDisclosures.add(details.dataset.disclosure);}section?.scrollIntoView({block:'start'});};
  $('date').textContent = `MONTH ${world.month}`;
  const net = Math.round(world.last.income - world.last.expense);
  $('balance').textContent = world.month ? (net === 0 ? '$0 last month' : `${net > 0 ? '+' : '−'}$${Math.abs(net).toLocaleString()} last month`) : 'No completed month';
  $('balance').className = net < 0 ? 'negative' : '';
  $('city-name').textContent = analysis.population ? `${fmt(analysis.population)} people. One shared future.` : 'Your next great city.';
}
function metric(label, value) {
  return `<div class="metric"><span>${label}</span><b>${value}</b></div>`;
}
function barRow(label, value, detail, warnAt = 30, dangerAt = 60) {
  const cls = value >= dangerAt ? 'danger' : value >= warnAt ? 'warn' : '';
  return `<div class="bar-row"><div class="bar-head"><span>${label}</span><b>${detail}</b></div><div class="bar-track"><div class="bar-fill ${cls}" style="width:${Math.min(100, Math.max(0, value))}%"></div></div></div>`;
}
function objectives() {
  const active = t => someActiveTile(world, (c, i) => c.building === t && analysis.status.get(i)?.active);
  const activeOutput = field => [...analysis.status.values()].some(s => s.active && s[field] > 0);
  const essentialServices = ['powerOutput', 'waterOutput', 'sewageOutput'].every(activeOutput);
  const startLabel = roadLabelAt(analysis, (SIZE/2) * SIZE + 20);
  const startRoadCount = startLabel >= 0 && analysis.groups?.[startLabel] ? analysis.groups[startLabel].cells.length : 0;
  return [
    [startRoadCount > 21, 'Extend the starting road', `Drag from the road at (20, ${SIZE/2}).`],
    [essentialServices, 'Connect essential services', 'Use Power plant + Water works (includes treatment), or Well pump + Sewage treatment. Solar needs seasonal backup. City care shows utility supply/demand; upgrade busy conduits with mains.'],
    [active('farm') && active('factory'), 'Grow food and create jobs', 'Place a farm (Food) and let an Industrial zone develop.'],
    [analysis.population >= 24, 'Welcome 24 residents', 'Zone homes, then advance a few months.'],
    [world.last.income >= world.last.expense && world.month > 0, 'Balance the city budget', 'Residents and commerce provide income.'],
    [analysis.lines.some(l=>l.fleet>0&&l.legs?.length>0), 'Run a passenger service', 'Connect two supplied stations/stops and set Fleet above 0. Station readiness alone does not mean vehicles are running.'],
    [world.last.civic?.children > 0 && world.last.civic.enrolled >= world.last.civic.children, 'Give children a school place', 'Fund a supplied school within road reach; advance to enroll.'],
    [world.last.civic?.policeCovered >= analysis.population * 0.75 && analysis.population > 0, 'Provide police coverage', 'Fund and staff police stations; inspect last-month coverage.'],
    [world.last.civic?.fireCovered >= analysis.population * 0.75 && analysis.population > 0, 'Prepare fire protection', 'Fire stations need utilities, road reach and staffed engines.']
  ];
}
function facilityIssues(kinds) {
  const issues = [...analysis.status].filter(([i, status]) => kinds.includes(tileAt(world, i).building) && !status.active);
  if (!issues.length) return '';
  return '<div class="alert"><b>Facilities needing connections · live</b><br>' + issues.map(([i, status]) =>
    `<button data-incident="${i}">${escHtml(TOOLS[tileAt(world, i).building].name)} (${i % SIZE}, ${Math.floor(i / SIZE)})</button> ${escHtml(status.reason)}`
  ).join('<br>') + '</div>';
}
const trafficUnits=v=>(v?.cars||0)+2*(v?.public||0)+3*(v?.freight||0);
const trafficFmt=n=>Number(n||0).toLocaleString(undefined,{maximumFractionDigits:1});
function trafficPanel() {
  const a=analysis.traffic,r=world.last.traffic;
  let text='<h3>Road traffic & congestion</h3><p class="description">Cars use 1 capacity unit, buses/trams 2 and heavy lorries 3. Freight comes from recorded deliveries. Car passes include reserved one-way immigration arrivals. Counts are passes through road cells: a trip contributes along its entire path. Bus/BRT lanes reserve capacity for public transport. Crossings reduce road capacity by 25%.</p>';
  text+=metric('Jammed road cells · live',a?.jammedCells||0);
  text+='<details data-disclosure="road-capacities"><summary>Compare road capacity · units/month</summary>'+['road','avenue','busLane','highway','ramp'].map(k=>`<div class="ledger">${escHtml(TOOLS[k].name)}: ${TOOLS[k].trafficCapacity} general${TOOLS[k].transitCapacity?' + '+TOOLS[k].transitCapacity+' public-only':''}</div>`).join('')+'</details>';
  if(r) {
    text+=metric('New demand / all service · last month',`${trafficFmt(trafficUnits(r.arrived))} / ${trafficFmt(trafficUnits(r.served))} capacity units`)+metric('Backlog carried / cancelled · last month',`${trafficFmt(trafficUnits(r.after))} / ${trafficFmt(trafficUnits(r.cancelled))} units`);
    text+=`<div class="ledger" id="traffic-equation">Previous backlog + new demand = all service + carried backlog + cancellations<br>${trafficFmt(trafficUnits(r.before))} + ${trafficFmt(trafficUnits(r.arrived))} = ${trafficFmt(trafficUnits(r.served))} + ${trafficFmt(trafficUnits(r.after))} + ${trafficFmt(trafficUnits(r.cancelled))} rounded capacity units.<br>Service can exceed new demand while old requests drain.</div>`;
    text+=`<div class="ledger">Last month’s pass requests · car / bus+tram / lorry<br>${trafficFmt(r.arrived.cars)} / ${trafficFmt(r.arrived.public)} / ${trafficFmt(r.arrived.freight)}<br>Outstanding after service · ${trafficFmt(r.after.cars)} / ${trafficFmt(r.after.public)} / ${trafficFmt(r.after.freight)}</div>`;
  } else text+='<p class="description">Advance a month to measure actual car commutes, operated public fleets and sourced freight.</p>';
  const roadServices=analysis.lines.filter(l=>['bus','brt','tram'].includes(l.mode));
  if(roadServices.length)text+='<h3>Road service utilization</h3><p class="description">Empty operated vehicles still use road capacity. Compare last-month rides with the current fleet before adding vehicles.</p>';
  for(const l of roadServices){const stats=world.last.transport?.lines?.find(s=>s.id===l.id);text+=`<div class="ledger">${escHtml(l.mode.toUpperCase())} · current fleet ${l.fleet}<br>${stats?`Last month: ${trafficFmt(stats.passengers)} rides / ${trafficFmt(stats.capacity)} ride budget`:'No completed-month service yet'}${stats&&stats.passengers===0?'<br>No riders last month: consider a smaller fleet or compare housing commutes.':''}<br><button data-traffic-fleet="${escHtml(l.id)}">Adjust fleet in City guide</button> <button data-traffic-order="${escHtml(l.id)}">Edit stop order</button></div>`;}
  if(!roadServices.length&&((r?.before.public||0)>0||(r?.after.public||0)>0))text+='<div class="alert">Earlier public-service demand is still draining. No bus/tram service is currently available; check stops, depot, tracks and utilities.</div>';
  text+=facilityIssues(['busStop','busDepot','stationTram']);
  if(trafficUnits(a?.pendingCancelled)>0)text+=`<div class="alert">${trafficFmt(trafficUnits(a.pendingCancelled))} capacity units of demand cancelled by road removal; included in the next month’s ledger.</div>`;
  text+='<p class="description">This is monthly road pressure. Backlogs add time to the next month’s car, bus/tram and freight route choices; walking/cycling stay independent. Work and goods transfers still complete within monthly cohorts. These are road-cell request queues, not vehicles or cargo held between junctions; lane queues, signals and trip-by-trip waiting remain unfinished.</p>';
  for(const b of a?.bottlenecks||[])text+=`<div class="ledger"><button data-traffic-tile="${b.tile}">Inspect jam (${b.tile%SIZE}, ${Math.floor(b.tile/SIZE)})</button> · ${b.months} month(s) queued<br>${trafficFmt(trafficUnits(b.queue))} queued units · ${trafficFmt(b.capacity)} general + ${trafficFmt(b.reserved)} public-only capacity<br>Car / public / lorry passes queued: ${trafficFmt(b.queue.cars)} / ${trafficFmt(b.queue.public)} / ${trafficFmt(b.queue.freight)}<br>Added model minutes/cell: car ${trafficFmt(b.carDelay)}, public ${trafficFmt(b.publicDelay)}, lorry ${trafficFmt(b.freightDelay)}</div>`;
  return text;
}
function trafficInspector(i) {
  const t=tileAt(world, i);if(!t.road)return '';
  const b=analysis.traffic?.roads?.[i],factor=isLevelCrossing(t) ? .75 : 1;
  const capacity=b?.capacity??(TOOLS[t.road].trafficCapacity||0)*factor,reserved=b?.reserved??(TOOLS[t.road].transitCapacity||0)*factor;
  return `<br><b>Road traffic · monthly</b><br>Capacity: ${trafficFmt(capacity)} general + ${trafficFmt(reserved)} public-only units<br>Last demand: ${trafficFmt(b?.demand.cars)} cars / ${trafficFmt(b?.demand.public)} bus+tram / ${trafficFmt(b?.demand.freight)} lorry passes<br>Queued: ${trafficFmt(b?.queue.cars)} / ${trafficFmt(b?.queue.public)} / ${trafficFmt(b?.queue.freight)} passes${b?.months?' · '+b.months+' month(s)':''}<br>Added model time/cell: car ${trafficFmt(b?.carDelay)}, public ${trafficFmt(b?.publicDelay)}, lorry ${trafficFmt(b?.freightDelay)} min${b?.jammed?'<br><span class="warning-text">JAM: add an alternative route, improve capacity, or shift demand to protected transit/freight rail.</span>':''}`;
}
function zoneUtilityMarkup(p) {
 const b=p.blocker;if(!b)return '';const checked=p.checkedMonth||0;
 const scope={parcel:'Proposed parcel at check time',committed:'Committed construction at check time',protected:'Protected building at check time'}[b.scope]||'Projected service hold';
 return `<div class="ledger zone-utility-hold"><b>${scope} · check M${p.checkedMonth||0}</b><br><span class="pill ${checked<world.month?'warn':''}">${checked<world.month?'Historical · not rechecked':'Checked this month · not a live fault'}</span>${p.recheckReason?`<br>${escHtml(p.recheckReason)}`:''}<br><button data-incident="${p.tile}">Parcel (${p.tile%SIZE}, ${Math.floor(p.tile/SIZE)})</button> <button data-incident="${b.tile}">Affected site (${b.tile%SIZE}, ${Math.floor(b.tile/SIZE)})</button><br>Projected delivered / needed: power ${foodFmt(b.powerDelivered)} / ${foodFmt(b.powerDemand)}, water ${foodFmt(b.waterDelivered)} / ${foodFmt(b.waterDemand)}, sewer ${foodFmt(b.sewageTreated)} / ${foodFmt(b.sewageDemand)}.</div>`;
}
function zoningPanel() {
  const z=analysis.zones,r=world.last.zones;
  let text='<h3>Private development · R / C / I</h3><p class="description">Paint Residential, Commercial or Industrial zones in Zoning. A zone is permission, not a completed building. Demand is additional building-level capacity after committed construction. Developers fund buildings; the city pays $2/tile for zoning and the prototype’s ongoing building upkeep.</p>';
  if(!z)return text+'<p class="description">No zoned parcels yet. Extend roads, place a Power plant, Water works (includes sewage treatment) and a farm (Food), then paint all three land uses. Direct build (legacy) retains the earlier manual tools.</p>';
  text+=metric('Residential / commercial / industrial demand',`${z.demand.residential} / ${z.demand.commercial} / ${z.demand.industrial}`)+metric('Zoned R / C / I parcels',`${z.counts.residential||0} / ${z.counts.commercial||0} / ${z.counts.industrial||0}`);
  let pending=0,abandoned=0;
  eachActiveTile(world, t => { if (t.zoneBuild) pending++; if (t.abandoned) abandoned++; });
  text+=metric('Under construction / abandoned',`${pending} / ${abandoned}`);
  if(r)text+=metric('Completed / upgraded / recovered · last month',`${r.completed} / ${r.upgraded} / ${r.recovered}`)+metric('Private construction value · last month','$'+fmt(r.privateInvestment));
  const held=z.parcels.filter(p=>p.blocker);
  if(held.length)text+=`<section class="zone-utility-holds"><h3>Recorded projected utility holds (${held.length})</h3><p class="description">Checked this month: ${held.filter(p=>(p.checkedMonth||0)===world.month).length} · older records: ${held.filter(p=>(p.checkedMonth||0)<world.month).length}. These are approval results, not current outage counts.</p><p class="description">Last monthly checks, including protection of existing buildings. Repair supply or mains, then advance to the parcel's next check. Affected sites are projected service shortfalls, not exact pipe/cable bottlenecks; changes while paused do not rerun approval.</p>${held.slice(0,12).map(zoneUtilityMarkup).join('')}${held.length>12?`<p class="description">Showing 12 of ${held.length}; inspect other held parcels on the map.</p>`:''}</section>`;
  text+='<p class="description">Construction takes two supported months after approval. At most four starts and twelve projected-capacity checks/month; checks rotate fairly between parcels. Density 2 needs 80 residents and six operational months; housing needs 80% occupancy, housing/commerce need land value 60. Density 3 also needs 200 residents, a clinic and a school with at least 50% funding/staffing and students last month; industry needs advanced manufacturing. Upgrades expand jobs, housing, output, utility use, upkeep and industrial pollution. Six unsupported months abandon an empty home/business; restoring support for two development checks recovers it. Occupied homes are never erased by abandonment.</p>';
  text+='<details data-disclosure="zone-parcels"><summary>Parcel examples · inspect any zone on the map</summary>'+z.parcels.slice(0,12).map(p=>`<div class="ledger"><button data-incident="${p.tile}">${escHtml(tileAt(world, p.tile).zone)} (${p.tile%SIZE}, ${Math.floor(p.tile/SIZE)})</button><br>${escHtml(p.reason)}${p.lastCheck?`<br>Last check M${p.checkedMonth}: ${escHtml(p.lastCheck)}`:''}</div>`).join('')+(z.parcels.length>12?`<p class="description">${z.parcels.length-12} more parcels are inspectable on the map.</p>`:'')+'</details>';
  return text;
}
function zoningInspector(anchor) {
  const t=tileAt(world, anchor),p=analysis.zones?.parcels.find(p=>p.tile===anchor);
  if(!t.zone) return t.level?`<br>Existing building density: ${t.level}; unzoned, so no automatic redevelopment.`:'';
  return `<br><b>${escHtml(t.zone)} zone · density limit ${t.density}</b><br>Building density: ${t.level||'not built'}${t.zoneBuild?` · construction target ${t.zoneTarget}, ${t.zoneBuild} supported month(s) left`:''}<br>${escHtml(p?.reason||'Awaiting development check.')}<br>Land value: ${fmt(p?.landValue||0)}/100 · operational age ${t.zoneAge||0} months · unsupported streak ${t.zoneStress||0}/6${p?.lastCheck&&!p.reason.includes(p.lastCheck)?`<br>Last monthly check M${p.checkedMonth}: ${escHtml(p.lastCheck)}`:''}${p?.blocker?zoneUtilityMarkup(p):''}`;
}
function goodsLocation(i,kind) {
  const border=i%SIZE===0||i%SIZE===SIZE-1||Math.floor(i/SIZE)===0||Math.floor(i/SIZE)===SIZE-1;
  const name=kind==='border'||(!kind&&border)?'Outside road':TOOLS[kind || tileAt(world, i)?.building]?.name || 'Former stock site';
  return `${name} (${i%SIZE}, ${Math.floor(i/SIZE)})`;
}
function researchInspector(anchor) {
 if(tileAt(world,anchor).building!=='lab')return '';
 const rr=world.last.researchActivity,l=rr?.labs?.[anchor];
 if(!l)return '<br>No completed research staffing record yet. Labs need reachable workers at month start; newcomers contribute next month.';
 return `<br><b>Research staffing · completed M${world.month}</b><br>Allocated research staff share at month start: ${foodFmt(l.staff)} / ${l.required}<br>${escHtml(l.reason)}<br>City research: ${foodFmt(rr.after-rr.before)} points · spent $${foodFmt(rr.spent)} · ${escHtml(rr.reason)}<br>Labs share pooled education/research workers in their job district. Utilities and upkeep retain service-based rules.`;
}
function goodsInspector(anchor) {
  const t=tileAt(world, anchor);
  if(!['factory','shop','mall','cargoPort','cargoAirport','freightTerminal'].includes(t.building)) return '';
  const stock=(world.goodsStocks||[]).filter(s=>s.origin===anchor).reduce((n,s)=>n+s.amount,0);
  let text=`<br>Located available goods here: ${fmt(stock)}`;
  const foodStock=(world.foodStocks||[]).filter(s=>s.origin===anchor).reduce((n,s)=>n+s.amount,0);if(foodStock>0)text+=`<br>Food gateway inventory · live: ${foodFmt(foodStock)} food. Homes need reachable road deliveries; store refill remains farm-only.`;
  const unmet=world.last.goodsLogistics?.unmetBySite?.[anchor]||0;
  if(unmet) text+=`<br><span class="warning-text">Goods supply · last month: ${fmt(unmet)} unmet. No reachable available stock for those purchases; check roads and producers/imports.</span>`;
  if(['factory','shop'].includes(t.building)) {
    const terminal=analysis.freight?.assignments?.[anchor];
    text+=terminal===undefined?'<br>Freight terminal catchment · live: none. Road deliveries need reachable recorded stock.':`<br>Freight terminal catchment · live: (${terminal%SIZE}, ${Math.floor(terminal/SIZE)}). Nearest active terminal by connected road; reassigned if access changes.`;
  }
  if(t.building==='freightTerminal') text+='<br>Freight service · live: '+escHtml(analysis.freight?.terminals.find(f=>f.tile===anchor)?.reason||'No available freight service');
  if(t.building==='factory') {
    const f=analysis.factories?.[anchor],last=world.last.goodsLogistics?.factories?.[anchor];
    if(f)text+=`<br><b>Factory output store · live</b>: ${foodFmt(f.stored)} / ${foodFmt(f.capacity)} goods<br>Storage-only output ceiling (before staffing): ${foodFmt(f.next)} / ${foodFmt(f.nominal)} goods · ${escHtml(f.reason)}<br>Storage-based load ceiling: ${(f.utilization*100).toFixed(1)}% · utility request ${(f.utilityFactor*100).toFixed(1)}% · emissions ${(f.emissionFactor*100).toFixed(1)}% of full load`;
    if(last) {
      text+=`<br>Factory output · completed M${world.month}: ${foodFmt(last.produced)} produced / ${foodFmt(last.potential)} potential · ${foodFmt(last.blocked)} held for lack of storage space (before deliveries).`;
      if(last.staffing)text+=`<br>Industry staff at month start: ${foodFmt(last.staffing.staff)} / ${last.staffing.required} · ${foodFmt(last.staffing.laborBlocked)} output unavailable through missing workers. Pooled district share; new arrivals work next month.`;
    }
  }
  if(t.building==='factory') text+='<br>A full store stops output. Standby requests 25% utilities and emits 10% of full-load industrial pollution; jobs and upkeep continue. Utilities and emissions follow the storage ceiling; missing workers do not yet reduce them.';
  if(t.building==='factory') text+='<br>Road status is local frontage. Factory operation does not guarantee customer access; isolated goods may stockpile while other sources supply shops.';
  const unlocated=world.last.goodsLogistics?.unlocatedPurchases?.[anchor]||0;
  if(unlocated) text+=`<br>Last month: ${fmt(unlocated)} goods bought from unlocated legacy/salvaged stock; no truck origin claimed.`;
  const samples=(world.last.goodsLogistics?.movements||[]).filter(m=>m.from===anchor||m.to===anchor);
  if(samples.length) text+='<br>Last-month delivery samples: '+samples.slice(0,4).map(m=>`${fmt(m.amount)} ${escHtml(m.purpose)} · (${m.from%SIZE}, ${Math.floor(m.from/SIZE)}) → (${m.to%SIZE}, ${Math.floor(m.to/SIZE)})`).join('<br>');
  return text;
}
const foodFmt=n=>Number(n||0).toLocaleString(undefined,{maximumFractionDigits:2});
function foodPanel() {
  const supply=analysis.foodSupply,r=world.last.foodLogistics,stocks=world.foodStocks||[];
  let text='<section class="food-logistics"><h3>Food origins & household supply</h3><p class="description">Farm harvest stays at the farm and scales with reachable agricultural staff at month start; newcomers join production next month. Starting supplies are at the west border road. Households need a road route to available stock. Food lorries share road capacity with goods. Older unlocated reserves remain usable without claiming a truck origin. Deliveries complete in monthly cohorts; individual cargo queues and processors remain unfinished. Food-store intake needs logistics workers at month start, after meals are supplied. Existing stock can buffer a broken farm route.</p>';
  text+=metric('Located / unlocated food · live',`${foodFmt(supply?.located||0)} / ${foodFmt(supply?.unlocated||0)}`);
  if(r){text+=metric('Food unloaded from imports · last month',foodFmt(r.imported||0));text+=metric('Moved into food stores · last month',foodFmt(r.stored||0));text+=metric('Food needed / received · last month',`${foodFmt(r.requested)} / ${foodFmt(r.delivered+r.unlocatedUsed)}`)+metric('Unmet food / lost stored food · last month',`${foodFmt(r.unmet)} / ${foodFmt(r.lost)}`);if(r.unmet>1e-7)text+='<div class="alert">Food can be stranded while the city total is high. Inspect affected homes and reconnect their food sources.</div>';text+='<p class="description">Household ledger: needed = sourced delivery + unlocated reserve use + unmet. '+foodFmt(r.requested)+' = '+foodFmt(r.delivered)+' + '+foodFmt(r.unlocatedUsed)+' + '+foodFmt(r.unmet)+'. Completed-month need is measured before shortage departures.</p>';}
  if(stocks.length)text+='<details data-disclosure="food-stocks"><summary>Food stock locations ('+stocks.length+')</summary>'+stocks.slice(0,16).map(s=>`<div class="ledger"><button data-incident="${s.origin}">${s.kind==='farm'?'Farm harvest':s.kind==='foodStore'?'Food store building':s.kind==='border'?'Border reserve':escHtml(TOOLS[s.kind]?.name||'Food gateway')} (${s.origin%SIZE}, ${Math.floor(s.origin/SIZE)})</button> · ${foodFmt(s.amount)} food</div>`).join('')+(stocks.length>16?'<p>Inspect other food origins on the map for their inventories.</p>':'')+'</details>';
  const holds=Object.entries(r?.homes||{}).filter(([,h])=>h.delivered+1e-7<h.need);
  if(holds.length)text+='<details data-disclosure="food-shortages"><summary>Homes with unmet food ('+holds.length+')</summary>'+holds.slice(0,12).map(([i,h])=>`<div class="ledger"><button data-incident="${i}">Home (${Number(i)%SIZE}, ${Math.floor(Number(i)/SIZE)})</button> · ${foodFmt(h.delivered)} / ${foodFmt(h.need)} food received</div>`).join('')+'</details>';
  if(r?.movements.length)text+='<details data-disclosure="food-movements"><summary>Food delivery samples</summary><p class="description">Existing residents receive meals first, then admitted newcomers; farm surplus can then move into food stores. A home may have separate deliveries for resident cohorts. Inspect Home total for its full completed-month receipts.</p>'+r.movements.slice(0,8).map(m=>`<div class="ledger">${foodFmt(m.amount)} food · <button data-incident="${m.from}">Source (${m.from%SIZE}, ${Math.floor(m.from/SIZE)})</button> → <button data-incident="${m.to}">${m.purpose==='food storage'?'Food store':'Home total'} (${m.to%SIZE}, ${Math.floor(m.to/SIZE)})</button><br>${m.path.length} road cells · ${m.minutes.toFixed(1)} min model time</div>`).join('')+'</details>';
  return text+'</section>';
}
function foodInspector(anchor) {
  const home=world.last.foodLogistics?.homes?.[anchor],t=tileAt(world,anchor);
  let text='';
  const borderFood=(world.foodStocks||[]).filter(s=>s.origin===anchor&&s.kind==='border').reduce((n,s)=>n+s.amount,0);
  if(borderFood>0)text+=`<br>Border food reserve · live: ${foodFmt(borderFood)} food. Includes starting reserves and unloaded food imports. Delivery needs a border road and a connected route to homes; removing the road strands this stock.`;
  if(t.building==='farm'){const stock=(world.foodStocks||[]).filter(s=>s.origin===anchor&&s.kind==='farm').reduce((n,s)=>n+s.amount,0);text+=`<br>Farm harvest inventory · live: ${foodFmt(stock)} food. Harvest stays here until delivered; removing the farm destroys its remaining food. Local road frontage and farm services do not guarantee a continuous delivery route to customers.`;}
  if(t.building==='farm'){const harvest=world.last.foodLogistics?.farms?.[anchor];if(harvest)text+=`<br><b>Harvest · completed M${world.month}</b><br>Allocated agricultural staff share at month start: ${foodFmt(harvest.staff)} / ${harvest.required}<br>Produced ${foodFmt(harvest.produced)} / ${foodFmt(harvest.potential)} potential food · ${escHtml(harvest.reason)}<br>Farms share reachable agriculture workers in their job district. New arrivals enter production next month; stored food can still be collected while roads and services permit.`;else text+='<br>No completed harvest yet. Harvest needs workers; starting food supports the first arrivals.';}
  if(t.building==='farm'){const access=analysis.foodSupply?.farms?.[anchor];if(access){text+=`<br><b>Food recipient access · live</b><br>Occupied homes: ${access.homes?'reachable':'none reachable by road'}<br>Operating food stores: ${access.stores?'reachable':'none reachable by road'}<br><span class="${access.isolated?'warning-text':''}">${escHtml(access.reason)}</span>`;if(access.exampleHome>=0)text+=`<br>Example occupied home: (${access.exampleHome%SIZE}, ${Math.floor(access.exampleHome/SIZE)})`;if(access.exampleStore>=0)text+=`<br>Example operating food store: (${access.exampleStore%SIZE}, ${Math.floor(access.exampleStore/SIZE)})`;}}
  if(t.building==='foodStore') {
    const store=analysis.foodSupply?.stores?.[anchor],h=world.last.foodLogistics?.storeHandling?.[anchor];
    if(store)text+=`<div class="ledger store-summary"><b>Food store · live:</b> ${foodFmt(store.stored)} / ${foodFmt(store.capacity)} food${h?`<br><b>Intake · completed M${world.month}</b>${metric('Staff at month start',`${foodFmt(h.staff)} / ${h.required}`)}${metric('Received / staffed limit',`${foodFmt(world.last.foodLogistics?.byStore?.[anchor]||0)} / ${foodFmt(h.limit)} food`)}`:'<br>No completed intake record yet.'}</div>`;
    if(store)text+=`<details class="store-help"><summary>Intake rules & status</summary><p>${escHtml(h?.reason||store.reason)} Nominal intake ceiling: ${foodFmt(store.handling)}/month before staffing. Logistics staff is shared within the job district; new arrivals work next month. Farm surplus loads after households eat, within remaining storage space. This limit applies to collecting surplus; existing stock still feeds reachable homes while services permit. Removing the store destroys its food.</p></details>`;
  }
  if(home)text+=`<br>Food · completed month: ${foodFmt(home.delivered)} / ${foodFmt(home.need)} received${home.unlocated?' · '+foodFmt(home.unlocated)+' from unlocated reserves':''}${home.delivered+1e-7<home.need?' · FOOD SHORTAGE: restore a road route to available stock.':''}`;
  return text;
}

function goodsPanel() {
  const stocks=world.goodsStocks||[], located=stocks.reduce((n,s)=>n+s.amount,0), r=world.last.goodsLogistics;
  let text='<h3>Goods origins & road deliveries</h3><p class="description">New output stays at its factory. Customers choose the available source with the lowest modeled road travel time. Imports arrive at a declared border road, cargo port or cargo airport; order them in Strategy. Shops and malls require connected roads to recorded stock; export gateways draw only from factories. Rail uses first/last-mile deliveries. Gold lorries show sampled deliveries from the last month, moving slower than cars; animation is representative, not a live queue.</p>';
  text+=metric('Located / unlocated available goods',`${fmt(located)} / ${fmt(Math.max(0,world.goods-located))}`);
  if (r) text+=metric('Road-transferred goods · last month',fmt(r.delivered))+metric('Imports unloaded · last month',fmt(r.imported))+metric('Unlocated local purchases · last month',fmt(r.unlocatedUsed))+metric('Unfilled shop/mall demand · last month',fmt(r.unmet));
  const factories=Object.values(r?.factories||{});
  if(factories.length) {text+=metric('Factory output / storage-held · last month',`${foodFmt(factories.reduce((n,f)=>n+f.produced,0))} / ${foodFmt(factories.reduce((n,f)=>n+f.blocked,0))} goods`);text+=metric('Output unavailable through missing workers · last month',foodFmt(factories.reduce((n,f)=>n+(f.staffing?.laborBlocked||0),0))+' goods');}
  text+='<p class="description">Unlocated legacy/salvaged stock can support local purchases, but generates no invented lorry trips and cannot feed gateway exports or rail dispatch. Road deliveries currently complete within the month; persistent trip/cargo queues remain unfinished; Traffic shows current road pressure and routing delays.</p>';
  if(stocks.length) text+='<details data-disclosure="goods-stocks"><summary>Available stock by origin ('+stocks.length+')</summary>'+stocks.map(s=>`<div class="ledger"><button data-incident="${s.origin}">${escHtml(goodsLocation(s.origin,s.kind))}</button> · ${fmt(s.amount)} goods</div>`).join('')+'</details>';
  if(r?.movements.length) text+='<details data-disclosure="goods-deliveries"><summary>Last month’s road delivery sample ('+r.movements.length+' of up to 120 shown)</summary>'+r.movements.map(m=>`<div class="ledger">${fmt(m.amount)} goods · ${escHtml(m.purpose)}<br><button data-incident="${m.from}">From ${escHtml(goodsLocation(m.from))}</button> → <button data-incident="${m.to}">To ${escHtml(goodsLocation(m.to))}</button><br>${m.path.length} road cells · ${fmt(m.minutes)} min one-way model time</div>`).join('')+'</details>';
  if(r?.unsupplied?.length) text+='<div class="alert">Unfilled last month: no reachable available stock for these purchases. Restore supply or connect roads.<br>'+r.unsupplied.slice(0,8).map(u=>`<button data-incident="${u.to}">${escHtml(goodsLocation(u.to))}</button> · ${fmt(u.amount)} goods`).join('<br>')+'</div>';
  return text;
}
function importsPanel() {
  const gateways=[];
  eachActiveTile(world, (t, i) => {
    const border=(i%SIZE===0||i%SIZE===SIZE-1||Math.floor(i/SIZE)===0||Math.floor(i/SIZE)===SIZE-1)&&(isLocalFront(t.road)||['highway','ramp'].includes(t.road));
    if(border || (['cargoPort','cargoAirport'].includes(t.building)&&analysis.status.get(i)?.active)) gateways.push({i,kind:border?'border':t.building});
  });
  gateways.sort((a, b) => a.i - b.i);
  let text='<h3>Import food & manufactured goods</h3><p class="description">Pay on order. Outside road: goods $6, food $3 per unit; 2 months, 48 units/month. Cargo port: goods $5, food $2; 3 months, 24/month. Cargo airport: goods $8, food $4; 1 month, 12/month. Food and goods share one unloading budget per gateway, earliest eligible orders first. Unavailable gateways hold cargo; cancel refunds only undelivered units. Road delivery to customers needs a connected route.</p>';
  text+=`<div class="form-row"><label for="goods-gateway">Arrival gateway</label><select id="goods-gateway" data-draft-key="goods-gateway">${gateways.map(g=>`<option value="${g.i}">${escHtml(goodsLocation(g.i,g.kind))}</option>`).join('')}</select></div><div class="form-row"><label for="goods-amount">Cargo units (1–60)</label><input id="goods-amount" data-draft-key="goods-amount" type="number" min="1" max="60" step="1" value="12"></div><button id="order-goods" ${gateways.length?'':'disabled'}>Order goods import</button><button id="order-food" ${gateways.length?'':'disabled'}>Order food import</button>`;
  const orders=world.goodsImports||[],pending=orders.filter(o=>['transit','waiting'].includes(o.status));
  const row=o=>`<div class="ledger">Import #${o.id} · ${foodFmt(o.amount)} ${o.resource==='food'?'food':'goods'} · $${foodFmt(o.amount*o.unitCost)} paid<br><button data-incident="${o.gateway}">${escHtml(goodsLocation(o.gateway,o.kind))}</button> · ${escHtml(o.status)}<br>${foodFmt(o.amount-o.remaining)} unloaded / ${foodFmt(o.amount)} ordered${['transit','waiting'].includes(o.status)?` · eligible from M${o.arrival}<br><button data-cancel-import="${o.id}">Cancel undelivered ($${foodFmt(o.remaining*o.unitCost)} refund)</button>`:o.status==='cancelled'?` · $${foodFmt(o.remaining*o.unitCost)} refunded for ${foodFmt(o.remaining)} undelivered`:''}</div>`;
  text+=metric('Pending cargo orders · FIFO',`${pending.length} / 100`);
  text+=pending.map(row).join('');
  const finished=orders.filter(o=>!['transit','waiting'].includes(o.status)).reverse().slice(0,12);
  if(finished.length)text+='<details data-disclosure="finished-imports"><summary>Recent completed/cancelled cargo orders ('+finished.length+')</summary>'+finished.map(row).join('')+'</details>';

  return text;
}
function freightPanel() {
  const terminals = filterActiveTiles(world, t => t.building === 'freightTerminal');
  const orders = world.freight?.orders || [];
  if (!terminals.length && !orders.length) return '';
  const r = world.last.freight;
  let text = '<h3>Freight railway</h3><p class="description">Terminals serve the nearest factories and shops by road. Source output loads onto heavy rail; cargo moves up to 24 track cells per month, then supplies destination shops. Each terminal handles 12 goods/month and stores 48.</p>';
  if (r) text += metric('Loaded / unloaded · last month', `${fmt(r.loaded)} / ${fmt(r.unloaded)}`) + metric('Shop goods: rail / road', `${fmt(r.railSales)} / ${fmt(r.roadSales)}`) + metric('Train dispatch cost · last month', '$' + fmt(r.operatingCost));
  for (const {t, i} of terminals) {
    const info = analysis.freight?.terminals.find(f => f.tile === i);
    text += `<div class="ledger"><button data-incident="${i}">Terminal (${i % SIZE}, ${Math.floor(i / SIZE)})</button> · ${fmt(t.cargoGoods || 0)}/48 stored${info ? `<br>${info.factories} factories · ${info.shops} shops · ${info.peers} rail peers<br>${escHtml(info.reason)}` : ''}</div>`;
  }
  for (const o of orders) {
    const broken = o.path.find(i => tileAt(world, i).track !== 'rail');
    const receiver = analysis.status.get(o.to);
    const holdReason = broken !== undefined ? `Held: railway interrupted at (${broken % SIZE}, ${Math.floor(broken / SIZE)}).` : !receiver?.active ? `Held: receiving terminal unavailable — ${receiver?.reason || 'missing terminal'}.` : o.blocked ? 'Held: route restored; advance a month to resume.' : '';
    const held = Boolean(holdReason);
    text += `<div class="ledger">Cargo #${o.id}: ${fmt(o.amount)} goods · (${o.from % SIZE}, ${Math.floor(o.from / SIZE)}) → (${o.to % SIZE}, ${Math.floor(o.to / SIZE)})<br>${held ? escHtml(holdReason) : o.remaining ? `${o.remaining} track cells remaining · advances next month` : 'Waiting for terminal unloading capacity'} <button data-incident="${broken ?? o.to}">Inspect ${held ? 'hold' : 'destination'}</button></div>`;
  }
  return text + facilityIssues(['freightTerminal']);
}
function expresswayPanel() {
  const h = analysis.highways;
  if (!h) return '';
  let text = '<h3>Expressway access · live</h3><p class="description">Vehicles enter expressways through Expressway ramps (Streets). A street touching a highway has no entrance. Replace one entrance tile with a ramp, connecting the street and highway. Ramps have no building frontage, walking/cycling or automatic utility conduits. Red bars on the map mark street/highway boundaries with no entrance.</p>';
  for (const ramp of h.ramps) text += `<div class="ledger"><button data-incident="${ramp.tile}">Ramp (${ramp.tile % SIZE}, ${Math.floor(ramp.tile / SIZE)})</button> ${ramp.connected ? '✓' : '!'} ${escHtml(ramp.reason)}</div>`;
  if (h.blockedTouches.length) text += `<div class="alert">${h.blockedTouches.length} street/highway adjacency point(s) have no direct entrance. This is fine for parallel corridors; use a ramp wherever access is intended.<br>${h.blockedTouches.slice(0,6).map(t => `<button data-incident="${t.highway}">Inspect (${t.highway % SIZE}, ${Math.floor(t.highway / SIZE)})</button>`).join(' ')}</div>`;
  return text;
}
function jobCapacityNote() {
  const report = world.last.transport;
  if (world.month < 1 || typeof report?.jobPositions !== 'number' || report.jobPositions === analysis.jobs) return '';
  const cls = analysis.jobs < report.jobPositions ? 'alert' : 'ledger';
  return `<div id="job-capacity-note" class="${cls}"><b>Jobs now and in the completed month</b><br>Live now: ${fmt(analysis.jobs)} positions. Completed month ${world.month}: ${fmt(report.jobPositions)} positions, ${fmt(report.served)} workers reaching jobs.<br>Construction, funding and utility changes affect live capacity. Employment is recalculated when a month completes. Check City care and tile inspection for current shortages.</div>`;
}
function fireAlert() {
  const fires = filterActiveTiles(world, t => t.fire > 0).map(({ i }) => i);
  return fires.length ? `<div class="alert"><b>ACTIVE FIRE</b> ${fires.map(i => `<button data-incident="${i}">(${i % SIZE}, ${Math.floor(i / SIZE)})</button>`).join(' ')}<br>Connect and fund a staffed fire station before the third unresolved update.</div>` : '';
}
function unrestAlert() {
  const stage = world.unrestStage || 'calm';
  if (stage === 'calm') return '';
  const ev = world.last.labor?.activeEvent;
  return `<div class="alert"><b>UNREST: ${escHtml(stage.toUpperCase())}</b> (Resentment ${(world.resentment || 0).toFixed(1)}/100)${ev ? `<br>Causes: ${(ev.causes || []).map(escHtml).join(', ')} · Demand: ${escHtml(ev.demand)}${ev.location >= 0 ? ` <button data-incident="${ev.location}">Show</button>` : ''}` : ''}</div>`;
}

function captureDrafts() {
  document.querySelectorAll('details[data-disclosure]').forEach(d=>{if(d.open)openDisclosures.add(d.dataset.disclosure);else openDisclosures.delete(d.dataset.disclosure);});
  const active = document.activeElement;
  const activeKey = active?.dataset?.draftKey || active?.id || '';
  const selStart = active?.selectionStart;
  const selEnd = active?.selectionEnd;
  document.querySelectorAll('[data-draft-key]').forEach(el => {
    if (el.dataset.dirty === 'true') {
      draftInputs.set(el.dataset.draftKey, el.value);
    }
  });
  return { activeKey, selStart, selEnd };
}

function restoreDrafts(state) {
  document.querySelectorAll('[data-draft-key]').forEach(el => {
    const key = el.dataset.draftKey;
    if (draftInputs.has(key)) {
      el.value = draftInputs.get(key);
      el.dataset.dirty = 'true';
    }
    el.addEventListener('input', () => {
      el.dataset.dirty = 'true';
      draftInputs.set(key, el.value);
    });
  });
  if (state?.activeKey) {
    const target = document.querySelector(`[data-draft-key="${CSS.escape(state.activeKey)}"]`) || $(state.activeKey);
    if (target) {
      target.focus({ preventScroll: true });
      try {
        if (typeof state.selStart === 'number') target.setSelectionRange(state.selStart, state.selEnd);
      } catch {}
    }
  }
}

function serviceLabel(line) {
  const coordinate=i=>`(${i%SIZE}, ${Math.floor(i/SIZE)})`;
  const anchor=line.stations.reduce((a,b)=>Math.min(a,b));
  return `${line.mode.toUpperCase()} service ${coordinate(anchor)}`;
}
function focusTransitControls(id, order=false) {
  document.querySelector('[data-panel="guide"]').click();
  const card=[...document.querySelectorAll('[data-line]')].find(c=>c.dataset.line===id);
  if(order&&card){const details=card.querySelector('details');if(details){details.open=true;openDisclosures.add(details.dataset.disclosure);details.querySelector('summary')?.focus();}}
  card?.scrollIntoView({block:'nearest'});if(!order)card?.querySelector('[data-config="fleet"]')?.focus();
}
function completedStorageFlows(current) {
  const previous=world.last.utilities;
  const battery=(current.power.storageCapacity||0)||(previous?.power.storageCapacity||0);
  const tank=(current.water.storageCapacity||0)||(previous?.water.storageCapacity||0);
  if(!battery&&!tank)return '';
  if(!previous)return '<p class="description">Advance a month to see completed storage flows. Live discharge previews use current demand and remaining stock.</p>';
  return `<div id="storage-completed"><h3>Storage flows · completed month ${world.month}</h3>`+
    (battery?metric('Battery charge / discharge · completed', `+${previous.power.charged.toFixed(1)} / −${previous.power.discharged.toFixed(1)}`):'')+
    (tank?metric('Tank charge / discharge · completed', `+${previous.water.charged.toFixed(1)} / −${previous.water.discharged.toFixed(1)}`):'')+
    '<p class="description">These flows changed stored quantities during the last monthly update. Live discharge previews recalculate from the current network, demand and remaining stock.</p></div>';
}
function immigrationSummary() {
  const r=world.last.immigration,gateways=analysis.passengerGateways||[];
  const usable=gateways.filter(g=>g.eligible&&g.reachableHomes>0);
  const blocked=Object.entries(r?.homes||{}).filter(([,h])=>h.reason);
  let text=`<div class="ledger" id="immigration-summary"><b>Immigration</b><br>${r?.settled||0} settled last month (${r?.transitSettled||0} by transit) · ${r?.after||0} queued<br>Road-only gateways reaching homes: ${usable.length} / ${gateways.length}`;
  for(const g of (usable.length?usable:gateways).slice(0,2)) text+=`<br><button data-incident="${g.anchor}">${escHtml(g.kind==='roadCheckpoint'?'Border checkpoint':TOOLS[g.kind]?.name||g.kind)} (${g.anchor%SIZE}, ${Math.floor(g.anchor/SIZE)})</button> · roads reach ${g.reachableHomes} home(s)${g.eligible?`<br>Nominal next month: ${g.arrivalCapacity} arrival seats / ${g.processingCapacity} processing places${g.nextArrivalMonth?' · next arrival M'+g.nextArrivalMonth:''}`:'<br>'+escHtml(g.reason)}`;
  if(blocked.length)text+=`<div class="alert"><b>Arrival holds · last month: ${blocked.length} home(s)</b><br>${escHtml(blocked[0][1].reason)}${blocked[0][1].service?`<br><button data-traffic-fleet="${escHtml(blocked[0][1].service)}">Adjust onward service</button>`:''}<br><button data-incident="${blocked[0][0]}">Inspect held home</button></div>`;
  return text+'<br><small>Transit can connect additional homes beyond this road-only count.</small></div>';
}
function immigrationPanel() {
  const r = world.last.immigration;
  let text = '<h3>Immigration · last month</h3><p class="description">New residents need a passenger gateway, processing and a complete inland road or transit route to a supported home. Outside bookings and people waiting at a gateway are not city residents. Tourists and cargo are counted separately.</p>';
  if (!r) return text + '<p class="description">Advance a month to see arrival allocation.</p>';
  text += metric('Booked / reached gateway / settled', `${r.booked} / ${r.boarded} / ${r.settled}`) +
    metric('Outside / waiting at gateways', `${r.outside} / ${r.waiting}`) +
    metric('Transit settlers / boardings / fares', `${r.transitSettled||0} / ${Object.values(r.transitBoardings||{}).reduce((sum,n)=>sum+n,0)} / $${fmt(r.transitFares||0)}`) +
    `<p class="description" id="immigration-ledger">Queue: ${r.before} previous + ${r.booked} booked = ${r.settled} settled + ${r.cancelled} cancelled + ${r.after} remaining.</p>`;
  if (r.cancelled) text += '<p class="description">' + Object.entries(r.cancellations).map(([reason,n])=>`${escHtml(reason)}: ${n}`).join(' · ') + '</p>';
  text += '<details data-disclosure="immigration-gateways"><summary>Gateway processing & schedules</summary><p class="description">Monthly seats / processing: road 32/32, airport 24/16, private jet 4/4, ferry 8/8. Seaport ships bring up to 32 people in even-numbered months; processing handles 16 each month. Arriving cars carry two people, one way. Old road backlog reduces admission capacity; admitted routes reserve capacity before new commute/freight demand competes for the remainder. Transit uses seats left after existing commuter demand. Transfers and repeated boardings each reserve a seat; immigrants pay the configured fare. Individual moving vehicles remain unfinished.</p>';
  text += (r.gateways || []).slice(0,20).map(g=>`<div class="ledger"><b>${escHtml(g.kind==='roadCheckpoint'?'Road border checkpoint':TOOLS[g.kind]?.name||g.kind)} (${g.anchor%SIZE}, ${Math.floor(g.anchor/SIZE)})</b><br>Arrival seats ${g.arrivalCapacity} · processing ${g.processingCapacity}<br>Reached gateway ${g.boarded} · settled ${g.settled} · queued ${g.waiting}${g.reason?'<br>'+escHtml(g.reason):''}</div>`).join('') + '</details>';
  const blocked=Object.entries(r.homes || {}).filter(([,h])=>h.reason);
  if (blocked.length) text += '<details data-disclosure="immigration-holds"><summary>Arrival holds ('+blocked.length+' homes)</summary>'+blocked.slice(0,20).map(([i,h])=>`<div class="ledger">Home (${Number(i)%SIZE}, ${Math.floor(Number(i)/SIZE)}) · ${h.waiting} queued<br>${escHtml(h.reason)}</div>`).join('')+'</details>';
  return text;
}
function renderPanel() {
  const focusState = captureDrafts();
  if (panel === 'guide') {
    const done = objectives().filter(o => o[0]).length;
    const bad = [...analysis.status.entries()].filter(([, s]) => !s.active);
    let text = immigrationSummary() + zoningPanel();
    text += `<span class="eyebrow">YOUR FIRST NEIGHBORHOOD</span><h2>Build a place to belong.</h2><p class="description">Connect the essentials, give people a reason to move in, then grow at your own pace.</p><div class="meter"><span style="width:${done / objectives().length * 100}%"></span></div><div class="description">${done} of ${objectives().length} live conditions met (rechecked as the city changes)</div>`;
    text += fireAlert() + unrestAlert() + jobCapacityNote();
    text += objectives().map(([ok, title, sub]) => `<div class="objective ${ok ? 'done' : ''}"><i>${ok ? '✓' : '○'}</i><div>${title}<small>${sub}</small></div></div>`).join('');
    text += '<h3>City pulse</h3>' +
      metric('Operational buildings', `${analysis.active} / ${analysis.status.size}`) +
      metric('Workforce · household proxy', analysis.workforce) +
      metric('Job positions · current', analysis.jobs) +
      metric('Food change · last month', `${world.last.foodDelta >= 0 ? '+' : ''}${fmt(world.last.foodDelta)}`) +
      metric('Local transit lines running', analysis.lines.filter(l => l.fleet > 0).length) +
      metric('Research progress', `${Math.floor(world.research)}%`);
    text+=foodPanel();
    const gateways = analysis.passengerGateways || [];
    text += '<h3>Passenger gateways · physical access</h3>' +
      metric('Physical road crossings · may be disconnected', gateways.filter(g => g.kind === 'roadCheckpoint').length) +
      metric('Passenger seaports ready · live', gateways.filter(g => g.kind === 'passengerPort' && g.eligible).length) +
      metric('Airport / private jet / ferry gateways ready', ['airport','privateJet','ferryTerminal'].map(kind => gateways.filter(g => g.kind === kind && g.eligible).length).join(' / ')) +
      '<p class="description">These live counts show gateway readiness, separately from local transit lines. Immigration below reports scheduled arrivals, processing and settlement.</p>';
    if (world.last.tourism?.tourists) {
      text += metric('Visitors · last month', `${world.last.tourism.tourists} (${world.last.tourism.overnightGuests} hotel)`);
    }
    text += immigrationPanel();
    const movement = world.last.populationChange;
    if (movement) {
      text += '<h3>Population · last month</h3>' +
        metric('Arrived / departed / displaced', `${movement.arrived} / ${movement.departed} / ${movement.displaced}`) +
        (Object.keys(movement.causes).length ? '<p class="description">' + Object.entries(movement.causes).map(([cause, n]) => `${escHtml(cause)}: ${n}`).join(' · ') + '</p>' : '');
    }
    const trips = world.last.transport;
    if (trips) {
      text += '<h3>Commutes · last month</h3>' +
        metric('Job positions during that month', trips.jobPositions ?? '—') +
        metric('Workers reaching jobs', `${trips.served} / ${trips.requested}`) +
        metric('Walk / bike / car / transit', `${trips.walk} / ${trips.bike} / ${trips.car} / ${trips.transit}`) +
        metric('Mean one-way journey', `${trips.meanMinutes.toFixed(1)} min`) +
        metric('Transit fares / fleet upkeep', `$${fmt(trips.fares)} / $${fmt(trips.operatingCost)}`);
    }
    if (analysis.lines.length) {
      text += analysis.lines.map(l => {
        const stats = trips?.lines.find(s => s.id === l.id);
        const rides = stats?.passengers ?? 0;
        const isShown = focusedLine === l.id;
        const zeroHint = l.fleet > 0 && world.month > 0 && rides === 0
          ? '<br><span class="warning-text">0 rides last month — inspect a home and Compare commutes to see whether these stops offer a useful route.</span>'
          : '';
        return `<div class="transit-card" data-line="${escHtml(l.id)}"><b>${escHtml(serviceLabel(l))} · ${l.stations.length} stops${l.reliability ? ` · ${l.reliability.toFixed(0)}% rel` : ''}</b><p class="description">${l.fleet ? `${l.fleet} ${l.fleet === 1 ? 'vehicle' : 'vehicles'} · ${l.headway.toFixed(1)} min headway` : 'Service suspended'}<br>${rides} one-way rides last month (${stats?.immigrationPassengers||0} immigration boardings) · ${l.capacity * 2} current monthly ride budget<br>Round trip: ${l.roundTripMinutes.toFixed(1)} min<br>Fleet: $${l.operatingCost}/month + infrastructure upkeep${zeroHint}</p><div class="line-controls"><label>Fleet <input aria-label="${escHtml(serviceLabel(l))} fleet" data-draft-key="line-fleet-${escHtml(l.id)}" data-line-id="${escHtml(l.id)}" data-config="fleet" type="number" min="0" max="8" value="${l.fleet}"></label><label>Fare $ <input aria-label="${escHtml(serviceLabel(l))} fare" data-draft-key="line-fare-${escHtml(l.id)}" data-line-id="${escHtml(l.id)}" data-config="fare" type="number" min="0" max="10" value="${l.fare}"></label><button data-apply-line="${escHtml(l.id)}">Apply</button><button data-show-line="${escHtml(l.id)}" class="${isShown ? 'active-show' : ''}" title="${isShown ? 'Clear route highlight' : 'Fit and highlight this service on the map'}">${isShown ? 'Hide' : 'Show'}</button></div>${lineStopOrderControls(l)}${fleetPressureControls(l)}</div>`;
      }).join('');
    }
    if(analysis.traffic?.jammedCells)text+=`<div class="alert">${analysis.traffic.jammedCells} road cells are jammed. Open Traffic for queues and capacity. <button data-traffic-tile="${analysis.traffic.bottlenecks[0].tile}">Inspect worst jam</button></div>`;
    text += expresswayPanel();
    text += goodsPanel();
    text += freightPanel();
    if (bad.length) {
      const shown = showAllAttention ? bad : bad.slice(0, 3);
      const toggleBtn = bad.length > 3 ? ` <button id="toggle-attention">${showAllAttention ? 'Show fewer' : `Show all ${bad.length}`}</button>` : '';
      text += `<div class="alert"><b>${bad.length} building(s) need attention</b>${toggleBtn}<br>${shown.map(([i, s]) => `<button data-incident="${i}">(${i % SIZE}, ${Math.floor(i / SIZE)})</button> ${escHtml(TOOLS[tileAt(world, i).building]?.name || 'Building')}: ${escHtml(s.reason)}`).join('<br>')}</div>`;
    }
    if (world.food < Math.max(20, analysis.population * 0.36)) {
      text += '<div class="alert">Food reserves are low. Add connected farms before expanding housing or sending aid.</div>';
    }
    if (world.money < 0) {
      text += '<div class="alert">Treasury is in debt. Pause, lower research funding, raise taxes, or use emergency demolition ($0 while in debt) to cut upkeep.</div>';
    }
    const histMax = world.history.length ? Math.max(...world.history.map(p => p.population)) : 0;
    const histMin = world.history.length ? Math.min(...world.history.map(p => p.population)) : 0;
    text += `<div class="chart-head"><b>Population history</b><span>${world.history.length >= 2 ? `${fmt(histMin)}–${fmt(histMax)} (${world.history.length} mo)` : 'Advance 2+ months'}</span></div><canvas id="chart" width="240" height="55" aria-label="Population history"></canvas>`;
    $('panel-content').innerHTML = text;
    if ($('toggle-attention')) {
      $('toggle-attention').onclick = () => { showAllAttention = !showAllAttention; renderPanel(); };
    }
    drawChart();
    bindLineButtons();
  } else if(panel==='traffic') {
    $('panel-content').innerHTML=trafficPanel()+expresswayPanel()+freightPanel();
  } else if (panel === 'services') {
    const u = analysis.utilities.report, c = world.last.civic;
    const poll = analysis.pollution?.report;
    const labor = world.last.labor || analysis.labor;
    let text = '<span class="eyebrow">INFRASTRUCTURE, LABOR & ENVIRONMENT</span><h2>Keep the city working.</h2><p class="description">Live utility & pollution exposure are modeled previews. Civic staffing, labor employment and unrest show the last completed month.</p>';
    text += fireAlert() + unrestAlert() + jobCapacityNote();
    const failedCivic = [...analysis.status].filter(([i, s]) => ['school', 'police', 'fire'].includes(tileAt(world, i).building) && !s.active);
    if (failedCivic.length) {
      text += `<div class="alert"><b>LIVE SERVICE OUTAGE</b><br>${failedCivic.map(([i]) => `${escHtml(TOOLS[tileAt(world, i).building].name)} (${i % SIZE}, ${Math.floor(i / SIZE)})`).join(', ')} lacks road access or utility delivery.</div>`;
    }
    const recentFire = world.incidents.toReversed().find(i => i.type === 'fire' && i.month >= world.month - 2);
    if (recentFire) {
      text += `<div class="alert ${recentFire.outcome === 'extinguished' ? 'good' : ''}">Recent fire: ${escHtml(recentFire.outcome)} · month ${recentFire.month} <button data-incident="${recentFire.i}">Show</button></div>`;
    }

    // --- Pollution Dashboard ---
    if (poll) {
      text += `<h3>Pollution meters · live</h3><p class="description">${escHtml(poll.label)}. Residential exposure (avg / max) shown alongside worst site hotspot.</p>`;
      const layers = [
        ['Air', poll.air, 'airPollution', 30],
        ['Water', poll.water, 'waterPollution', 25],
        ['Soil (persistent)', poll.soil, 'soilPollution', 20],
        ['Noise', poll.noise, 'noisePollution', 35]
      ];
      for (const [name, m, ov, thresh] of layers) {
        const spotTile = m.worstTile >= 0 && m.worstHotspot > 0 ? m.worstTile : (m.siteTile >= 0 && (m.siteMax || 0) > 0 ? m.siteTile : -1);
        const hotBtn = spotTile >= 0 ? `<button data-pollution-spot="${spotTile}" data-pollution-layer="${ov}">Hotspot</button>` : '';
        const siteNote = (m.siteMax || 0) > m.worstHotspot + 0.5 ? ` · site max ${m.siteMax.toFixed(1)}` : '';
        const barVal = Math.max(m.worstHotspot, m.cityAverage, m.siteMax || 0);
        text += barRow(`${name} (res ${m.cityAverage.toFixed(1)} / max ${m.worstHotspot.toFixed(1)}${siteNote})`, barVal, `${m.affectedResidents} res ≥${thresh}`, 30, 55);
        const entries = Object.entries(m.sources || {});
        const totalSrc = entries.reduce((sum, [, v]) => sum + v, 0);
        const srcs = totalSrc > 0
          ? entries.sort((a, b) => b[1] - a[1]).slice(0, 3).map(([k, v]) => `${escHtml(k)} ${Math.max(1, Math.round(v / totalSrc * 100))}%`).join(' · ')
          : '';
        const fallbackLabel = barVal > 0 ? (ov === 'soilPollution' ? 'Persistent ground contamination' : 'Elevated exposure') : 'Clean';
        text += `<div class="poll-meta"><span>${srcs || fallbackLabel}</span>${hotBtn}</div>`;
      }
      text += metric('Carbon emissions (separate)', `${poll.carbon.monthlyEmissions.toFixed(1)}/mo (${poll.carbon.perCapita.toFixed(2)}/res)`);
      const cleanBudget = world.policyPrograms?.cleanAir || 0;
      text += `<div class="form-row"><label for="prog-cleanAir">Clean air & remediation: <b id="val-cleanAir">$${cleanBudget}/mo</b></label><input id="prog-cleanAir" type="range" min="0" max="200" step="25" value="${cleanBudget}"><small class="description">Cuts air, water & carbon emissions up to 45% and doubles soil recovery.</small></div>`;
    }

    // --- Labor & Resentment Dashboard ---
    if (labor) {
      const stage = labor.unrestStage || 'calm';
      const pillCls = stage === 'riot' || stage === 'strike' ? 'danger' : stage === 'protest' || stage === 'grievances' ? 'warn' : '';
      text += `<h3>Labor & stability · last month <span class="pill ${pillCls}">${escHtml(stage)}</span></h3>`;
      text += metric('Population (Work / Stud / Ret)', `${labor.totalPopulation} (${labor.workingAge}/${labor.students}/${labor.retired})`);
      text += metric('Labor force / Not in LF', `${labor.laborForce} / ${labor.notInLaborForce} (${labor.participationRate.toFixed(1)}%)`);
      text += metric('Employed / Seeking work', `${labor.employed} / ${labor.unemployedSeeking}`);
      text += metric('Unemployment rate · vacancies', `${labor.unemploymentRate.toFixed(1)}% · ${labor.totalVacancies} open`);
      if (labor.skillShortage > 0) text += metric('Skill-mismatch vacancies', labor.skillShortage);
      text += barRow(`Resentment (${labor.resentmentDelta >= 0 ? '+' : ''}${labor.resentmentDelta.toFixed(1)}/mo)`, labor.resentment, `${labor.resentment.toFixed(1)} / 100`, 35, 65);
      if (labor.grievancePressure > 0 || labor.reliefOffset > 0 || labor.resentment > 0) {
        text += `<p class="description">Monthly change: grievances +${(labor.grievancePressure || 0).toFixed(1)} · relief −${(labor.reliefOffset || 0).toFixed(1)} · net ${labor.resentmentDelta >= 0 ? '+' : ''}${labor.resentmentDelta.toFixed(1)}/mo</p>`;
      }
      if (labor.grievances?.length) {
        text += labor.grievances.map(g => `<div class="ledger"><b>${escHtml(g.cause)}</b> (+${g.contribution} pressure · ${g.affectedResidents} residents)<br>${escHtml(g.detail)}</div>`).join('');
      }
      const activeSectors = (labor.sectors || []).filter(s => s.positions > 0 || s.employed > 0);
      if (activeSectors.length) {
        text += `<table class="sector-table"><thead><tr><th>Sector</th><th>Emp</th><th>Pos</th><th>%Emp</th><th>%Pop</th></tr></thead><tbody>` +
          activeSectors.map(s => `<tr><td>${escHtml(s.label)}</td><td>${s.employed}</td><td>${s.positions}</td><td>${s.shareOfEmployed.toFixed(0)}%</td><td>${s.shareOfPopulation.toFixed(0)}%</td></tr>`).join('') +
          `</tbody></table>`;
      }
      const trBudget = world.policyPrograms?.training || 0;
      const relBudget = world.policyPrograms?.relief || 0;
      text += `<div class="form-row"><label for="prog-training">Workforce training: <b id="val-training">$${trBudget}/mo</b></label><input id="prog-training" type="range" min="0" max="300" step="25" value="${trBudget}"><small class="description">Raises effective skill level for aerospace/tech jobs and eases unemployment friction.</small></div>`;
      text += `<div class="form-row"><label for="prog-relief">Targeted citizen relief: <b id="val-relief">$${relBudget}/mo</b></label><input id="prog-relief" type="range" min="0" max="300" step="25" value="${relBudget}"><small class="description">Directly lowers monthly resentment while you fix underlying shortages or taxes.</small></div>`;
    }

    // --- Utilities ---
    text += '<h3>Utilities · current network</h3>' +
      metric('Power: generation capacity / demand', `${u.power.available.toFixed(1)} / ${u.power.demand.toFixed(1)}`) +
      ((u.power.storageCapacity || 0) > 0 ? metric('Batteries: stored / live discharge preview', `${(u.power.stored || 0).toFixed(1)}/${u.power.storageCapacity.toFixed(0)} · −${(u.power.discharged || 0).toFixed(1)}/mo`) : '') +
      metric('Power deliverable', u.power.delivered.toFixed(1)) +
      metric('Water: pump capacity / demand', `${u.water.available.toFixed(1)} / ${u.water.demand.toFixed(1)}`) +
      ((u.water.storageCapacity || 0) > 0 ? metric('Tanks: stored / live discharge preview', `${(u.water.stored || 0).toFixed(1)}/${u.water.storageCapacity.toFixed(0)} · −${(u.water.discharged || 0).toFixed(1)}/mo`) : '') +
      metric('Water deliverable', u.water.delivered.toFixed(1)) +
      metric('Sewage treated / generated', `${u.sewage.treated.toFixed(1)} / ${u.sewage.demand.toFixed(1)}`);
    text += completedStorageFlows(u);
    for (const field of ['cable', 'pipe', 'sewer']) {
      const totals = field === 'cable' ? u.power : field === 'pipe' ? u.water : { demand: u.sewage.demand, delivered: u.sewage.treated };
      if (totals.demand > totals.delivered + 1e-6) {
        const points = [...analysis.utilities.networkUsage[field]].filter(([i, n]) => {
          const level = utilityLevel(tileAt(world, i), field);
          const cap = field === 'cable' ? (level === 1 ? 24 : 120) : (level === 1 ? 12 : 60);
          return level && n >= cap - 1e-6;
        }).slice(0, 3);
        if (points.length) {
          text += `<div class="alert">Saturated ${field} conduits (upgrade in Utilities): ${points.map(([i]) => `<button data-utility-point="${i}" data-utility-layer="${field}">(${i % SIZE}, ${Math.floor(i / SIZE)})</button>`).join(' ')}</div>`;
        }
      }
    }

    text += '<h3>Service funding</h3>';
    for (const [type, name] of [['school', 'Schools'], ['police', 'Police'], ['fire', 'Fire department']]) {
      text += `<div class="civic-budget"><label>${name}<input aria-label="${type} funding" id="budget-${type}" data-draft-key="budget-${type}" type="number" min="0" max="150" step="10" value="${world.civicBudget[type]}"></label><span>%</span><button data-civic-budget="${type}">Apply</button></div>`;
    }
    text += '<p class="description">Funding 0 suspends service ($2/month standby). Coverage follows connected roads up to 24 steps, serving nearest homes first.</p>';
    if (c) {
      text += '<h3>Civic services · last month</h3>' +
        metric('Students enrolled / children', `${c.enrolled} / ${c.children}`) +
        metric('Education index', c.meanEducation.toFixed(1) + ' / 100') +
        metric('Police / fire covered', `${Math.floor(c.policeCovered)} / ${Math.floor(c.fireCovered)} res`) +
        metric('Crime losses / displaced', `$${c.crimeLoss} / ${c.displaced}`);
      text += c.facilities.map(f => {
        let engineLine = '';
        if (f.type === 'fire') {
          if (world.civicBudget.fire === 0) engineLine = 'No funded engines<br>';
          else {
            const total = f.vehiclesTotal ?? f.vehicles;
            const dispatched = Math.max(0, total - f.vehicles);
            const noun = f.vehicles === 1 ? 'engine' : 'engines';
            engineLine = dispatched > 0
              ? `${f.vehicles} of ${total} ${noun} idle (${dispatched} dispatched to fire)<br>`
              : `${f.vehicles} ${noun} ready<br>`;
          }
        }
        return `<div class="ledger"><b>${escHtml(TOOLS[f.type].name)} (${f.i % SIZE}, ${Math.floor(f.i / SIZE)})</b><br>Staff ${f.staffed.toFixed(1)} / ${f.staffRequired} · load ${f.load} / ${f.capacity}${f.type === 'school' ? ' students' : ' residents'}<br>${engineLine}${f.active ? 'Service funded; staffing determines effective capacity' : 'Service unavailable / unfunded'}</div>`;
      }).join('');
    } else {
      text += '<div class="alert">Build schools, police and fire stations beside supplied roads, then advance a month to hire staff and measure coverage.</div>';
    }
    if (world.incidents.length) {
      text += '<h3>Recent incidents</h3>' + world.incidents.slice(-6).reverse().map(i => `<div class="ledger">Month ${i.month}: ${escHtml(i.type)} · ${escHtml(i.outcome)}<br>Tile (${i.i % SIZE}, ${Math.floor(i.i / SIZE)})${i.loss ? ' · $' + i.loss + ' lost' : ''} <button data-incident="${i.i}">Show</button></div>`).join('');
    }
    $('panel-content').innerHTML = text;
    document.querySelectorAll('[data-civic-budget]').forEach(button => {
      button.onclick = () => {
        const type = button.dataset.civicBudget;
        const input = $('budget-' + type);
        const val = Number(input.value);
        input.dataset.dirty = 'false';
        draftInputs.delete('budget-' + type);
        sendCommand('civic', { service: type, value: val }).then(r => { toast(r.reason); if (!r.ok) renderPanel(); });
      };
    });
    for (const field of ['cleanAir', 'training', 'relief']) {
      const el = $('prog-' + field);
      if (!el) continue;
      el.oninput = e => ($('val-' + field).textContent = '$' + e.target.value + '/mo');
      el.onchange = e => sendCommand('policy', { field, value: Number(e.target.value) }).then(r => toast(r.reason));
    }
    document.querySelectorAll('[data-pollution-spot]').forEach(btn => {
      btn.onclick = () => {
        selected = Number(btn.dataset.pollutionSpot);
        camera = { x: selected % SIZE + 0.5, y: Math.floor(selected / SIZE) + 0.5 };
        zoom = Math.max(24, zoom);
        $('overlay').value = btn.dataset.pollutionLayer;
        userOverlay = btn.dataset.pollutionLayer;
        autoOverlayActive = false;
        renderOverlayLegend();
        focusInspector();
      };
    });
  } else if (panel === 'venues') {
    const ta = analysis.tourism || { hotels: 0, hotelCapacity: 0, malls: 0, expos: 0, concerts: 0, landmarks: 0, marinas: 0, appeal: 0, reputation: 50, upcomingEvents: [] };
    const tr = world.last.tourism;
    const mar = world.last.maritime;
    const avi = world.last.aviation;
    let text = '<span class="eyebrow">VISITOR ECONOMY & GATEWAYS</span><h2>Culture, trade & travel.</h2><p class="description">Tourists are distinct from residents. Attendance depends on venues, hotels, external links, transit, safety and clean air.</p>';
    text += metric('Destination appeal · live', `${ta.appeal.toFixed(1)} / 100`) +
      metric('City reputation', `${(tr?.reputation ?? ta.reputation).toFixed(1)} / 100`) +
      metric('Hotel rooms', `${ta.hotelCapacity} (${ta.hotels} hotels)`) +
      metric('Expo / Concert / Mall / Lmk', `${ta.expos}/${ta.concerts}/${ta.malls}/${ta.landmarks}`);
    if (tr && (tr.tourists > 0 || tr.revenue > 0 || tr.completedEvents?.length)) {
      text += '<h3>Tourism · last month</h3>' +
        metric('Total visitors', `${tr.tourists} (non-res)`) +
        metric('Hotel / day trippers', `${tr.overnightGuests} / ${tr.dayTrippers}`) +
        metric('Segments (overlap): Biz/Ev/VIP', `${tr.businessVisitors}/${tr.eventAttendees}/${tr.premiumVisitors}`) +
        metric('Departure surge / denied', `${tr.departureSurge} / ${tr.deniedAccess}`) +
        metric('Revenue / ops + booking', `$${fmt(tr.revenue)} / $${fmt(tr.operatingCost + (tr.bookingSpend || 0))}`);
      if (tr.mallGoodsSold > 0 || tr.mallRedirectedShops > 0) {
        text += metric('Mall goods / shop shift', `${tr.mallGoodsSold.toFixed(1)} / $${tr.mallRedirectedShops.toFixed(0)}`);
      }
    } else {
      text += '<div class="alert">Build Hotels, Expo centres, Concert halls, Large malls or Designer landmarks in the Venues category, connect roads & utilities, then schedule events.</div>';
    }

    text += facilityIssues(['hotel', 'mall', 'expo', 'concert', 'landmark', 'marina', 'passengerPort', 'cargoPort', 'airport', 'cargoAirport', 'privateJet']);
    const venues = filterActiveTiles(world, (t, i) => (t.building === 'expo' || t.building === 'concert') && analysis.status.get(i)?.active);
    text += '<h3>Event calendar</h3>';
    if (venues.length) {
      text += venues.map(({ t, i }) => {
        const bookedEv = ta.upcomingEvents?.find(ev => ev.venueTile === i && ev.month === world.month + 1);
        const cost = t.building === 'expo' ? 400 : 280;
        return `<div class="ledger"><b>${escHtml(TOOLS[t.building].name)} (${i % SIZE}, ${Math.floor(i / SIZE)})</b><div class="inline-actions">${bookedEv ? `<button disabled>Booked for M${world.month + 1}</button><button data-cancel-event="${bookedEv.id}">Cancel (50% refund)</button>` : `<button data-book-event="${i}">Book next month ($${cost})</button>`}<button data-incident="${i}">Inspect</button></div></div>`;
      }).join('');
    } else {
      text += '<p class="description">No active Expo centre or Concert hall yet.</p>';
    }
    if (tr?.completedEvents?.length) {
      text += tr.completedEvents.map(ev => `<div class="ledger"><b>${escHtml(ev.title)}</b> · ${escHtml(ev.status)}<br>${ev.attendees || 0} attendees · $${fmt(ev.revenue || 0)} rev (booked $${fmt(ev.bookingCost || 0)})</div>`).join('');
    }

    text += '<h3>Maritime & aviation · last month</h3><p class="description">Facility counts and operations update after advancing a month.</p>';
    text += metric('Ferry lines / Marinas / Cargo ports', `${mar?.ferryLines || 0} / ${mar?.marinas || ta.marinas} / ${mar?.cargoPorts || 0}`);
    if (mar?.cargoImported || mar?.cargoExported || mar?.bottleneckedPorts) {
      text += metric('Port cargo imported',foodFmt(mar.cargoImported||0)+' cargo units (food + goods)');
      text += metric('Port cargo exported / revenue', `${mar.cargoExported.toFixed(1)} goods · $${fmt(mar.cargoRevenue)}`);
      if (mar.bottleneckedPorts) text += `<div class="alert">${mar.bottleneckedPorts} cargo port(s) bottlenecked by missing connected factories, stock or road/utility access.</div>`;
    }
    text += metric('Active passenger seaports', mar?.passengerPorts || 0);
    text += metric('Immigration ships / sea arrivals', `${mar?.passengerShips||0} / ${mar?.immigrantArrivals||0}`);
    text += metric('Immigration flights / air arrivals', `${avi?.immigrationFlights||0} / ${avi?.immigrantArrivals||0}`);
    text += '<p class="description">Passenger seaports need externally connected water. Immigration ships operate in even-numbered months; processing continues every month. City guide shows arrival queues and settlement.</p>';
    text += metric('Airports (Pass / Cargo / Private jet)', `${avi?.passengerAirports || 0} / ${avi?.cargoAirfields || 0} / ${avi?.privateJetPads || 0}`);
    if (avi?.flightsHandled || avi?.passengerAirports) {
      text += metric('Flights handled / runway slots', `${avi.flightsHandled} / ${avi.runwaySlots}`);
      text += metric('Air cargo imported / arrival flights',`${foodFmt(avi.airCargoImported||0)} cargo units (food + goods) · ${avi.cargoArrivalFlights||0} flights`);
      text += metric('Air cargo exported / aviation revenue', `${avi.airCargoExported.toFixed(1)} goods · $${fmt(avi.aviationRevenue)}`);
    }
    $('panel-content').innerHTML = text;
    document.querySelectorAll('[data-book-event]').forEach(btn => {
      btn.onclick = () => sendCommand('event', { tile: Number(btn.dataset.bookEvent) }).then(r => toast(r.reason));
    });
    document.querySelectorAll('[data-cancel-event]').forEach(btn => {
      btn.onclick = () => sendCommand('cancel_event', { value: Number(btn.dataset.cancelEvent) }).then(r => toast(r.reason));
    });
  } else if (panel === 'strategy') {
    const sp = world.space || { unlockedStage: 0, adoptedStage: 0, research: 0, budget: 0, vehicles: [], contracts: [], launchesTotal: 0, launchesSuccess: 0, recoveries: 0, payloadDelivered: 0, totalSpend: 0, totalRevenue: 0, playerWins: 0, rivalWins: 0 };
    const sa = analysis.space || { hasCampus: false, hasLaunchComplex: false, hasRecoveryPad: false, readyVehicles: 0, refurbishing: 0, stageName: 'No launch capability', nextStageName: 'Basic expendable launch', canAdoptNext: false, costPerPayloadUnit: 0, marketShare: 0 };
    let text = `<span class="eyebrow">PLAN BEYOND THE BLOCK</span><h2>Invest in tomorrow.</h2><p class="description">Fund industrial research, redirect surplus resources, and build a reusable space-launch industry.</p><div class="form-row"><label for="tax">Residential tax: <b id="tax-value">${world.tax}%</b></label><input id="tax" type="range" min="5" max="20" value="${world.tax}"></div><small class="description">Above 15% raises grievances; above 18% residents leave.</small><h3>Advanced manufacturing</h3><p class="description">Needs serviced labs, reachable research workers and 24 residents at month start. New arrivals work next month. $50 buys one point per fully staffed lab-equivalent (up to 3), with an education bonus. No staffed capacity means no research charge. Completion retains unused budget. At 100%, factories produce 40% more goods.</p><div class="meter"><span style="width:${world.research}%"></span></div>${metric('Discovery', world.tech ? 'Unlocked ✓' : Math.floor(world.research) + ' / 100')}<div class="form-row"><label for="funding">${world.tech ? 'Research complete · actual monthly cost' : 'Monthly research budget'}: <b id="funding-value">$${world.tech ? 0 : world.funding}</b></label><input id="funding" type="range" min="0" max="500" step="50" value="${world.funding}" ${world.tech ? 'disabled' : ''}></div>`;

    const rr=world.last.researchActivity;
    if(rr)text+=`<div class="ledger"><b>Research · completed M${world.month}</b><br>${escHtml(rr.reason)}<br>Staffed lab-equivalents: ${foodFmt(rr.capacity)} / 3 · beginning residents: ${rr.population}<br>Progress: ${foodFmt(rr.after-rr.before)} points · spent $${foodFmt(rr.spent)} / $${foodFmt(rr.budget)} affordable budget<br>Beginning education: ${foodFmt(rr.education)}. Staff is pooled with education jobs; this is the completed month, not a live staffing forecast.</div>`;

    // --- Space Sector ---
    text += `<h3>Space & reusable rockets</h3><p class="description">Build a Space R&D campus, Launch complex, and Recovery & refurb pad (Air, Sea & Space tab). Education accelerates R&D; facilities must adopt unlocked blueprints.</p>`;
    text += metric('Adopted launch stage', `${escHtml(sa.stageName)} (${sp.adoptedStage}/5)`) +
      metric('Campus / Pad / Recovery · live', `${sa.hasCampus ? '✓' : '—'} / ${sa.hasLaunchComplex ? '✓' : '—'} / ${sa.hasRecoveryPad ? '✓' : '—'}`) +
      metric('Ready / refurb rockets', `${sa.readyVehicles} / ${sa.refurbishing}`) +
      metric('Launches (ok / recov)', `${sp.launchesTotal} (${sp.launchesSuccess}/${sp.recoveries})`) +
      metric('Space rev / spend', `$${fmt(sp.totalRevenue || 0)} / $${fmt(sp.totalSpend || 0)}`) +
      metric('Cost/payload · Share', `${sa.costPerPayloadUnit ? '$' + sa.costPerPayloadUnit : '—'} · ${sa.marketShare.toFixed(0)}%`) +
      metric('Wins (You vs Rivals)', `${sp.playerWins || 0} vs ${sp.rivalWins || 0}`);
    text += facilityIssues(['spaceCampus', 'launchComplex', 'recoveryPad']);
    if (world.last.space) text += metric('Space R&D spent · last month', '$' + fmt(world.last.space.researchSpent));
    if (sa.nextStageName && sp.budget > 0 && !sa.hasCampus) text += '<div class="alert">Research is blocked now: connect and supply a Space R&D campus. Progress already earned is retained; last month’s spending describes conditions before the latest changes.</div>';
    if (sa.nextStageName) {
      text += `<div class="meter"><span style="width:${sp.research || 0}%"></span></div><div class="description">Next blueprint: ${escHtml(sa.nextStageName)} (${Math.floor(sp.research || 0)}%)</div>`;
    }
    text += `<div class="form-row"><label for="space-budget">Space R&D budget: <b id="space-budget-val">$${sp.budget || 0}/mo</b></label><input id="space-budget" type="range" min="0" max="1000" step="100" value="${sp.budget || 0}"></div>`;
    const buildLabel = sp.adoptedStage > 0 ? `Build rocket ($${fmt(sa.buildCost || 0)} · ${sa.buildGoods || 0} goods · ${sa.stagePayload || 0}p · ${sa.stageMaxFlights || 1}×)` : 'Build rocket (adopt stage 1 first)';
    text += `<div class="inline-actions">` +
      (sp.unlockedStage > sp.adoptedStage ? `<button id="space-adopt" class="primary" ${sa.canAdoptNext ? '' : 'disabled'} title="${escHtml(sa.adoptBlocker || '')}">Adopt next stage ($${fmt(sa.adoptCost || 0)})${sa.adoptBlocker ? ' — ' + escHtml(sa.adoptBlocker) : ''}</button>` : '') +
      `<button id="space-build" ${sp.adoptedStage === 0 || !sa.hasLaunchComplex ? 'disabled' : ''}>${buildLabel}</button></div>`;
    const activeVehicles = (sp.vehicles || []).filter(v => v.status === 'ready' || v.status === 'refurbishing');
    if (activeVehicles.length) {
      text += activeVehicles.slice(-4).map(v => `<div class="ledger"><b>${escHtml(v.name)}</b> · ${escHtml(v.status)}${v.status === 'refurbishing' ? ` (${v.refurbMonths} mo)` : ''}<br>Flights ${v.flights}/${v.maxFlights} · Spend $${fmt(v.totalSpent)}</div>`).join('');
    }
    const stageCaps = [[0, 0], [10, 0.78], [16, 0.90], [20, 0.90], [28, 0.94], [40, 0.97]];
    const hasQualifyingRocket = c => (sp.vehicles || []).some(v => {
      if (v.status !== 'ready') return false;
      const [p, rel] = stageCaps[v.stage] || [0, 0];
      return p >= c.payloadUnits && rel >= c.minReliability;
    });
    const fmtContractStatus = st => ({ rival_won: 'Won by rival', completed: 'Completed ✓', failed: 'Failed', cancelled: 'Withdrawn', open: 'Open', accepted: 'Accepted' }[st] || st);
    const openOrAccepted = (sp.contracts || []).filter(c => c.status === 'open' || c.status === 'accepted');
    if (openOrAccepted.length) {
      text += '<h3>Launch contracts</h3>' + openOrAccepted.map(c => {
        const capWarn = sp.adoptedStage === 0 || (sa.stagePayload || 0) < c.payloadUnits || (sa.stageReliability || 0) < c.minReliability;
        const canLaunch = c.status === 'accepted' && sa.hasLaunchComplex && hasQualifyingRocket(c);
        const launchBlock = !sa.hasLaunchComplex ? 'Needs active Launch complex' : !canLaunch ? `Needs ready rocket (≥${c.payloadUnits}p, ≥${Math.round(c.minReliability * 100)}% rel)` : '';
        return `<div class="ledger"><b>#${c.id} ${escHtml(c.title)}</b> (${escHtml(c.customer)})<br>${c.payloadUnits} payload · min ${Math.round(c.minReliability * 100)}% rel · $${fmt(c.payout)} payout · $${fmt(c.penalty)} penalty · due M${c.deadlineMonth}${capWarn ? '<br><span class="warning-text">Requires higher launch stage for payload/reliability</span>' : ''}${c.status === 'accepted' && launchBlock ? `<br><span class="warning-text">${escHtml(launchBlock)}</span>` : ''}<div class="inline-actions">${c.status === 'open' ? `<button data-space-accept="${c.id}">Accept</button>` : `<button data-space-launch="${c.id}" class="primary" ${canLaunch ? '' : 'disabled'} title="${escHtml(launchBlock)}">Launch mission</button><button data-space-cancel="${c.id}">Withdraw</button>`}</div></div>`;
      }).join('');
    }
    const recentDone = (sp.contracts || []).filter(c => c.status !== 'open' && c.status !== 'accepted').slice(-4).reverse();
    if (recentDone.length) {
      text += '<h3>Recent regional outcomes</h3>' + recentDone.map(c => `<div class="ledger">#${c.id} ${escHtml(c.title)} · <b>${escHtml(fmtContractStatus(c.status))}</b>${c.winner ? ' (' + escHtml(c.winner) + ')' : ''}</div>`).join('');
    }

    text += importsPanel();
    // --- Resource Redirection ---
    text += `<h3>Redirect resources</h3><p class="description">Needs a working producer/shop/freight port connected to the map edge. Arrives in 3 months. Transport costs $2/unit. Three months of civilian food is protected.</p><div class="form-row"><label for="destination">Destination</label><select id="destination" data-draft-key="destination"><option>Harbor</option><option>Highland</option></select></div><div class="form-row"><label for="resource">Resource</label><select id="resource" data-draft-key="resource"><option value="food">Food</option><option value="goods">Goods</option></select></div><div class="form-row"><label for="amount">Quantity</label><input id="amount" data-draft-key="amount" type="number" min="1" max="1000" value="20"></div><div id="transfer-preview" class="description" aria-live="polite"></div><button id="dispatch" class="primary">Dispatch surplus →</button>${metric('Harbor deliveries', world.neighbors.Harbor + ' units')}${metric('Highland deliveries', world.neighbors.Highland + ' units')}<div aria-live="polite">${world.shipments.slice(-5).reverse().map(s => `<div class="ledger">#${s.id} · ${s.amount} ${escHtml(s.resource)} → ${escHtml(s.to)}<br>${s.status === 'delivered' ? 'Delivered ✓' : 'In transit · due month ' + s.arrival}</div>`).join('')}</div>`;

    $('panel-content').innerHTML = text;
    $('tax').oninput = e => ($('tax-value').textContent = e.target.value + '%');
    $('tax').onchange = e => sendCommand('policy', { field: 'tax', value: Number(e.target.value) }).then(r => toast(r.reason));
    $('funding').oninput = e => ($('funding-value').textContent = '$' + e.target.value);
    $('funding').onchange = e => sendCommand('policy', { field: 'funding', value: Number(e.target.value) }).then(r => toast(r.reason));
    $('space-budget').oninput = e => ($('space-budget-val').textContent = '$' + e.target.value + '/mo');
    $('space-budget').onchange = e => sendCommand('space', { action: 'budget', value: Number(e.target.value) }).then(r => toast(r.reason));
    if ($('space-adopt')) $('space-adopt').onclick = () => sendCommand('space', { action: 'adopt', value: 0 }).then(r => toast(r.reason));
    if ($('space-build')) $('space-build').onclick = () => sendCommand('space', { action: 'build_vehicle', value: 0 }).then(r => toast(r.reason));
    document.querySelectorAll('[data-space-accept]').forEach(b => (b.onclick = () => sendCommand('space', { action: 'accept_contract', value: Number(b.dataset.spaceAccept) }).then(r => toast(r.reason))));
    document.querySelectorAll('[data-space-launch]').forEach(b => (b.onclick = () => sendCommand('space', { action: 'launch', value: Number(b.dataset.spaceLaunch) }).then(r => toast(r.reason))));
    document.querySelectorAll('[data-space-cancel]').forEach(b => (b.onclick = () => sendCommand('space', { action: 'cancel_contract', value: Number(b.dataset.spaceCancel) }).then(r => toast(r.reason))));
    const preview = () => {
      const r = $('resource').value;
      const reserve = r === 'food' ? analysis.transfer.foodReserve : 0;
      const available = r === 'food' ? analysis.transfer.foodAvailable : analysis.transfer.goodsAvailable;
      const amount = Number($('amount').value);
      const validAmt = Number.isFinite(amount) && amount > 0 && amount <= available;
      $('transfer-preview').textContent = `Available surplus: ${available} ${r} · protected reserve: ${reserve} · transport: $${Number.isFinite(amount) && amount > 0 ? amount * 2 : 0}`;
      $('dispatch').disabled = available <= 0 || !validAmt;
    };
    $('resource').onchange = preview;
    $('amount').oninput = preview;
    preview();
    if($('order-food')) $('order-food').onclick=()=>sendCommand('food_import',{tile:Number($('goods-gateway').value),amount:Number($('goods-amount').value)}).then(r=>toast(r.reason));
    if($('order-goods')) $('order-goods').onclick=()=>sendCommand('goods_import',{tile:Number($('goods-gateway').value),amount:Number($('goods-amount').value)}).then(r=>toast(r.reason));
    document.querySelectorAll('[data-cancel-import]').forEach(b=>b.onclick=()=>sendCommand('cancel_import',{value:Number(b.dataset.cancelImport)}).then(r=>toast(r.reason)));
    $('dispatch').onclick = () => sendCommand('dispatch', { to: $('destination').value, resource: $('resource').value, amount: Number($('amount').value) }).then(r => toast(r.reason));
  } else {
    $('panel-content').innerHTML = `<span class="eyebrow">FIELD NOTES</span><h2>Your city, step by step.</h2><div class="help"><ol><li>Start paused. Extend the west road from <b>(20, ${SIZE/2})</b>. Click tiles or drag; diagonals become connected right-angle paths.</li><li>Place a <b>Power plant</b>, <b>Water works</b> (includes sewage treatment) and a <b>farm</b> (Food) beside connected local roads. If using a <b>Well pump</b>, add separate <b>Sewage treatment</b>. <b>Solar farms</b> vary by season; provide enough backup power/storage and check City care for current generation, demand and shortfalls. Open <b>Zoning</b> and paint <b>Residential, Commercial and Industrial zones</b>. Developers build after demand, access and projected utility checks; construction takes two supported months after approval. Choose low/medium/high density limits and a 1×1, 3×3 or 5×5 brush. City guide and parcel inspection explain stalled development. The city pays zoning fees; developers fund construction. Manual R/C/I tools remain under <b>Direct build (legacy)</b>. Local roads include basic underground conduits (<b>24 power / 12 water / 12 sewer</b>) — once your town grows beyond 12 water/sewer demand, upgrade the street corridor using <b>Utilities → Water main / Sewer main / Power main</b> (60–120 capacity). Multi-cell venues, ports, airports and launch pads occupy <b>2×2 footprints</b> on level dry land.</li><li><b>Expressways:</b> Use Streets → Expressway ramp to connect local streets to highways. Merely touching a highway creates no entrance. A ramp can replace one entrance tile; it serves vehicles only, with no building frontage or automatic conduits. City guide shows access issues.</li><li><b>Rail, Buses, BRT & Ferries:</b> Lay track + two stations for rail/metro/LRT/tram (note: surface <b>Railway</b> & <b>LRT</b> can cross local roads on dry land (+$50 crossing works and $0.40/month), adding road/rail waits. Expressways and water cannot share surface crossings; use <b>Metro</b> beneath streets; <b>Street tram</b> embeds on local roads, bike avenues or bus lanes). For buses (under <b>Rail & Bus</b>), place a <b>Bus depot</b> and two <b>Bus stops</b> on clear land beside a connected local road network; upgrade streets to <b>Bus / BRT lanes</b> for faster, higher-reliability BRT corridors. Place two <b>Ferry terminals</b> beside the navigable river or a dug canal to open river ferry transit. <b>Immigration transfers:</b> a supplied transit link can bring arrivals from a gateway into road-disconnected housing/job districts. In <b>City guide</b>, expand <b>Stop order</b> to move stops earlier/later and compare round-trip time and headway. Services travel back along the reverse order. Fleet 0 stops onward bookings; restore it in City guide. Immigration boardings share line budgets with commuters and appear in the guide. Inspect a home to show its last arrival route, including gateway, stops and walking links.</li><li><b>Traffic congestion:</b> Open <b>Traffic</b> or the traffic map overlay to inspect car, bus/tram and sourced-lorry demand, road capacity and persistent monthly backlogs. Even empty operated buses use roads. Heavy lorries use three capacity units and travel slowly. Compare road capacities; protected BRT lanes reserve public capacity. Inspect jam switches safely to Inspect. Backlogs slow the next month’s routing, while individual vehicle/cargo waiting remains unfinished.</li><li><b>Walking & cycling paths:</b> In Streets, lay separate shared paths between local streets. People can walk or cycle through them, including across path bridges; cars, buses and lorries cannot. They add no conduits or building frontage. Clear existing roads or surface track first. Buildings still require local-road service access.</li><li><b>Commute planning:</b> Inspect housing and choose <b>Compare commutes</b> for live walking/transit, cycling and driving costs. Show a route, adjust service fares/fleets, then refresh. This preview compares shared job/seat capacity before other households claim it; monthly results can differ.</li><li><b>Factory storage:</b> Factories need reachable industrial workers at month start; new arrivals work next month. They hold 60 goods per density level and stop producing when full. Inspect a factory to see its live store, storage-only output ceiling before staffing and completed-month output held for lack of space. Connect shops, export gateways or freight collection to free space; production uses that space next month. Standby uses 25% utility demand and 10% industrial emissions; partial available storage scales between standby and full load. Existing excess stock is kept, and demolition salvages it as unlocated city goods.</li><li><b>Food:</b> Farm harvest needs reachable agricultural workers and stays at its source. Staff is allocated at month start; new arrivals enter production next month. Starting food is at the west border road; homes need road deliveries from a supplied farm or reachable reserve. City guide shows stock origins and household shortages. Isolated food cannot feed other districts. Removing a farm destroys its stored food. Farm storage currently has no capacity limit. Build a <b>Food store</b> beside a supplied road to collect farm surplus after meals (240 capacity, nominal 48/month intake scaled by logistics staffing at month start). It can feed homes during a farm-route cut, while stocked and serviced. Order food imports in Strategy through an outside road, cargo port or cargo airport. Imported food stays at that gateway and needs roads to homes; stores still collect farm surplus only. Food processors remain unfinished.</li><li><b>Goods and lorries:</b> City guide shows located factory/gateway stock, sourced road deliveries and unmet shop demand. Order paid, delayed goods imports in Strategy through an outside road, cargo port or cargo airport. Gold lorries are representative delivery samples, slower than cars. Road cargo currently completes within a month; Traffic shows monthly road queues and routing delays; individual vehicle/cargo queues remain unfinished.</li><li><b>Freight railway:</b> Under Rail & Bus, place two Freight terminals beside heavy railway and supplied roads. Put factories nearest the source terminal and shops nearest the receiver; lay a continuous railway between them. Advance months to load, travel and unload. City guide shows cargo, stored goods and rail-supplied sales. Broken track holds goods until repaired; demolition salvages stored and incoming goods.</li><li><b>Pollution meters:</b> Open <b>City care</b> to monitor separate <b>Air, Water, Soil (persistent) and Noise</b> meters (residential average/max AND site hotspots) plus separate <b>Carbon</b> accounting. Use pollution map overlays to inspect hotspots.</li><li><b>Labor, resentment & unrest:</b> City care reconciles total population, working age, labor force, not-in-labor-force, students, retired, sector employment and unemployment rate (unemployed ÷ labor force). Sustained unemployment, shortages, utility outages, civic service cuts, high taxes or severe pollution escalate grievances through <b>protest → strike → riot</b>. Fix root causes and fund training or relief to recover.</li><li><b>Tourism & venues:</b> Build <b>Hotels</b>, <b>Large malls</b>, <b>Expo centres</b>, <b>Concert halls</b> and <b>Designer landmarks</b>. Open <b>Tourism</b> to book or cancel expos/concerts and track visitors separately from residents.</li><li><b>Air, Sea & Space:</b> Build <b>Marinas</b>, <b>Passenger seaports</b> and <b>Cargo ports</b> along navigable water. Passenger seaports need water connected to the map edge; ships arrive in even-numbered months and processing continues monthly. City guide shows immigration queues and supported settlement. Build <b>Airports</b> and <b>Private jet terminals</b> on land, and a <b>Space R&D campus + Launch complex + Recovery pad</b> to research and adopt reusable rockets and compete against Harbor Orbital and Highland Launch in <b>Strategy</b>.</li><li><b>Terrain & landscaping:</b> Use <b>Terrain</b> tools (Raise, Lower, Flatten, Smooth, Canal/pond, Trees, Plaza) with adjustable brush size and earthworks previews. Steep slopes (>1 level) block building foundations and rail/road grades; dry-land cuts interrupt underground utilities.</li><li>Right-drag or WASD/arrows pans; scroll or +/− zooms. Click minimap to travel. <b>Esc</b> selects Inspect; <b>B</b> selects Bulldoze. The Go server owns all state, ticking, validation and durable saves.</li></ol><h3>Prototype boundaries</h3><p>${SIZE} × ${SIZE} total square-grid cells. Choose the next city’s map size beside New (128 × 128 up to 16384 × 16384; maps ≥ 1024 use sparse 32×32 chunks). Rendering uses automatic zoom-level granularity (High/Medium/Low) while the Go simulation remains authoritative and conserved. Lane-level traffic physics, rail signal blocks, full multi-city diplomatic warfare and calibrated physical environmental units remain unfinished requirements.</p><button id="recover" class="primary">Recover server autosave</button><button id="migrate">Import prior browser save</button><button id="reset" class="reset">Start a new city…</button></div>`;
    if ($('recover')) $('recover').onclick = () => sendCommand('recover').then(r => toast(r.reason));
    if ($('migrate')) $('migrate').onclick = () => {
      try {
        const raw = localStorage.getItem('civic-frontier-v1') || localStorage.getItem('civic-frontier-autosave-v1');
        if (!raw) return toast('No earlier browser save found.');
        sendCommand('import', { data: JSON.parse(raw) }).then(r => toast(r.reason));
      } catch {
        toast('The old browser save is invalid.');
      }
    };
    if ($('reset')) $('reset').onclick = resetCity;
  }
  restoreDrafts(focusState);
  document.querySelectorAll('[data-traffic-fleet]').forEach(b=>b.onclick=()=>focusTransitControls(b.dataset.trafficFleet));
  document.querySelectorAll('[data-traffic-order]').forEach(b=>b.onclick=()=>focusTransitControls(b.dataset.trafficOrder,true));
  document.querySelectorAll('[data-traffic-tile]').forEach(b=>b.onclick=()=>{setTool('inspect');selected=Number(b.dataset.trafficTile);camera={x:selected%SIZE+.5,y:Math.floor(selected/SIZE)+.5};$('overlay').value='traffic';userOverlay='traffic';autoOverlayActive=false;renderOverlayLegend();focusInspector();});
  document.querySelectorAll('details[data-disclosure]').forEach(d=>{d.open=openDisclosures.has(d.dataset.disclosure);});
  bindIncidentButtons();
  document.querySelectorAll('[data-utility-point]').forEach(button => {
    button.onclick = () => {
      selected = Number(button.dataset.utilityPoint);
      camera = { x: selected % SIZE + 0.5, y: Math.floor(selected / SIZE) + 0.5 };
      zoom = Math.max(24, zoom);
      $('overlay').value = button.dataset.utilityLayer;
      userOverlay = button.dataset.utilityLayer;
      autoOverlayActive = false;
      renderOverlayLegend();
      focusInspector();
    };
  });
}

function bindIncidentButtons() {
  document.querySelectorAll('[data-incident]').forEach(button => {
    button.onclick = () => {
      setTool('inspect');
      selected = Number(button.dataset.incident);
      camera = { x: selected % SIZE + 0.5, y: Math.floor(selected / SIZE) + 0.5 };
      focusInspector();
    };
  });
}

function bindLineButtons() {
  document.querySelectorAll('[data-show-line]').forEach(button => {
    button.onclick = () => {
      const id = button.dataset.showLine;
      if (focusedLine === id) {
        focusedLine = null;
        renderPanel();
        toast('Route highlight cleared.');
        return;
      }
      const line = analysis.lines.find(l => l.id === id);
      if (!line?.path.length) return;
      focusedLine = line.id;
      fitPath(line.path);
      renderPanel();
      toast('Line highlighted. Press Play to watch its vehicles.');
    };
  });
  document.querySelectorAll('[data-reorder-line]').forEach(button => {
    button.onclick=()=>{
      const id=button.dataset.reorderLine, line=analysis.lines.find(l=>l.id===id);
      if(!line)return;
      const stops=[...line.stations], from=Number(button.dataset.stopPosition), to=from+Number(button.dataset.direction);
      if(to<0||to>=stops.length)return;
      [stops[from],stops[to]]=[stops[to],stops[from]];
      sendCommand('line-order',{id,stops}).then(r=>toast(r.reason));
    };
  });
  document.querySelectorAll('[data-auto-order]').forEach(button=>{
    button.onclick=()=>sendCommand('line-order',{id:button.dataset.autoOrder,stops:[]}).then(r=>toast(r.reason));
  });
  document.querySelectorAll('[data-config="fleet"]').forEach(input=>input.addEventListener('input',()=>{
    const card=input.closest('.transit-card'), box=card?.querySelector('[data-fleet-pressure-result]');
    if(box)box.textContent='Fleet changed. Preview again before applying.';
  }));
  document.querySelectorAll('[data-preview-fleet]').forEach(button=>{
    button.onclick=async()=>{
      const id=button.dataset.previewFleet, card=button.closest('.transit-card');
      const fleet=Number(card.querySelector('[data-config="fleet"]').value);
      if(!Number.isInteger(fleet)||fleet<0||fleet>8)return toast('Fleet must be 0–8.');
      button.disabled=true;
      try{const preview=await readAPI('/api/fleet-pressure?id='+encodeURIComponent(id)+'&fleet='+fleet);fleetPressurePreviews.set(id,preview);renderPanel();}
      catch(error){toast(error.message);button.disabled=false;}
    };
  });
  document.querySelectorAll('[data-apply-line]').forEach(button => {
    button.onclick = () => {
      const id = button.dataset.applyLine;
      const inputs = [...document.querySelectorAll('[data-line-id]')].filter(i => i.dataset.lineId === id);
      const values = inputs.map(i => ({ field: i.dataset.config, value: Number(i.value) }));
      draftInputs.delete('line-fleet-' + id);
      draftInputs.delete('line-fare-' + id);
      inputs.forEach(i => (i.dataset.dirty = 'false'));
      if (values.some(({ field, value }) => !Number.isInteger(value) || value < 0 || value > (field === 'fleet' ? 8 : 10))) {
        renderPanel();
        return toast('Fleet must be 0–8 and fare $0–10.');
      }
      sendCommand('line', { id, fleet: values.find(v => v.field === 'fleet').value, fare: values.find(v => v.field === 'fare').value }).then(r => {
        if (r.ok) toast(r.reason);
        else renderPanel();
      });
    };
  });
}

function fleetPressureControls(line) {
  if(!['bus','brt','tram'].includes(line.mode))return '';
  const preview=fleetPressurePreviews.get(line.id);
  let text='<p class="description">Check the proposed Fleet value before Apply. Empty operated vehicles also use road capacity.</p>';
  if(preview){
    const proposed=Number(draftInputs.get('line-fleet-'+line.id)??line.fleet);
    const stale=preview.revision!==runtime.revision||preview.instance!==runtime.instance||preview.fleet!==proposed;
    if(stale)text+='<p class="warning-text">Preview is stale. Refresh for the current city and proposed fleet.</p>';
    if(!preview.ok)text+='<p>'+escHtml(preview.reason)+'</p>';
    else {
      text+=`<p><b>Proposed fleet: ${preview.fleet}</b><br>Each vehicle: ${preview.passesPerVehicle} modeled passes/month × ${preview.unitsPerPass} capacity units/pass per route visit.<br>${preview.overloadedCells?'Public fleets alone exceed capacity on '+preview.overloadedCells+' of '+preview.roadCells+' road cells.':'Public fleets fit the road budget on these '+preview.roadCells+' cells before other traffic.'}<br>Room for this service in the public-only budget: up to ${preview.maxFleet} vehicles (control range 0–8).</p>`;
      text+=preview.worst.map(cell=>`<div class="ledger">(${cell.tile%SIZE}, ${Math.floor(cell.tile/SIZE)}) · ${cell.visits} route visit(s)<br>This service ${trafficFmt(cell.units)} + other current public fleets ${trafficFmt(cell.otherPublicUnits)} units/month<br>Road budget ${trafficFmt(cell.capacity)} general + ${trafficFmt(cell.reserved)} public-only<br>Existing backlog: ${trafficFmt(cell.backlogUnits)} units (excluded from this scenario)</div>`).join('');
      text+='<p class="description">'+escHtml(preview.reason)+'</p>';
    }
  }
  return `<div class="fleet-pressure"><button data-preview-fleet="${escHtml(line.id)}">Preview road pressure</button><div data-fleet-pressure-result>${text}</div></div>`;
}

function lineStopOrderControls(line) {
  const name=escHtml(serviceLabel(line));
  return `<details data-disclosure="stop-order-${escHtml(line.id)}"><summary>Stop order · ${world.lineOrders?.[line.id]?'custom':'automatic'}</summary><p class="description">Outbound order; service returns in reverse. Move stops to change the route. New available stops append; missing stops are skipped. Changing which stops belong to a service may create a new service with automatic order.</p><ol>${line.stations.map((stop,i)=>`<li>(${stop%SIZE}, ${Math.floor(stop/SIZE)}) <button data-incident="${stop}">Inspect</button> <button aria-label="${name} stop ${i+1} earlier" data-reorder-line="${escHtml(line.id)}" data-stop-position="${i}" data-direction="-1" ${i===0?'disabled':''}>↑</button> <button aria-label="${name} stop ${i+1} later" data-reorder-line="${escHtml(line.id)}" data-stop-position="${i}" data-direction="1" ${i===line.stations.length-1?'disabled':''}>↓</button></li>`).join('')}</ol><button data-auto-order="${escHtml(line.id)}" ${world.lineOrders?.[line.id]?'':'disabled'}>Restore automatic order</button></details>`;
}

function fitPath(path) {
  if (!path?.length) return;
  let x0 = SIZE, x1 = 0, y0 = SIZE, y1 = 0;
  for (const i of path) {x0=Math.min(x0,i%SIZE);x1=Math.max(x1,i%SIZE);y0=Math.min(y0,Math.floor(i/SIZE));y1=Math.max(y1,Math.floor(i/SIZE));}
  const r = canvas.getBoundingClientRect();
  camera = {x:(x0+x1)/2+.5,y:(y0+y1)/2+.5};
  zoom = Math.max(5,Math.min(40,(r.width-100)/(x1-x0+5),(r.height-250)/(y1-y0+5)));
}
function commuteMarkup(home) {
  const p=commutePreview, matching=p?.home===home;
  const fresh=matching&&p.revision===runtime.revision&&p.instance===runtime.instance;
  const loading=previewPendingHome===home;
  let text=`<div class="commute-preview"><h3>Commute choices · live preview</h3><button id="compare-commute" ${loading?'disabled':''}>${loading?'Comparing…':matching?'Refresh commutes':'Compare commutes'}</button>`;
  if (!fresh) return text+`<p class="description">${matching?'Refresh to compare against the latest server snapshot.'+(paused?'':' Pause for a stable planning view.'):'Compare walking/public transit, cycling and driving to operational jobs.'}</p></div>`;
  text+=`<p class="description">${escHtml(p.reason)}<br>${p.residents} residents · ${p.workers} current workers</p>`;
  if (p.walkingPreferred&&analysis.lines.some(l=>l.fleet>0)) text+=`<p class="description">${p.choices.some(c=>c.forcedRide)?'Walking is chosen over transit in that comparison; a ride-required alternative is included below.':'No public-transit itinerary currently reaches jobs from this home. Check supplied stops and route connections.'}</p>`;
  text+=(p.choices||[]).map((c,i)=>{
    const names=(c.lines||[]).map(id=>{const l=analysis.lines.find(l=>l.id===id),st=l?.stations[0];return l?`${l.mode.toUpperCase()} via (${st%SIZE}, ${Math.floor(st/SIZE)})`:'Passenger service';}).join(' → ');
    return `<div class="ledger"><b>${i===0?'Preferred: ':''}${escHtml({walk:'Walking',bike:'Cycling',car:'Driving',transit:'Public transit'}[c.mode]||c.mode)}</b><br>${c.forcedRide?'Best itinerary requiring a ride.<br>':''}${c.minutes.toFixed(1)} min incl. walking/waiting · $${c.fare} one-way fare<br>Score ${c.score.toFixed(1)} · ${c.workerCapacity} shared worker places before allocation${names?'<br>'+escHtml(names):''}<br>Job access (${c.jobAccess%SIZE}, ${Math.floor(c.jobAccess/SIZE)})${c.pathTruncated?'<br>Map path limited to its first 2,048 points.':''}<button data-preview-route="${i}">${previewRoute===i?'Hide':'Show'} route</button></div>`;
  }).join('');
  return text+`<p class="description">${escHtml(p.limitations)}</p></div>`;
}
async function compareCommutes(home) {
  const request=++previewRequest;
  previewPendingHome=home;
  renderInspector();
  try {
    const p=await readAPI('/api/commute-preview?tile='+home);
    if (request===previewRequest) {commutePreview=p;previewRoute=null;}
  } catch(error) {if(request===previewRequest)toast(error.message);}
  finally {if(request===previewRequest){previewPendingHome=null;renderInspector();}}
}
function arrivalRouteMarkup(home) {
  const h=world.last.immigration?.homes[home];
  const journey=world.last.immigration?.journeys.find(j=>j.home===home);
  let text=h?.service?`<br><button data-traffic-fleet="${escHtml(h.service)}">Adjust onward service</button>`:'';
  if (!journey) return text+(h?.settled?'<br>Arrival itinerary is outside the displayed journey sample.':'');
  const showing=arrivalPreview?.home===home&&arrivalPreview.revision===runtime.revision&&arrivalPreview.instance===runtime.instance;
  const names=(journey.lines||[]).map(id=>{const line=analysis.lines.find(l=>l.id===id);return line?serviceLabel(line):id.split(':')[0].toUpperCase()+' (historical)';}).join(' → ');
  const stops=(journey.stops||[]).map(i=>`(${i%SIZE}, ${Math.floor(i/SIZE)})`).join(' → ');
  return text+`<div class="ledger"><b>Last arrival route · M${world.month}</b><br>Gateway (${journey.gateway%SIZE}, ${Math.floor(journey.gateway/SIZE)}) → home (${home%SIZE}, ${Math.floor(home/SIZE)})<br>${journey.people} people · ${escHtml(journey.mode||'car')}${names?'<br>'+escHtml(names):''}${stops?'<br>Stops: '+stops+'<br>Walking access and last-mile links are included.':''}<br>Historical allocation; current connections may differ.<button data-arrival-route="${home}">${showing?'Hide':'Show'} last arrival route</button></div>`;
}
function passengerGatewayInspector(anchor, selected) {
  const gateway = analysis.passengerGateways?.find(g => g.anchor === anchor || (g.kind === 'roadCheckpoint' && g.cells.includes(selected)));
  if (!gateway) return '';
  const name = gateway.kind === 'roadCheckpoint' ? 'Automatic road border checkpoint' : 'International passenger gateway';
  const previous = world.last.immigration?.gateways.find(g=>g.anchor===gateway.anchor && g.kind===gateway.kind);
  return `<br><b>${name}</b> · ${gateway.eligible ? 'physical access ready' : escHtml(gateway.reason)}<br>Nominal next month: ${gateway.arrivalCapacity} arrival seats · ${gateway.processingCapacity} processing places${gateway.nextArrivalMonth ? ' · next arrival M'+gateway.nextArrivalMonth : ''}${previous ? `<br>Last month: ${previous.boarded} reached gateway · ${previous.settled} settled · ${previous.waiting} queued` : ''}<br>Roads reach ${gateway.reachableHomes} home(s). New residents require processing, supported housing and a complete inland road or transit route. Road reach excludes additional homes accessible by transit.`;
}
function renderInspector() {
  if (selected === null) {
    $('inspector').textContent = 'Select a tile to understand its connections.';
    return;
  }
  const anchor = anchorOf(world, selected);
  const t = tileAt(world, anchor);
  const rawTile = tileAt(world, selected);
  const s = analysis.status.get(anchor);
  const isBridge = rawTile.terrain === 'water' && (rawTile.road || (rawTile.track && rawTile.track !== 'metro'));
  const zoneName={residential:'Residential',commercial:'Commercial',industrial:'Industrial'}[t.zone];
  const baseName = t.building ? TOOLS[t.building].name : t.zoneBuild ? `${zoneName} construction` : t.zone ? `${zoneName} zone (unbuilt)` : rawTile.road ? TOOLS[rawTile.road].name : rawTile.track ? TOOLS[rawTile.track].name : rawTile.surface ? ({ trees: 'Planted woodland', plaza: 'Public plaza', pond: 'Decorative pond (non-navigable)' }[rawTile.surface] || rawTile.surface) : rawTile.terrain === 'water' ? 'Navigable river / canal' : 'Open land';
  const name = !t.building && isBridge ? `${baseName} (Bridge)` : baseName;
  const line = analysis.lines.find(l => l.stations.includes(anchor));
  const layers = ['cable', 'pipe', 'sewer'].map(f => {
    const level = utilityLevel(rawTile, f);
    const capacity = level ? (f === 'cable' ? (level === 1 ? 24 : 120) : (level === 1 ? 12 : 60)) : 0;
    const roadHint = !level && t.building && s?.road ? ' (via adjacent road)' : '';
    return `${f}: ${level ? (level === 1 ? 'local' : 'main') + ' · ' + (analysis.utilities.networkUsage[f].get(selected) || 0).toFixed(1) + ' / ' + capacity : 'none' + roadHint}`;
  }).join('<br>');
  const c = world.last.civic?.coverage[anchor], movement = world.last.populationChange?.homes[anchor];
  const poll = analysis.pollution?.tiles.get(selected);
  const elev = tileElevation(rawTile);
  const unrestEv = world.last.labor?.activeEvent;
  const bookedEv = analysis.tourism?.upcomingEvents?.find(ev => ev.venueTile === anchor && ev.month === world.month + 1);
  const eventCost = t.building === 'expo' ? 400 : 280;
  const soilStatus = poll?.soilRising ? ' · Soil rising (active emitter)' : poll?.recoveryMonths ? ` · Soil recovery ~${poll.recoveryMonths} mo` : '';
  let statusLine = '';
  if (s) {
    const suspendedStation = line && line.fleet === 0;
    let statusText = suspendedStation ? 'Service suspended (0 vehicles — raise Fleet in City guide)' : s.reason;
    let isWarn = !s.active || suspendedStation;
    if(s.active&&t.building==='farm')statusText='Services ready for farming; delivery routes are separate.';
    if(s.active&&t.building==='foodStore')statusText='Services ready for storage; intake worker access is separate.';
    if(s.active&&t.building==='lab')statusText='Services ready for research; worker access is separate.';
    const unmet=world.last.goodsLogistics?.unmetBySite?.[anchor]||0;
    if(s.active&&unmet) {statusText=`Utilities ready; ${fmt(unmet)} goods unmet last month`;isWarn=true;}
    const factory=t.building==='factory'?analysis.factories?.[anchor]:null;
    if(s.active&&factory&&factory.next<factory.nominal) {statusText='Services ready; '+factory.reason;isWarn=true;}
    const freightReason=t.building==='freightTerminal'?analysis.freight?.terminals.find(f=>f.tile===anchor)?.reason:null;
    if(s.active&&freightReason&&freightReason!=='Operational') {statusText='Utilities ready; freight: '+freightReason;isWarn=true;}
    statusLine = '<br>' + (['farm','foodStore','lab'].includes(t.building)?'Local road frontage: ':'Road: ') + (s.road ? 'connected' : 'missing') + ' · Power: ' + (s.power ? 'yes' : 'no') + ' · Water: ' + (s.water ? 'yes' : 'no') + ' · Sewer: ' + (s.sewageDemand <= 1e-6 ? 'no demand' : s.sewer ? 'yes' : 'no') + '<br><span class="' + (isWarn ? 'warning-text' : '') + '">' + (isWarn ? '! ' : '✓ ') + escHtml(statusText) + '</span>';
  }
  let outputLine = '';
  if (s && (s.powerOutput > 0 || s.waterOutput > 0 || s.sewageOutput > 0)) {
    const parts = [];
    if (s.powerOutput > 0) parts.push(`Generating ${s.powerOutput.toFixed(1)} power/mo` + (t.building === 'solar' ? ` (month ${(world.month % 12) + 1}/12 cycle)` : ''));
    if (s.waterOutput > 0) parts.push(`Pumping ${s.waterOutput.toFixed(1)} water/mo`);
    if (s.sewageOutput > 0) parts.push(`Treating up to ${s.sewageOutput.toFixed(1)} sewage/mo`);
    outputLine = '<br>' + parts.join(' · ');
  }
  let isolatedHomeNote = '';
  if (t.building === 'home' && s?.active && s.component >= 0) {
    const grp = analysis.groups[s.component];
    const hasTransitOnComp = analysis.lines.some(l => l.fleet > 0 && l.stations.some(st => analysis.status.get(st)?.component === s.component));
    if (grp && grp.jobs === 0 && !hasTransitOnComp) {
      isolatedHomeNote = '<br><span class="warning-text">! Isolated road network (0 reachable jobs) — connect to jobs or transit so residents move in.</span>';
    }
  }
  $('inspector').innerHTML = `<b>${escHtml(name)}</b> · (${selected % SIZE}, ${Math.floor(selected / SIZE)}) · Elev ${elev}` +
    (t.building==='foodStore'?foodInspector(anchor):'') +
    (rawTile.partOf ? ` (part of ${anchor % SIZE}, ${Math.floor(anchor / SIZE)})` : '') +
    (isBridge ? '<br>Bridge over navigable waterway (ferries pass beneath)' : '') +
    (isLevelCrossing(rawTile) ? '<br>Level crossing: +$0.40/month · road wait 1.5 min · rail wait 0.75 min · freight uses 4 extra movement units. Bulldoze removes track first, retaining the road.' : '') +
    (rawTile.surface ? `<br>Surface: ${rawTile.surface === 'pond' ? 'Decorative pond (not a reservoir)' : escHtml(rawTile.surface)}` : '') +
    (rawTile.track ? '<br>Track: ' + escHtml(TOOLS[rawTile.track].name) : '') +
    (rawTile.road === 'sharedPath' ? '<br>Walking & cycling path: no motor traffic, frontage or automatic conduits.' : rawTile.road ? '<br>Street: ' + escHtml(TOOLS[rawTile.road].name) + '<br>Freight load · last month: ' + fmt((world.last.goodsLogistics?.roadPasses?.[selected]||0)+(world.last.foodLogistics?.roadPasses?.[selected]||0)) + ' lorry-pass equivalents (6 goods or food/load, includes return)' : '') +
    (rawTile.road === 'ramp' ? '<br>' + escHtml(analysis.highways?.ramps.find(r => r.tile === selected)?.reason || 'Ramp: connect a local street and an expressway') : rawTile.road === 'highway' ? '<br>Expressway: local streets connect only through ramp tiles; no building frontage.' : '') +
    statusLine + outputLine + isolatedHomeNote +
    (world.last.immigration?.homes[anchor] ? `<br>Immigration · last month: ${world.last.immigration.homes[anchor].settled} settled · ${world.last.immigration.homes[anchor].waiting} queued${world.last.immigration.homes[anchor].reason ? '<br>'+escHtml(world.last.immigration.homes[anchor].reason) : ''}` : '') +
    trafficInspector(selected) +
    passengerGatewayInspector(anchor, selected) +
    zoningInspector(anchor) +
    goodsInspector(anchor) +
    (t.building==='foodStore'?'':foodInspector(anchor)) +
    researchInspector(anchor) +
    (t.building === 'freightTerminal' ? `<br>Freight store: ${fmt(t.cargoGoods || 0)} / 48 goods · 12 goods/month handling` : '') +
    `<br>${layers}` +
    (s ? `<br>Power ${s.powerDelivered.toFixed(2)} / ${s.powerDemand.toFixed(2)} · Water ${s.waterDelivered.toFixed(2)} / ${s.waterDemand.toFixed(2)}<br>Sewage ${s.sewageTreated.toFixed(2)} / ${s.sewageDemand.toFixed(2)}` : '') +
    (poll ? `<br>Pollution (live): Air ${poll.air} · Water ${poll.water} · Soil ${poll.soil} · Noise ${poll.noise}` + (poll.causes?.length ? `<br>Sources: ${poll.causes.map(escHtml).join(', ')}` : '') + soilStatus : '') +
    (unrestEv && unrestEv.location === anchor ? `<br><span class="warning-text">! Active ${escHtml(unrestEv.stage)}: ${(unrestEv.causes || []).map(escHtml).join(', ')}</span>` : '') +
    (t.building === 'battery' ? '<br>Stored energy: ' + (t.energy || 0).toFixed(1) + ' / 24' : '') +
    (t.building === 'tank' ? '<br>Stored water: ' + (t.storedWater || 0).toFixed(1) + ' / 24' : '') +
    (movement ? '<br>Last-month arrivals: ' + movement.arrived + ' · departures: ' + movement.departed + ' · displaced: ' + movement.displaced + '<br>' + Object.entries(movement.causes).map(([cause, n]) => escHtml(cause) + ': ' + n).join(' · ') : '') +
    (c ? '<br>Last-month students: ' + c.students + '/' + c.children + ' · Police ' + Math.round(c.police * 100) + '% · Fire ' + Math.round(c.fire * 100) + '%' : '') +
    (t.building === 'home' ? '<br>Education: ' + (t.education || 0).toFixed(1) + (t.fire ? ' · FIRE: ' + t.fire + '/3 unresolved updates' : '') : '') +
    (line ? '<br>Passenger service: ' + (line.fleet ? line.fleet + (line.fleet === 1 ? ' vehicle · ' : ' vehicles · ') + line.headway.toFixed(1) + ' min headway' : 'suspended (0 vehicles)') : '') +
    (t.building === 'home' ? '<br>Residents: ' + t.pop + (world.last.transport?.journeys.find(j => j.home === anchor) ? '<br>Last commute: ' + escHtml(world.last.transport.journeys.find(j => j.home === anchor).mode) : '') : '') +
    (t.building === 'home' ? arrivalRouteMarkup(anchor) + commuteMarkup(anchor) : '') +
    ((t.building === 'expo' || t.building === 'concert') && s?.active ? `<div class="inline-actions">${bookedEv ? `<button disabled>Booked for M${world.month + 1}</button><button id="insp-cancel-event">Cancel (50% refund)</button>` : `<button id="insp-book-event">Schedule ${t.building} ($${eventCost})</button>`}</div>` : '');
  document.querySelectorAll('[data-traffic-fleet]').forEach(b=>b.onclick=()=>focusTransitControls(b.dataset.trafficFleet));
  document.querySelectorAll('[data-traffic-order]').forEach(b=>b.onclick=()=>focusTransitControls(b.dataset.trafficOrder,true));
  bindIncidentButtons();
  document.querySelectorAll('[data-arrival-route]').forEach(b=>b.onclick=()=>{
    const home=Number(b.dataset.arrivalRoute),journey=world.last.immigration?.journeys.find(j=>j.home===home);if(!journey)return;
    const wasShown=arrivalPreview?.home===home&&arrivalPreview.revision===runtime.revision&&arrivalPreview.instance===runtime.instance;
    arrivalPreview=wasShown?null:{home,revision:runtime.revision,instance:runtime.instance,journey};
    if(arrivalPreview){setTool('inspect');previewRoute=null;focusedLine=null;fitPath([...journey.path,journey.gateway,home,...(journey.stops||[])]);}
    renderInspector();
  });
  if ($('compare-commute')) $('compare-commute').onclick=()=>compareCommutes(anchor);
  document.querySelectorAll('[data-preview-route]').forEach(b=>b.onclick=()=>{
    const index=Number(b.dataset.previewRoute);
    if (commutePreview?.revision!==runtime.revision||commutePreview?.instance!==runtime.instance) return renderInspector();
    arrivalPreview=null;
    previewRoute=previewRoute===index?null:index;
    if(previewRoute!==null){setTool('inspect');fitPath(commutePreview.choices[index].path);}
    renderInspector();
  });
  if ($('insp-book-event')) {
    $('insp-book-event').onclick = () => sendCommand('event', { tile: anchor }).then(r => toast(r.reason));
  }
  if ($('insp-cancel-event') && bookedEv) {
    $('insp-cancel-event').onclick = () => sendCommand('cancel_event', { value: bookedEv.id }).then(r => toast(r.reason));
  }
}

function isNoOpTile(x, y, kind) {
  const t = at(world, x, y);
  const def = TOOLS[kind];
  if (!t || !def) return false;
  if(def.kind==='zone')return t.zone===def.field&&t.density===Number($('zone-density').value);
  if(def.kind==='dezone')return !t.zone;
  if (def.kind === 'road') return t.road === kind;
  if (def.kind === 'track') return t.track === kind;
  if (def.kind === 'utility') return utilityLevel(t, def.field) === 2;
  if (def.kind === 'erase') return utilityLevel(t, def.field) === 0;
  return false;
}

async function action(x, y, silent = false) {
  const tile = at(world, x, y);
  if (!tile) return;
  selected = y * SIZE + x;
  $('tile-x').value = x;
  $('tile-y').value = y;
  if (tool === 'inspect') {
    focusInspector();
    return;
  }
  if (isTerrainTool(tool)) {
    const result = await sendCommand('terrain', { x, y, radius: terrainRadius, tool, targetElevation: terrainTarget });
    if (!silent) toast(result.reason);
    return;
  }
  const placements=[];const radius=['zone','dezone'].includes(TOOLS[tool].kind)?Math.floor(Number($('zone-brush').value)/2):0;
  for(let dy=-radius;dy<=radius;dy++)for(let dx=-radius;dx<=radius;dx++)if(at(world,x+dx,y+dy)&&!isNoOpTile(x+dx,y+dy,tool))placements.push({x:x+dx,y:y+dy,tool});
  if(!placements.length)return;
  const result = await sendCommand('build', { placements,density:Number($('zone-density').value) });
  if (result.ok) dragBuiltCount++;
  if (!silent) toast(result.reason);
}

function screenTile(e) {
  const r = canvas.getBoundingClientRect();
  return { x: Math.floor((e.clientX - r.left - r.width / 2) / zoom + camera.x), y: Math.floor((e.clientY - r.top - r.height / 2) / zoom + camera.y) };
}
function stroke(to) {
  if (lastCell && lastCell.x === to.x && lastCell.y === to.y) return;
  if (isTerrainTool(tool)) {
    lastCell = to;
    sendCommand('terrain', { x: to.x, y: to.y, radius: terrainRadius, tool, targetElevation: terrainTarget }).then(r => { if (r.ok) toast(r.reason); });
    return;
  }
  const placements = [];
  const seen=new Set(),radius=['zone','dezone'].includes(TOOLS[tool].kind)?Math.floor(Number($('zone-brush').value)/2):0;
  const pushIfNeeded = (px, py) => {
    for(let dy=-radius;dy<=radius;dy++)for(let dx=-radius;dx<=radius;dx++){const x=px+dx,y=py+dy,key=y*SIZE+x;if(at(world,x,y)&&!seen.has(key)&&!isNoOpTile(x,y,tool)){seen.add(key);placements.push({x,y,tool});}}
  };
  if (!lastCell) {
    pushIfNeeded(to.x, to.y);
  } else {
    let { x, y } = lastCell;
    while (x !== to.x) {
      x += Math.sign(to.x - x);
      pushIfNeeded(x, y);
    }
    while (y !== to.y) {
      y += Math.sign(to.y - y);
      pushIfNeeded(x, y);
    }
  }
  lastCell = to;
  if (placements.length) {
    for(let offset=0;offset<placements.length;offset+=512)sendCommand('build', { placements:placements.slice(offset,offset+512),density:Number($('zone-density').value) }).then(r => {
      if (r.ok) {
        dragBuiltCount += placements.length;
        toast(r.reason);
      }
    });
  }
}

canvas.oncontextmenu = e => e.preventDefault();
canvas.onpointerdown = e => {
  canvas.focus();
  canvas.setPointerCapture(e.pointerId);
  drag = { x: e.clientX, y: e.clientY, pan: e.button === 2 || e.button === 1 || e.shiftKey };
  dragStartedNoOp = false;
  dragBuiltCount = 0;
  if (!drag.pan) {
    const p = screenTile(e);
    if (at(world, p.x, p.y) && isNoOpTile(p.x, p.y, tool)) {
      // Allow dragging smoothly from an existing road/track/utility without immediately flashing "Already built."
      dragStartedNoOp = true;
      selected = p.y * SIZE + p.x;
      $('tile-x').value = p.x;
      $('tile-y').value = p.y;
      renderInspector();
    } else {
      action(p.x, p.y);
    }
    lastCell = p;
  }
};
canvas.onpointermove = e => {
  hover = screenTile(e);
  if (isTerrainTool(tool) && hover) fetchTerrainPreview(hover.x, hover.y);
  else updateToolInfo();
  if (!drag) return;
  if (drag.pan) {
    camera.x -= (e.clientX - drag.x) / zoom;
    camera.y -= (e.clientY - drag.y) / zoom;
    clampCamera();
    drag.x = e.clientX;
    drag.y = e.clientY;
  } else if (tool !== 'inspect') {
    stroke(hover);
  }
};
canvas.onpointerup = canvas.onpointercancel = () => {
  if (dragStartedNoOp && dragBuiltCount === 0 && lastCell && at(world, lastCell.x, lastCell.y)) {
    toast(TOOLS[tool]?.kind === 'utility' || TOOLS[tool]?.kind === 'erase' ? 'Utility layer already has that level.' : 'Already built.');
  }
  drag = null;
  lastCell = null;
  dragStartedNoOp = false;
};
canvas.onpointerleave = () => { hover = null; updateToolInfo(); };
function minZoomLevel(r=canvas.getBoundingClientRect()) {
  if (SIZE <= 128) return 5;
  const fit = Math.min(r.width || 800, r.height || 600) / SIZE * 0.92;
  const floor = SIZE >= 1024 ? 0.03 : 1.0;
  return Math.max(floor, Math.min(5, fit));
}
canvas.addEventListener('wheel', e => {
  e.preventDefault();
  zoom = Math.max(minZoomLevel(), Math.min(55, zoom * (e.deltaY > 0 ? 0.9 : 1.1)));
}, { passive: false });
function clampCamera(r=canvas.getBoundingClientRect()) {
  const halfWidth=Math.min(SIZE/2,r.width/zoom/2),halfHeight=Math.min(SIZE/2,r.height/zoom/2);
  camera.x=Math.max(halfWidth,Math.min(SIZE-halfWidth,camera.x));
  camera.y=Math.max(halfHeight,Math.min(SIZE-halfHeight,camera.y));
}
mini.onclick = e => {
  const r = mini.getBoundingClientRect();
  camera.x = (e.clientX - r.left) / r.width * SIZE;
  camera.y = (e.clientY - r.top) / r.height * SIZE;
};
$('home-view').onclick = () => { camera = { x: 22, y: SIZE/2 }; zoom = 23; };
$('zoom-in').onclick = () => (zoom = Math.min(55, zoom * 1.2));
$('zoom-out').onclick = () => (zoom = Math.max(minZoomLevel(), zoom / 1.2));
function parseCoords() {
  const sx = $('tile-x').value.trim(), sy = $('tile-y').value.trim();
  if (sx === '' || sy === '') return null;
  const x = Number(sx), y = Number(sy);
  if (!Number.isInteger(x) || !Number.isInteger(y) || !at(world, x, y)) return null;
  return { x, y };
}
$('place').onclick = () => {
  const c = parseCoords();
  if (!c) return toast(`Enter whole-number coordinates from 0 to ${SIZE-1}.`);
  action(c.x, c.y);
};
$('go').onclick = () => {
  const c = parseCoords();
  if (!c) return toast(`Enter whole-number coordinates from 0 to ${SIZE-1}.`);
  camera = { x: c.x + 0.5, y: c.y + 0.5 };
  selected = c.y * SIZE + c.x;
  focusInspector();
};
function resetCity() {
  if (confirm('Start a new server city? This replaces the live city for all connected views. The manual checkpoint is retained.')) {
    sendCommand('reset', {mapSize:Number($('new-map-size').value)}).then(r => {
      if (r.ok) {
        selected = null;
        focusedLine = null;
        draftInputs.clear();
        camera = { x: 22, y: SIZE/2 };
        toast(r.reason);
      }
    });
  }
}
if ($('new-city')) $('new-city').onclick = resetCity;
const fileLabel = document.querySelector('.file-button');
if (fileLabel) {
  fileLabel.onkeydown = e => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      $('import').click();
    }
  };
}
$('save').onclick = () => sendCommand('save').then(r => toast(r.reason));
$('load').onclick = () => sendCommand('load').then(r => toast(r.reason));
$('export').onclick = () => {
  const link = document.createElement('a');
  link.href = '/api/export';
  link.download = 'civic-frontier.json';
  link.click();
  toast('Exporting the server city as JSON.');
};
$('import').onchange = async e => {
  try {
    const file = e.target.files[0];
    if (!file) return;
    if (file.size > 12000000) throw Error('Save file is too large.');
    const data = JSON.parse(await file.text());
    const result = await sendCommand('import', { data });
    toast(result.reason);
  } catch (error) {
    toast('Import failed: ' + error.message);
  }
  e.target.value = '';
};
function syncPlay() {
  $('pause').textContent = paused ? '▶ Play' : 'Ⅱ Pause';
  $('pause').setAttribute('aria-label', paused ? 'Play simulation' : 'Pause simulation');
}
$('pause').onclick = () => sendCommand('run', { paused: !runtime.paused });
$('speed').onchange = e => sendCommand('speed', { speed: Number(e.target.value) });
$('step').onclick = () => { clearToast(); sendCommand('step'); };
document.querySelectorAll('[data-panel]').forEach(b => {
  b.onclick = () => {
    panel = b.dataset.panel;
    document.querySelectorAll('[data-panel]').forEach(t => t.classList.toggle('selected', t === b));
    renderPanel();
  };
});
window.addEventListener('keydown', e => {
  if (['INPUT', 'SELECT', 'TEXTAREA'].includes(document.activeElement.tagName)) return;
  const k = e.key.toLowerCase();
  if (['w', 'a', 's', 'd', 'b', 'arrowup', 'arrowdown', 'arrowleft', 'arrowright', 'escape'].includes(k)) {
    e.preventDefault();
    if (k === 'escape') setTool('inspect');
    if (k === 'b') setTool('bulldoze');
    if (k === 'w' || k === 'arrowup') camera.y -= 3;
    if (k === 's' || k === 'arrowdown') camera.y += 3;
    if (k === 'a' || k === 'arrowleft') camera.x -= 3;
    if (k === 'd' || k === 'arrowright') camera.x += 3;
    clampCamera();
  }
});

function drawChart() {
  const el = $('chart');
  if (!el) return;
  const c = el.getContext('2d');
  const h = world.history;
  if (h.length < 2) return;
  c.strokeStyle = '#d8ea9a';
  c.lineWidth = 2;
  c.beginPath();
  const max = Math.max(20, ...h.map(p => p.population));
  h.forEach((p, i) => {
    const x = i / (h.length - 1) * 240;
    const y = 50 - p.population / max * 42;
    i ? c.lineTo(x, y) : c.moveTo(x, y);
  });
  c.stroke();
}

function baseTileColorHex(t) {
  const anchor = t.partOf ? tileAt(world, t.partOf - 1) : t;
  if (anchor.building) return t.abandoned ? '#777f7d' : (TOOLS[anchor.building]?.color || '#b8c4a6');
  if (t.road) return t.road === 'sharedPath' ? '#95c488' : t.road === 'highway' ? '#485565' : '#3f4b46';
  if (t.track) return TOOLS[t.track]?.color || '#e8b56a';
  if (t.terrain === 'water') return '#507d8c';
  if (t.surface === 'pond') return '#5f9db0';
  if (t.surface === 'trees') return '#4d7c52';
  if (t.surface === 'plaza') return '#c2b99b';
  if (t.zone) return TOOLS['zone' + t.zone[0].toUpperCase() + t.zone.slice(1)]?.color || '#7f9872';
  if (t.elevation > 0) return ['#96ac7e', '#a3b584', '#b0bc8a', '#bec392', '#cabf9a', '#d4c8a6'][Math.min(5, t.elevation - 1)];
  return '#7f9872';
}

function tileOverviewPriority(t) {
  if (t.fire) return 5;
  if (t.building || t.partOf) return 4;
  if (t.road || t.track) return 3;
  if (t.zone || t.surface) return 2;
  return 1;
}

function fillSparseOverviewBackground(buf, ov, landDef, waterDef) {
  const scale = SIZE / ov;
  const s = SIZE / 128;
  for (let oy = 0; oy < ov; oy++) {
    const wy = oy * scale + scale * 0.5;
    const wave = Math.sin(wy / 12) * 5;
    const w0 = Math.max(0, Math.floor((94 * s + wave) / scale));
    const w1 = Math.min(ov, Math.ceil((102 * s + wave) / scale));
    const row = oy * ov;
    buf.fill(landDef, row, row + ov);
    if (w1 > w0) buf.fill(waterDef, row + w0, row + w1);
  }
}

function overlayTileColor(i, t, overlay, baseColor, isPoll, isUtil, isCov) {
  let c = baseColor;
  if (overlay === 'roads' && t.road) {
    const g = analysis.groups[roadLabelAt(analysis, i)];
    c = blendU32(c, g?.external ? '#8fef9e' : '#f6ae6a', 0.55);
  } else if (overlay === 'services' && t.building) {
    const s = analysis.status.get(i);
    if (s) c = blendU32(c, s.active ? '#58d68d' : '#ff6b5a', 0.65);
  } else if (overlay === 'traffic' && t.road) {
    const b = analysis.traffic?.roads?.[i], queued = trafficUnits(b?.queue);
    c = blendU32(c, queued > 0 ? '#e45e4c' : b?.ratio > .7 ? '#edb95d' : '#58c592', 0.65);
  } else if (isUtil && utilityLevel(t, overlay)) {
    c = blendU32(c, TOOLS[overlay].color, utilityLevel(t, overlay) === 2 ? 0.85 : 0.55);
  } else if (isCov && t.building === 'home' && t.pop > 0) {
    const cov = world.last.civic?.coverage[i];
    const ok = cov && (overlay === 'schoolCoverage' ? cov.students >= cov.children : overlay === 'policeCoverage' ? cov.police >= 0.75 : overlay === 'fireCoverage' ? cov.fire >= 0.75 : cov.police >= 0.75 && cov.fire >= 0.75);
    c = blendU32(c, ok ? '#58d68d' : '#f08c5c', 0.65);
  } else if (isPoll && analysis.pollution) {
    const exp = analysis.pollution.tiles.get(i);
    if (exp) {
      const val = overlay === 'airPollution' ? exp.air : overlay === 'waterPollution' ? exp.water : overlay === 'soilPollution' ? exp.soil : exp.noise;
      if (val >= 50) c = blendU32(c, '#e24c44', 0.62);
      else if (val >= 25) c = blendU32(c, '#ed924a', 0.48);
      else if (val >= 5) c = blendU32(c, '#e8d068', 0.34);
    }
  } else if (overlay === 'elevation' && t.terrain !== 'water') {
    const elev = tileElevation(t);
    const x = i % SIZE, y = Math.floor(i / SIZE);
    const steep = (x > 0 && Math.abs(tileElevation(tileAt(world, i - 1)) - elev) > 1) ||
      (x + 1 < SIZE && Math.abs(tileElevation(tileAt(world, i + 1)) - elev) > 1) ||
      (y > 0 && Math.abs(tileElevation(tileAt(world, i - SIZE)) - elev) > 1) ||
      (y + 1 < SIZE && Math.abs(tileElevation(tileAt(world, i + SIZE)) - elev) > 1);
    if (steep) c = blendU32(c, '#e8604c', 0.55);
  }
  if (t.fire) c = colorU32('#ff5233');
  return c;
}

// Fast pixel-buffer minimap & overview renderer (~1–2 ms from 128x128 all the way to 16384x16384!).
function drawMini() {
  overviewKey = '';
  const ov = overviewDim(SIZE);
  if (overviewCache.width !== ov || overviewCache.height !== ov) {
    overviewCache.width = ov;
    overviewCache.height = ov;
  }
  const img = occ.createImageData(ov, ov);
  const buf = new Uint32Array(img.data.buffer);
  const landDef = colorU32('#7f9872');
  const waterDef = colorU32('#507d8c');
  if (world._sparse) {
    fillSparseOverviewBackground(buf, ov, landDef, waterDef);
    const prio = new Uint8Array(ov * ov);
    const scale = SIZE / ov;
    for (const [i, t] of world._sparse) {
      const p = tileOverviewPriority(t);
      const ox = Math.min(ov - 1, Math.floor((i % SIZE) / scale));
      const oy = Math.min(ov - 1, Math.floor(Math.floor(i / SIZE) / scale));
      const pos = oy * ov + ox;
      if (p >= prio[pos]) {
        prio[pos] = p;
        buf[pos] = colorU32(baseTileColorHex(t));
      }
    }
  } else {
    const tiles = world.tiles;
    for (let i = 0; i < tiles.length; i++) {
      const t = tiles[i];
      if (t.terrain === 'water' || t.road || t.track || t.building || t.partOf || t.elevation > 0 || t.surface || t.zone) {
        buf[i] = colorU32(baseTileColorHex(t));
      } else {
        buf[i] = landDef;
      }
    }
  }
  occ.putImageData(img, 0, 0);
  mcc.imageSmoothingEnabled = false;
  mcc.clearRect(0, 0, miniCache.width, miniCache.height);
  mcc.drawImage(overviewCache, 0, 0, miniCache.width, miniCache.height);
}

function ensureOverview(overlay) {
  const key = `${runtime.revision}:${SIZE}:${overlay}`;
  if (overviewKey === key) return;
  overviewKey = key;
  const ov = overviewDim(SIZE);
  if (overviewCache.width !== ov || overviewCache.height !== ov) {
    overviewCache.width = ov;
    overviewCache.height = ov;
  }
  const img = occ.createImageData(ov, ov);
  const buf = new Uint32Array(img.data.buffer);
  const landDef = colorU32('#879f79');
  const waterDef = colorU32('#507d8c');
  const isPoll = overlay.endsWith('Pollution');
  const isUtil = overlay === 'cable' || overlay === 'pipe' || overlay === 'sewer';
  const isCov = overlay === 'schoolCoverage' || overlay === 'policeCoverage' || overlay === 'fireCoverage' || overlay === 'safetyCoverage';
  if (world._sparse) {
    fillSparseOverviewBackground(buf, ov, landDef, waterDef);
    const prio = new Uint8Array(ov * ov);
    const scale = SIZE / ov;
    for (const [i, t] of world._sparse) {
      const p = tileOverviewPriority(t);
      const ox = Math.min(ov - 1, Math.floor((i % SIZE) / scale));
      const oy = Math.min(ov - 1, Math.floor(Math.floor(i / SIZE) / scale));
      const pos = oy * ov + ox;
      if (p >= prio[pos]) {
        prio[pos] = p;
        const base = (t.terrain === 'water' || t.road || t.track || t.building || t.partOf || t.elevation > 0 || t.surface || t.zone)
          ? colorU32(baseTileColorHex(t))
          : landDef;
        buf[pos] = overlayTileColor(i, t, overlay, base, isPoll, isUtil, isCov);
      }
    }
    if (isPoll && analysis.pollution) {
      for (const [i, exp] of analysis.pollution.tiles) {
        const val = overlay === 'airPollution' ? exp.air : overlay === 'waterPollution' ? exp.water : overlay === 'soilPollution' ? exp.soil : exp.noise;
        if (val < 5) continue;
        const ox = Math.min(ov - 1, Math.floor((i % SIZE) / scale));
        const oy = Math.min(ov - 1, Math.floor(Math.floor(i / SIZE) / scale));
        const pos = oy * ov + ox;
        if (val >= 50) buf[pos] = blendU32(buf[pos], '#e24c44', 0.62);
        else if (val >= 25) buf[pos] = blendU32(buf[pos], '#ed924a', 0.48);
        else buf[pos] = blendU32(buf[pos], '#e8d068', 0.34);
      }
    }
  } else {
    const tiles = world.tiles;
    for (let i = 0; i < tiles.length; i++) {
      const t = tiles[i];
      const base = (t.terrain === 'water' || t.road || t.track || t.building || t.partOf || t.elevation > 0 || t.surface || t.zone)
        ? colorU32(baseTileColorHex(t))
        : landDef;
      buf[i] = overlayTileColor(i, t, overlay, base, isPoll, isUtil, isCov);
    }
  }
  occ.putImageData(img, 0, 0);
}

function activeGranularity() {
  const mode = $('granularity')?.value || 'auto';
  if (mode !== 'auto') return mode;
  if (zoom >= 8) return 'high';
  if (zoom >= 3.5) return 'medium';
  return 'low';
}

function landColor(elev, n) {
  if (elev <= 0) return ['#879f79', '#8ba27e', '#8ba47c', '#91a782'][n % 4];
  const shades = ['#96ac7e', '#a3b584', '#b0bc8a', '#bec392', '#cabf9a', '#d4c8a6'];
  return shades[Math.min(shades.length - 1, elev - 1)];
}

function pollutionTint(val) {
  if (val < 5) return null;
  if (val < 25) return 'rgba(232,208,104,0.30)';
  if (val < 50) return 'rgba(237,146,74,0.45)';
  return 'rgba(226,76,68,0.58)';
}

function drawMultiCellDetail(kind, px, py, wPx, hPx) {
  const pad = wPx * 0.08;
  const ix = px + pad, iy = py + pad, iw = wPx - pad * 2.2, ih = hPx - pad * 2.2;
  if (kind === 'airport' || kind === 'cargoAirport') {
    ctx.fillStyle = '#3c4a52';
    ctx.fillRect(ix + iw * 0.08, iy + ih * 0.56, iw * 0.84, ih * 0.24);
    ctx.strokeStyle = '#edf2ea';
    ctx.lineWidth = 1.2;
    ctx.setLineDash([4, 3]);
    ctx.beginPath(); ctx.moveTo(ix + iw * 0.12, iy + ih * 0.68); ctx.lineTo(ix + iw * 0.88, iy + ih * 0.68); ctx.stroke();
    ctx.setLineDash([]);
  } else if (kind === 'launchComplex' || kind === 'recoveryPad') {
    ctx.strokeStyle = '#fff3d688';
    ctx.lineWidth = 1.5;
    ctx.beginPath(); ctx.arc(ix + iw * 0.5, iy + ih * 0.52, Math.min(iw, ih) * 0.3, 0, Math.PI * 2); ctx.stroke();
    ctx.fillStyle = '#2c3d46';
    ctx.fillRect(ix + iw * 0.72, iy + ih * 0.18, iw * 0.14, ih * 0.64);
  } else if (kind === 'passengerPort') {
    ctx.fillStyle = '#edf2dc'; ctx.fillRect(ix + iw * .12, iy + ih * .20, iw * .76, ih * .38);
    ctx.fillStyle = '#337d99'; ctx.fillRect(ix + iw * .18, iy + ih * .29, iw * .64, ih * .12);
    ctx.strokeStyle = '#e8d6a3'; ctx.lineWidth = 2;
    ctx.beginPath(); ctx.moveTo(ix + iw * .25, iy + ih * .68); ctx.lineTo(ix + iw * .85, iy + ih * .68); ctx.stroke();
  } else if (kind === 'cargoPort') {
    ctx.fillStyle = '#b94b42'; ctx.fillRect(ix + iw * 0.12, iy + ih * 0.22, iw * 0.26, ih * 0.18);
    ctx.fillStyle = '#4e8eb8'; ctx.fillRect(ix + iw * 0.44, iy + ih * 0.22, iw * 0.26, ih * 0.18);
    ctx.fillStyle = '#e5be63'; ctx.fillRect(ix + iw * 0.12, iy + ih * 0.48, iw * 0.36, ih * 0.16);
  } else if (kind === 'mall') {
    ctx.strokeStyle = '#ffffff55';
    ctx.lineWidth = 1;
    ctx.strokeRect(ix + iw * 0.14, iy + ih * 0.22, iw * 0.72, ih * 0.54);
    ctx.beginPath(); ctx.moveTo(ix + iw * 0.5, iy + ih * 0.22); ctx.lineTo(ix + iw * 0.5, iy + ih * 0.76); ctx.stroke();
  } else if (kind === 'expo' || kind === 'concert' || kind === 'landmark') {
    ctx.strokeStyle = '#ffffff66';
    ctx.lineWidth = 1.5;
    ctx.beginPath(); ctx.arc(ix + iw * 0.5, iy + ih * 0.5, Math.min(iw, ih) * 0.32, 0, Math.PI * 2); ctx.stroke();
  }
}

function roadLinked(x, y, dx, dy) {
  if (Math.abs(dx)+Math.abs(dy) !== 1) return false;
  const neighbor = at(world, x+dx, y+dy);
  if (!neighbor?.road) return false;
  const current = at(world,x,y);
  if (current?.road === 'sharedPath' || neighbor.road === 'sharedPath') return [current?.road,neighbor.road].every(r=>isLocalFront(r)||r==='sharedPath');
  if (!analysis.highways) return true;
  const bit = dy === -1 ? 0 : dx === 1 ? 1 : dy === 1 ? 2 : 3;
  return Boolean((analysis.highways.links[y*SIZE+x] || 0) & (1 << bit));
}
function roadPathOpen(path, activeTravel=false) {
  return path.every((i, n) => {
    const r = tileAt(world, i)?.road;
    return (activeTravel ? (isLocalFront(r) || r === 'sharedPath') : (r && r !== 'sharedPath')) &&
      (!n || roadLinked(path[n-1] % SIZE, Math.floor(path[n-1] / SIZE), i % SIZE - path[n-1] % SIZE, Math.floor(i / SIZE) - Math.floor(path[n-1] / SIZE)));
  });
}
const trafficVisualCache=new WeakMap();
function trafficSpeed(path,base,kind) {
  const cached=trafficVisualCache.get(path);if(cached?.revision===runtime.revision&&cached.kind===kind)return cached.speed;
  let delay=0;for(const i of path)delay+=analysis.traffic?.roads?.[i]?.[kind==='car'?'carDelay':kind==='public'?'publicDelay':'freightDelay']||0;
  const speed=base/(1+delay/Math.max(1,path.length)/(kind==='freight'?1.6:.8));
  trafficVisualCache.set(path,{revision:runtime.revision,kind,speed});return speed;
}
function draw(now) {
  if (connected && !paused && previousFrame) visualClock += (now - previousFrame) / 1800 * Number($('speed').value);
  previousFrame = now;
  const r = canvas.getBoundingClientRect(), dpr = Math.min(devicePixelRatio || 1, 2);
  if (canvas.width !== Math.round(r.width * dpr) || canvas.height !== Math.round(r.height * dpr)) {
    canvas.width = Math.round(r.width * dpr);
    canvas.height = Math.round(r.height * dpr);
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.fillStyle = '#667e60';
  ctx.fillRect(0, 0, r.width, r.height);
  clampCamera(r);
  const left = camera.x - r.width / zoom / 2, top = camera.y - r.height / zoom / 2;
  viewportBounds={left,top,right:left+r.width/zoom,bottom:top+r.height/zoom,size:SIZE};
  const x0 = Math.max(0, Math.floor(left)), x1 = Math.min(SIZE, Math.ceil(left + r.width / zoom));
  const y0 = Math.max(0, Math.floor(top)), y1 = Math.min(SIZE, Math.ceil(top + r.height / zoom));
  const overlay = $('overlay').value;
  const lod = activeGranularity();
  document.body.dataset.lod = lod;

  const visibleCells = (x1 - x0) * (y1 - y0);
  if (lod === 'low' || visibleCells > 65536) {
    // Low granularity (high-level overview): O(1) cached bitmap blit for 60 FPS from 128x128 to 16384x16384!
    ensureOverview(overlay);
    const ovScale = overviewCache.width / SIZE;
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(overviewCache, x0 * ovScale, y0 * ovScale, (x1 - x0) * ovScale, (y1 - y0) * ovScale, (x0 - left) * zoom, (y0 - top) * zoom, (x1 - x0) * zoom, (y1 - y0) * zoom);
    ctx.imageSmoothingEnabled = true;
  } else {
  const highDetail = lod === 'high';

  // Pass 1: terrain, landscaping surfaces, roads, tracks
  for (let y = y0; y < y1; y++) {
    for (let x = x0; x < x1; x++) {
      const idx = y * SIZE + x;
      const t = at(world, x, y), px = (x - left) * zoom, py = (y - top) * zoom, n = ((x * 13 + y * 17) % 11);
      const elev = tileElevation(t);
      ctx.fillStyle = t.terrain === 'water' ? ['#628c9c', '#668f9d', '#608b99'][n % 3] : landColor(elev, n);
      ctx.fillRect(px, py, zoom + 0.4, zoom + 0.4);
      if (highDetail && zoom > 10) {
        ctx.strokeStyle = '#49634515';
        ctx.lineWidth = 0.5;
        ctx.strokeRect(px, py, zoom, zoom);
      }
      if (highDetail && t.terrain !== 'water') {
        const rightTile = at(world, x + 1, y);
        const downTile = at(world, x, y + 1);
        if (rightTile && rightTile.terrain !== 'water' && tileElevation(rightTile) !== elev) {
          ctx.strokeStyle = '#33452d66';
          ctx.lineWidth = 1.2;
          ctx.beginPath(); ctx.moveTo(px + zoom, py); ctx.lineTo(px + zoom, py + zoom); ctx.stroke();
        }
        if (downTile && downTile.terrain !== 'water' && tileElevation(downTile) !== elev) {
          ctx.strokeStyle = '#33452d66';
          ctx.lineWidth = 1.2;
          ctx.beginPath(); ctx.moveTo(px, py + zoom); ctx.lineTo(px + zoom, py + zoom); ctx.stroke();
        }
      }
      if(t.zone) {
        const col=TOOLS['zone'+t.zone[0].toUpperCase()+t.zone.slice(1)].color;
        ctx.fillStyle=col+(overlay==='zoning'?'88':'44');ctx.fillRect(px+1,py+1,zoom-2,zoom-2);
        if(highDetail && t.zoneBuild) {ctx.save();ctx.setLineDash([3,3]);ctx.strokeStyle=t.zoneHold?'#ed9a72':'#f3e9b4';ctx.lineWidth=2;ctx.strokeRect(px+zoom*.16,py+zoom*.16,zoom*.68,zoom*.68);ctx.restore();}
      }
      if (t.surface === 'trees') {
        ctx.fillStyle = '#4d7c52';
        if (highDetail) {
          ctx.fillStyle = '#3d6b47';
          ctx.beginPath(); ctx.arc(px + zoom * 0.34, py + zoom * 0.42, zoom * 0.22, 0, Math.PI * 2); ctx.fill();
          ctx.fillStyle = '#538958';
          ctx.beginPath(); ctx.arc(px + zoom * 0.64, py + zoom * 0.56, zoom * 0.23, 0, Math.PI * 2); ctx.fill();
          ctx.fillStyle = '#6da367';
          ctx.beginPath(); ctx.arc(px + zoom * 0.48, py + zoom * 0.34, zoom * 0.18, 0, Math.PI * 2); ctx.fill();
        } else {
          ctx.fillRect(px + zoom * 0.15, py + zoom * 0.15, zoom * 0.7, zoom * 0.7);
        }
      } else if (t.surface === 'plaza') {
        ctx.fillStyle = '#c9bfa3';
        ctx.fillRect(px + zoom * 0.08, py + zoom * 0.08, zoom * 0.84, zoom * 0.84);
        if (highDetail) {
          ctx.strokeStyle = '#8b8269';
          ctx.lineWidth = 1;
          ctx.strokeRect(px + zoom * 0.2, py + zoom * 0.2, zoom * 0.6, zoom * 0.6);
        }
      } else if (t.surface === 'pond') {
        ctx.fillStyle = '#528b9c';
        if (highDetail) {
          ctx.beginPath(); ctx.ellipse(px + zoom * 0.5, py + zoom * 0.5, zoom * 0.36, zoom * 0.28, 0, 0, Math.PI * 2); ctx.fill();
          ctx.strokeStyle = '#97c7cf';
          ctx.lineWidth = 1;
          ctx.stroke();
        } else {
          ctx.fillRect(px + zoom * 0.14, py + zoom * 0.2, zoom * 0.72, zoom * 0.6);
        }
      } else if (highDetail && !t.road && !t.track && !t.building && !t.partOf && t.terrain !== 'water' && (x * 31 + y * 19) % 23 === 0) {
        ctx.fillStyle = '#527356';
        ctx.beginPath(); ctx.arc(px + zoom * 0.5, py + zoom * 0.5, zoom * 0.17, 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = '#6c8b60';
        ctx.beginPath(); ctx.arc(px + zoom * 0.46, py + zoom * 0.43, zoom * 0.13, 0, Math.PI * 2); ctx.fill();
      }

      if (t.road) {
        const wide = t.road === 'sharedPath' ? 0.36 : t.road === 'highway' ? 0.91 : 0.7;
        const onWater = t.terrain === 'water';
        const roadColor = t.road === 'sharedPath' ? '#a3d895' : t.road === 'highway' ? '#485565' : t.road === 'ramp' ? '#a78752' : onWater ? '#546166' : '#6d7778';
        if (!highDetail) {
          ctx.fillStyle = t.road === 'avenue' ? '#72c7a0' : t.road === 'busLane' ? '#e39a54' : roadColor;
          ctx.fillRect(px + zoom * (1 - wide) / 2, py + zoom * (1 - wide) / 2, zoom * wide, zoom * wide);
        } else {
          if (onWater) {
            // Bridge shadow & stone/steel abutments over navigable waterway
            ctx.fillStyle = '#1b354088';
            ctx.fillRect(px + zoom * 0.04, py + zoom * 0.16, zoom * 0.92, zoom * 0.84);
            ctx.fillStyle = '#3d4a50';
            ctx.fillRect(px + zoom * (1 - wide) / 2 - 1.5, py + zoom * (1 - wide) / 2 - 1.5, zoom * wide + 3, zoom * wide + 3);
          }
          ctx.fillStyle = roadColor;
          ctx.fillRect(px + zoom * (1 - wide) / 2, py + zoom * (1 - wide) / 2, zoom * wide, zoom * wide);
          ctx.strokeStyle = t.road === 'avenue' ? '#72c7a0' : t.road === 'busLane' ? '#e39a54' : roadColor;
          ctx.lineWidth = zoom * (t.road === 'sharedPath' ? 0.28 : t.road === 'highway' ? 0.8 : 0.58);
          ctx.lineCap = 'butt';
          for (const [dx, dy] of [[0, -1], [0, 1], [-1, 0], [1, 0]]) {
            if (roadLinked(x,y,dx,dy)) {
              ctx.beginPath(); ctx.moveTo(px + zoom / 2, py + zoom / 2); ctx.lineTo(px + zoom / 2 + dx * zoom / 2, py + zoom / 2 + dy * zoom / 2); ctx.stroke();
            }
          }
          if (onWater) {
            ctx.strokeStyle = '#d3dfe3';
            ctx.lineWidth = Math.max(1.2, zoom * 0.06);
            const horiz = at(world, x - 1, y)?.road || at(world, x + 1, y)?.road;
            const vert = at(world, x, y - 1)?.road || at(world, x, y + 1)?.road;
            const pad = zoom * (1 - wide) / 2;
            if (horiz || !vert) {
              ctx.beginPath();
              ctx.moveTo(px, py + pad); ctx.lineTo(px + zoom, py + pad);
              ctx.moveTo(px, py + zoom - pad); ctx.lineTo(px + zoom, py + zoom - pad);
              ctx.stroke();
            }
            if (vert) {
              ctx.beginPath();
              ctx.moveTo(px + pad, py); ctx.lineTo(px + pad, py + zoom);
              ctx.moveTo(px + zoom - pad, py); ctx.lineTo(px + zoom - pad, py + zoom);
              ctx.stroke();
            }
          }
          ctx.strokeStyle = t.road === 'highway' ? '#e8d8a2' : t.road === 'busLane' ? '#fff0cf' : '#c8cec3';
          ctx.lineWidth = 1;
          ctx.setLineDash([zoom * 0.15, zoom * 0.15]);
          for (const [dx, dy] of [[0, 1], [1, 0]]) {
            if (roadLinked(x,y,dx,dy)) {
              ctx.beginPath(); ctx.moveTo(px + zoom / 2, py + zoom / 2); ctx.lineTo(px + zoom / 2 + dx * zoom / 2, py + zoom / 2 + dy * zoom / 2); ctx.stroke();
            }
          }
          ctx.setLineDash([]);
        }
      }
      if (highDetail && t.road === 'ramp') {
        ctx.fillStyle = '#fff0c5'; ctx.font = `bold ${Math.max(7, zoom*.4)}px system-ui`; ctx.textAlign = 'center'; ctx.fillText('R',px+zoom*.5,py+zoom*.65);
      }
      if (t.track) {
        if (!highDetail) {
          ctx.fillStyle = TOOLS[t.track].color;
          ctx.fillRect(px + zoom * 0.25, py + zoom * 0.25, zoom * 0.5, zoom * 0.5);
        } else {
          if (t.terrain === 'water' && t.track !== 'metro') {
            ctx.fillStyle = '#33464f';
            ctx.fillRect(px + zoom * 0.06, py + zoom * 0.24, zoom * 0.88, zoom * 0.52);
            ctx.strokeStyle = '#c9d7db';
            ctx.lineWidth = 1;
            ctx.strokeRect(px + zoom * 0.06, py + zoom * 0.24, zoom * 0.88, zoom * 0.52);
          }
          ctx.strokeStyle = TOOLS[t.track].color;
          ctx.lineWidth = zoom * 0.15;
          ctx.setLineDash(t.track === 'metro' ? [3, 2] : []);
          let links = 0;
          for (const [dx, dy] of [[0, -1], [0, 1], [-1, 0], [1, 0]]) {
            if (at(world, x + dx, y + dy)?.track === t.track) {
              links++;
              ctx.beginPath(); ctx.moveTo(px + zoom / 2, py + zoom / 2); ctx.lineTo(px + zoom / 2 + dx * zoom / 2, py + zoom / 2 + dy * zoom / 2); ctx.stroke();
            }
          }
          if (!links) {
            ctx.beginPath(); ctx.moveTo(px + zoom * 0.2, py + zoom * 0.5); ctx.lineTo(px + zoom * 0.8, py + zoom * 0.5); ctx.stroke();
          }
          ctx.setLineDash([]);
        }
      }
      if (highDetail && isLevelCrossing(t)) {
        ctx.strokeStyle = '#fff2d4'; ctx.lineWidth = Math.max(2, zoom * 0.09);
        ctx.beginPath(); ctx.moveTo(px + zoom*.16, py + zoom*.16); ctx.lineTo(px + zoom*.35, py + zoom*.35); ctx.moveTo(px + zoom*.35, py + zoom*.16); ctx.lineTo(px + zoom*.16, py + zoom*.35); ctx.stroke();
        ctx.fillStyle = '#e36c5d'; ctx.fillRect(px + zoom*.67, py + zoom*.17, zoom*.19, zoom*.09);
      }
      if (overlay === 'roads' && t.road) {
        const g = analysis.groups[roadLabelAt(analysis, idx)];
        ctx.fillStyle = g?.external ? '#8fef9e66' : '#f6ae6a66';
        ctx.fillRect(px, py, zoom, zoom);
      }
    }
  }

  for (const touch of analysis.highways?.blockedTouches || []) {
    const x=touch.street%SIZE, y=Math.floor(touch.street/SIZE);
    if (x<x0-1 || x>x1 || y<y0-1 || y>y1) continue;
    const dx=touch.highway%SIZE-x, dy=Math.floor(touch.highway/SIZE)-y;
    const cx=(x+.5+dx*.5-left)*zoom, cy=(y+.5+dy*.5-top)*zoom;
    ctx.strokeStyle='#f07864'; ctx.lineWidth=Math.max(2,zoom*.10);
    ctx.beginPath();ctx.moveTo(cx-dy*zoom*.23,cy-dx*zoom*.23);ctx.lineTo(cx+dy*zoom*.23,cy+dx*zoom*.23);ctx.stroke();
  }

  // Pass 2: buildings (with distinctive 2x2 details & ambient airport/port animations!)
  const bx0 = Math.max(0, x0 - 1), by0 = Math.max(0, y0 - 1);
  for (let y = by0; y < y1; y++) {
    for (let x = bx0; x < x1; x++) {
      const idx = y * SIZE + x;
      const t = at(world, x, y);
      if (!t.building) continue;
      const [fw, fh] = footprintOf(t.building);
      const px = (x - left) * zoom, py = (y - top) * zoom;
      const wPx = zoom * fw, hPx = zoom * fh;
      const color = t.abandoned?'#777f7d':TOOLS[t.building].color;
      if (!highDetail) {
        ctx.fillStyle = color;
        ctx.fillRect(px + zoom * 0.1, py + zoom * 0.1, wPx - zoom * 0.2, hPx - zoom * 0.2);
        const s = analysis.status.get(idx);
        if (overlay === 'services' && s) {
          ctx.fillStyle = s.active ? 'rgba(88,214,141,0.42)' : 'rgba(235,95,75,0.52)';
          ctx.fillRect(px, py, wPx, hPx);
        }
        if (t.fire) {
          ctx.fillStyle = '#e84824';
          ctx.fillRect(px + wPx * 0.55, py + zoom * 0.05, Math.max(3, zoom * 0.35), Math.max(3, zoom * 0.35));
        }
        continue;
      }
      if(t.zoneBuild) {ctx.save();ctx.strokeStyle=t.zoneHold?'#ed9a72':'#f3e9b4';ctx.lineWidth=2;ctx.setLineDash([3,3]);ctx.strokeRect(px+zoom*.04,py+zoom*.04,wPx-zoom*.08,hPx-zoom*.08);ctx.restore();}
      ctx.fillStyle = '#243d3550';
      ctx.fillRect(px + zoom * 0.22, py + zoom * 0.25, wPx - zoom * 0.28, hPx - zoom * 0.30);
      ctx.fillStyle = color;
      ctx.fillRect(px + zoom * 0.14, py + zoom * 0.14, wPx - zoom * 0.33, hPx - zoom * 0.33);
      ctx.fillStyle = '#ffffff28';
      ctx.fillRect(px + zoom * 0.14, py + zoom * 0.14, wPx - zoom * 0.33, zoom * 0.14);
      if(t.level>0) {ctx.fillStyle='#152e3b';for(let l=0;l<t.level;l++)ctx.fillRect(px+zoom*(.23+l*.18),py+zoom*.21,zoom*.1,zoom*.1);}
      if(t.abandoned) {ctx.strokeStyle='#e4a597';ctx.lineWidth=2;ctx.beginPath();ctx.moveTo(px+zoom*.25,py+zoom*.25);ctx.lineTo(px+zoom*.7,py+zoom*.7);ctx.moveTo(px+zoom*.7,py+zoom*.25);ctx.lineTo(px+zoom*.25,py+zoom*.7);ctx.stroke();}
      if (fw > 1 || fh > 1) {
        drawMultiCellDetail(t.building, px, py, wPx, hPx);
      } else {
        ctx.fillStyle = '#1e35445c';
        ctx.fillRect(px + zoom * 0.22, py + zoom * 0.38, zoom * 0.12, zoom * 0.15);
        ctx.fillRect(px + zoom * 0.5, py + zoom * 0.38, zoom * 0.12, zoom * 0.15);
      }
      if (zoom >= 14) {
        ctx.fillStyle = '#16352be0';
        ctx.font = `bold ${Math.max(10, zoom * (fw > 1 ? 0.56 : 0.43))}px system-ui`;
        ctx.textAlign = 'center';
        ctx.fillText(icons[t.building] || '■', px + wPx * 0.48, py + hPx * (fw > 1 ? 0.56 : 0.72));
      }
      const s = analysis.status.get(idx);
      if (overlay === 'services' && s) {
        ctx.fillStyle = s.active ? 'rgba(88,214,141,0.34)' : 'rgba(235,95,75,0.46)';
        ctx.fillRect(px + 1, py + 1, wPx - 2, hPx - 2);
        ctx.strokeStyle = s.active ? '#58d68d' : '#ff7b6b';
        ctx.lineWidth = 2.2;
        ctx.strokeRect(px + 2, py + 2, wPx - 4, hPx - 4);
      }
      if (overlay === 'services' || (s && !s.active)) {
        ctx.fillStyle = s?.active ? '#58d68d' : '#e99f62';
        ctx.beginPath(); ctx.arc(px + wPx - zoom * 0.15, py + zoom * 0.16, Math.max(3.2, zoom * 0.16), 0, Math.PI * 2); ctx.fill();
        if (zoom >= 17) {
          ctx.fillStyle = '#182b23';
          ctx.font = 'bold 9px system-ui';
          ctx.fillText(s?.active ? '✓' : '!', px + wPx - zoom * 0.15, py + zoom * 0.16 + 3);
        }
      }
      // Ambient animated airplane cue for active airports while running
      if (s?.active && (t.building === 'airport' || t.building === 'cargoAirport' || t.building === 'privateJet') && !paused) {
        const phase = (visualClock * 2 + idx * 0.13) % 4;
        if (phase < 1.5) {
          const ax = px + wPx * 0.5 + (phase - 0.75) * zoom * 3;
          const ay = py + hPx * 0.5 - (phase - 0.75) * zoom * 1.4;
          ctx.fillStyle = '#f5f8ee';
          ctx.font = `${Math.max(9, zoom * 0.45)}px system-ui`;
          ctx.textAlign = 'center';
          ctx.fillText('✈', ax, ay);
        }
      }
      // Event booked badge on active Expo / Concert hall
      if ((t.building === 'expo' || t.building === 'concert') && analysis.tourism?.upcomingEvents?.some(ev => ev.venueTile === idx && ev.month === world.month + 1)) {
        ctx.fillStyle = '#f5e184';
        ctx.beginPath(); ctx.arc(px + zoom * 0.25, py + zoom * 0.22, Math.max(3.5, zoom * 0.14), 0, Math.PI * 2); ctx.fill();
      }
      if (t.fire) {
        ctx.fillStyle = '#e84824';
        ctx.beginPath(); ctx.arc(px + zoom * 0.78, py + zoom * 0.22, Math.max(5, zoom * 0.24), 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = '#ffe57f';
        ctx.beginPath(); ctx.arc(px + zoom * 0.78, py + zoom * 0.24, Math.max(2.5, zoom * 0.12), 0, Math.PI * 2); ctx.fill();
        ctx.fillStyle = '#24140d';
        ctx.font = 'bold 9px system-ui';
        ctx.textAlign = 'center';
        ctx.fillText('F', px + zoom * 0.78, py + zoom * 0.22 + 3);
      }
    }
  }

  // Pass 3: per-tile overlays (skipped when overlay has no pass-3 layer)
  if (overlay !== 'normal' && overlay !== 'zoning' && overlay !== 'services' && overlay !== 'roads') {
  for (let y = y0; y < y1; y++) {
    for (let x = x0; x < x1; x++) {
      const idx = y * SIZE + x;
      const t = at(world, x, y), px = (x - left) * zoom, py = (y - top) * zoom;
      if (['cable', 'pipe', 'sewer'].includes(overlay) && utilityLevel(t, overlay)) {
        ctx.strokeStyle = TOOLS[overlay].color;
        ctx.lineWidth = Math.max(2, zoom * (utilityLevel(t, overlay) === 2 ? 0.2 : 0.09));
        let linked = false;
        for (const [dx, dy] of [[0, -1], [0, 1], [-1, 0], [1, 0]]) {
          const other = at(world, x + dx, y + dy);
          if (other && utilityLevel(other, overlay)) {
            linked = true;
            ctx.beginPath(); ctx.moveTo(px + zoom / 2, py + zoom / 2); ctx.lineTo(px + zoom / 2 + dx * zoom / 2, py + zoom / 2 + dy * zoom / 2); ctx.stroke();
          }
        }
        if (!linked) {
          ctx.beginPath(); ctx.arc(px + zoom / 2, py + zoom / 2, zoom * 0.13, 0, Math.PI * 2); ctx.stroke();
        }
      }
      if (['schoolCoverage', 'policeCoverage', 'fireCoverage', 'safetyCoverage'].includes(overlay) && t.building === 'home' && t.pop > 0) {
        const c = world.last.civic?.coverage[idx];
        const covered = c && (
          overlay === 'schoolCoverage' ? c.students >= c.children
            : overlay === 'policeCoverage' ? c.police >= 0.75
            : overlay === 'fireCoverage' ? c.fire >= 0.75
            : c.police >= 0.75 && c.fire >= 0.75
        );
        ctx.fillStyle = covered ? 'rgba(88,214,141,0.22)' : 'rgba(234,132,96,0.26)';
        ctx.fillRect(px + 1, py + 1, zoom - 2, zoom - 2);
        ctx.strokeStyle = covered ? '#58d68d' : '#f08c5c';
        ctx.lineWidth = 2.6;
        ctx.strokeRect(px + 2, py + 2, zoom - 4, zoom - 4);
      }
      if (overlay.endsWith('Pollution') && analysis.pollution) {
        const exp = analysis.pollution.tiles.get(idx);
        if (exp) {
          const val = overlay === 'airPollution' ? exp.air : overlay === 'waterPollution' ? exp.water : overlay === 'soilPollution' ? exp.soil : exp.noise;
          const tint = pollutionTint(val);
          if (tint) {
            ctx.fillStyle = tint;
            ctx.fillRect(px, py, zoom, zoom);
          }
        }
      }
      if(overlay==='traffic'&&t.road) {
        const b=analysis.traffic?.roads?.[idx],queued=trafficUnits(b?.queue);
        ctx.fillStyle=queued>0?'#e45e4c99':b?.ratio>.7?'#edb95d88':'#58c59255';ctx.fillRect(px+1,py+1,zoom-2,zoom-2);
        if(b?.jammed){ctx.strokeStyle='#ffb0a0';ctx.lineWidth=2;ctx.strokeRect(px+2,py+2,zoom-4,zoom-4);}
      }
      if (overlay === 'elevation' && t.terrain !== 'water') {
        const elev = tileElevation(t);
        let steep = false;
        for (const [dx, dy] of [[0, -1], [0, 1], [-1, 0], [1, 0]]) {
          const nb = at(world, x + dx, y + dy);
          if (nb && nb.terrain !== 'water' && Math.abs(tileElevation(nb) - elev) > 1) steep = true;
        }
        if (steep) {
          ctx.fillStyle = 'rgba(232,96,76,0.45)';
          ctx.fillRect(px, py, zoom, zoom);
        }
        if (zoom >= 16) {
          ctx.fillStyle = '#182b24bb';
          ctx.font = 'bold 9px system-ui';
          ctx.textAlign = 'center';
          ctx.fillText(String(elev), px + zoom / 2, py + zoom / 2 + 3);
        }
      }
    }
  }
  }
  }

  // Visible unrest marker on map when protests/strikes/riots are active (dashed ring distinct from fire badge)
  const unrestEv = world.last.labor?.activeEvent;
  if (unrestEv && unrestEv.location >= 0 && world.unrestStage && world.unrestStage !== 'calm') {
    const ux = (unrestEv.location % SIZE + 0.5 - left) * zoom;
    const uy = (Math.floor(unrestEv.location / SIZE) + 0.5 - top) * zoom;
    ctx.save();
    ctx.strokeStyle = world.unrestStage === 'riot' || world.unrestStage === 'strike' ? '#e8569c' : '#f0be7a';
    ctx.lineWidth = 2.5;
    ctx.setLineDash([4, 3]);
    ctx.beginPath();
    ctx.arc(ux, uy, zoom * (0.62 + (paused ? 0 : Math.sin(visualClock * 6) * 0.1)), 0, Math.PI * 2);
    ctx.stroke();
    ctx.setLineDash([]);
    ctx.restore();
  }

  if (focusedLine) {
    const line = analysis.lines.find(l => l.id === focusedLine);
    if (line) {
      ctx.save();
      ctx.lineCap = 'round';
      ctx.lineJoin = 'round';
      ctx.beginPath();
      line.path.forEach((i, n) => {
        const x = (i % SIZE + 0.5 - left) * zoom, y = (Math.floor(i / SIZE) + 0.5 - top) * zoom;
        n ? ctx.lineTo(x, y) : ctx.moveTo(x, y);
      });
      ctx.strokeStyle = 'rgba(255,255,255,0.88)';
      ctx.lineWidth = Math.max(7, zoom * 0.36);
      ctx.stroke();
      ctx.strokeStyle = lineColors[line.mode] || '#e8b56a';
      ctx.lineWidth = Math.max(4, zoom * 0.2);
      ctx.stroke();
      for (const st of line.stations) {
        const sx = (st % SIZE + 0.5 - left) * zoom, sy = (Math.floor(st / SIZE) + 0.5 - top) * zoom;
        ctx.fillStyle = '#13242b';
        ctx.beginPath(); ctx.arc(sx, sy, Math.max(5, zoom * 0.28), 0, Math.PI * 2); ctx.fill();
        ctx.strokeStyle = '#ffffff';
        ctx.lineWidth = 2;
        ctx.stroke();
      }
      ctx.restore();
    } else focusedLine = null;
  }

  if (previewRoute!==null&&commutePreview?.revision===runtime.revision&&commutePreview.instance===runtime.instance&&selected!==null&&anchorOf(world,selected)===commutePreview.home) {
    const path=commutePreview.choices[previewRoute]?.path||[];
    ctx.save();ctx.strokeStyle='#9de3f4';ctx.lineWidth=Math.max(2,zoom*.12);ctx.beginPath();
    path.forEach((i,n)=>{const x=(i%SIZE+.5-left)*zoom,y=(Math.floor(i/SIZE)+.5-top)*zoom;n?ctx.lineTo(x,y):ctx.moveTo(x,y);});
    ctx.stroke();ctx.restore();
  }

  if(arrivalPreview?.revision===runtime.revision&&arrivalPreview.instance===runtime.instance&&selected!==null&&anchorOf(world,selected)===arrivalPreview.home){
    const journey=arrivalPreview.journey;
    ctx.save();ctx.strokeStyle='#f2d68b';ctx.lineWidth=Math.max(2,zoom*.12);ctx.setLineDash([7,4]);ctx.beginPath();
    journey.path.forEach((i,n)=>{const x=(i%SIZE+.5-left)*zoom,y=(Math.floor(i/SIZE)+.5-top)*zoom;n?ctx.lineTo(x,y):ctx.moveTo(x,y);});ctx.stroke();ctx.setLineDash([]);
    for(const i of [journey.gateway,...(journey.stops||[]),arrivalPreview.home]){ctx.beginPath();ctx.arc((i%SIZE+.5-left)*zoom,(Math.floor(i/SIZE)+.5-top)*zoom,Math.max(3,zoom*.2),0,Math.PI*2);ctx.fillStyle='#f2d68b';ctx.fill();}
    ctx.restore();
  }

  // Service vehicles follow contiguous infrastructure; no animation while paused.
  const point = index => ({ x: (index % SIZE + 0.5 - left) * zoom, y: (Math.floor(index / SIZE) + 0.5 - top) * zoom });
  function vehicle(path, phase, color, length = 1) {
    if (path.length < 2) return;
    const span = path.length - 1;
    const period = span * 2;
    const cycle = ((phase % period) + period) % period;
    const along = cycle <= span ? cycle : span * 2 - cycle;
    const i = Math.min(span - 1, Math.floor(along)), fraction = along - i;
    const p = point(path[i]), q = point(path[i + 1]), angle = Math.atan2(q.y - p.y, q.x - p.x);
    if (p.x < -zoom || p.y < -zoom || p.x > r.width + zoom || p.y > r.height + zoom) return;
    ctx.save();
    ctx.translate(p.x + (q.x - p.x) * fraction, p.y + (q.y - p.y) * fraction);
    ctx.rotate(angle);
    const width = Math.max(8, zoom * 0.56 * length), height = Math.max(4, zoom * 0.26);
    ctx.fillStyle = '#172b36';
    ctx.fillRect(-width / 2 - 1, -height / 2 - 1, width + 2, height + 2);
    ctx.fillStyle = color;
    ctx.fillRect(-width / 2, -height / 2, width, height);
    ctx.strokeStyle = '#f2f4d9';
    ctx.lineWidth = 0.7;
    ctx.strokeRect(-width / 2, -height / 2, width, height);
    ctx.restore();
  }
  for (const line of analysis.lines) {
    if (line.fleet) {
      const col = lineColors[line.mode] || '#e8b56a';
      const len = line.mode === 'rail' ? 1.6 : line.mode === 'ferry' ? 1.35 : line.mode === 'brt' ? 1.15 : line.mode === 'bus' ? 0.9 : 1.1;
      for (let v = 0; v < line.fleet; v++) {
        vehicle(line.path, visualClock * (['bus','brt','tram'].includes(line.mode)?trafficSpeed(line.path,8,'public'):8) + v * (line.path.length - 1) * 2 / line.fleet, col, len);
      }
    }
  }
  for (const cargo of world.freight?.orders || []) {
    const held = cargo.blocked || !analysis.status.get(cargo.to)?.active || cargo.path.some(i => tileAt(world, i).track !== 'rail');
    const traveled = Math.max(0, cargo.path.length - 1 - cargo.remaining);
    const next = analysis.freight?.nextPositions?.[cargo.id] ?? traveled;
    const phase = Math.min(cargo.path.length - 1, traveled + (held ? 0 : Math.max(0, Math.min(1, visualClock - world.month)) * (next - traveled)));
    vehicle(cargo.path, phase, held ? '#e67360' : '#f4be66', 1.7);
  }
  for (const [i,m] of [...(world.last.goodsLogistics?.movements||[]),...(world.last.foodLogistics?.movements||[])].entries()) {
    if(roadPathOpen(m.path)) vehicle(m.path,visualClock*trafficSpeed(m.path,2.5,'freight')+i,'#f4be66',1.2);
  }
  for (const d of world.last.civic?.dispatches || []) {
    if (tileAt(world, d.from).building === d.type && roadPathOpen(d.path)) {
      vehicle(d.path, visualClock * 6, d.type === 'fire' ? '#f49c7a' : '#89b5ef', 1);
    }
  }
  for (const [index, trip] of (world.last.transport?.journeys || []).entries()) {
    const ht = tileAt(world, trip.home);
    if (trip.mode !== 'transit' && ht.building === 'home' && ht.pop > 0 && roadPathOpen(trip.path,trip.mode!=='car')) {
      vehicle(trip.path, visualClock * (trip.mode === 'car' ? trafficSpeed(trip.path,5,'car') : trip.mode === 'bike' ? 3 : 1.5) + index, trip.mode === 'bike' ? '#d8ea9a' : trip.mode === 'car' ? '#f6ead7' : '#e4bfc0', trip.mode === 'walk' ? 0.35 : 0.6);
    }
  }

  if (selected !== null) {
    const anc = anchorOf(world, selected);
    const b = tileAt(world, anc).building;
    const [fw, fh] = b ? footprintOf(b) : [1, 1];
    ctx.strokeStyle = '#fbf4cf';
    ctx.lineWidth = 2;
    ctx.strokeRect((anc % SIZE - left) * zoom + 1, (Math.floor(anc / SIZE) - top) * zoom + 1, zoom * fw - 2, zoom * fh - 2);
  }
  if (hover && at(world, hover.x, hover.y)) {
    if (isTerrainTool(tool) && terrainRadius > 0) {
      const span = terrainRadius * 2 + 1;
      ctx.fillStyle = '#edf6d24d';
      ctx.fillRect((hover.x - terrainRadius - left) * zoom, (hover.y - terrainRadius - top) * zoom, zoom * span, zoom * span);
      ctx.strokeStyle = '#d8ea9a';
      ctx.lineWidth = 1.5;
      ctx.strokeRect((hover.x - terrainRadius - left) * zoom, (hover.y - terrainRadius - top) * zoom, zoom * span, zoom * span);
    } else if(['zone','dezone'].includes(TOOLS[tool].kind)) {
      const radius=Math.floor(Number($('zone-brush').value)/2),span=radius*2+1;
      for(let dy=-radius;dy<=radius;dy++)for(let dx=-radius;dx<=radius;dx++){
        const x=hover.x+dx,y=hover.y+dy;if(!at(world,x,y))continue;
        const pv=previewPlacement(x,y,tool);ctx.fillStyle=pv?.ok?(pv.noFront?'#f0be7a66':TOOLS[tool].color+'66'):'#e88c8033';
        ctx.fillRect((x-left)*zoom+1,(y-top)*zoom+1,zoom-2,zoom-2);
      }
      ctx.strokeStyle=TOOLS[tool].color;ctx.lineWidth=2;
      ctx.strokeRect((hover.x-radius-left)*zoom+1,(hover.y-radius-top)*zoom+1,zoom*span-2,zoom*span-2);
    } else if (tool === 'bulldoze' || tool === 'inspect' || isTerrainTool(tool)) {
      ctx.fillStyle = tool === 'bulldoze' ? '#f2877755' : '#edf6d24d';
      ctx.fillRect((hover.x - left) * zoom, (hover.y - top) * zoom, zoom, zoom);
    } else {
      const pv = previewPlacement(hover.x, hover.y, tool);
      const [fw, fh] = footprintOf(tool);
      const hx = (hover.x - left) * zoom, hy = (hover.y - top) * zoom;
      const valid = !pv || pv.ok;
      ctx.fillStyle = valid ? 'rgba(138, 224, 152, 0.28)' : 'rgba(238, 98, 84, 0.28)';
      ctx.fillRect(hx, hy, zoom * fw, zoom * fh);
      if (pv && pv.blockedCells?.length) {
        ctx.fillStyle = 'rgba(240, 78, 62, 0.48)';
        for (const [bx, by] of pv.blockedCells) {
          ctx.fillRect((bx - left) * zoom + 1, (by - top) * zoom + 1, zoom - 2, zoom - 2);
        }
      }
      ctx.strokeStyle = valid ? (pv?.tip ? '#f0be7a' : '#8ae098') : '#ff6b5a';
      ctx.lineWidth = 2;
      ctx.strokeRect(hx + 1, hy + 1, zoom * fw - 2, zoom * fh - 2);
    }
  }
  // Blit cached minimap + viewport box!
  mc.drawImage(miniCache, 0, 0);
  mc.strokeStyle = '#f4edc0';
  mc.lineWidth = 1;
  mc.strokeRect(left / SIZE * mini.width, top / SIZE * mini.height, r.width / zoom / SIZE * mini.width, r.height / zoom / SIZE * mini.height);
  requestAnimationFrame(draw);
}

function renderOverlayLegend() {
  const mode = $('overlay').value;
  const legend = document.querySelector('.map-legend');
  if(mode==='zoning') {
    legend.innerHTML='<span><i style="background:#6fba88"></i>Residential</span><span><i style="background:#5ca9d1"></i>Commercial</span><span><i style="background:#d99e59"></i>Industrial</span><span>Dashed: construction · Grey: abandoned · Roof bars: density</span>';
  } else if (mode === 'cable') {
    legend.innerHTML = '<span>Viewing Power (cable) network · thin local (24) / thick main (120)</span>';
  } else if (mode === 'pipe') {
    legend.innerHTML = '<span>Viewing Water (pipe) network · thin local (12) / thick main (60)</span>';
  } else if (mode === 'sewer') {
    legend.innerHTML = '<span>Viewing Sewer network · thin local (12) / thick main (60)</span>';
  } else if (mode === 'services') {
    legend.innerHTML = '<span><i style="background:#58d68d"></i>Operational</span><span><i style="background:#ff7b6b"></i>Missing road or utility</span>';
  } else if(mode==='traffic') {
    legend.innerHTML='<span>Monthly road pressure · <i style="background:#58c592"></i>under capacity <i style="background:#edb95d"></i>high demand <i style="background:#e45e4c"></i>backlog · bright border: jam</span>';
  } else if (mode === 'roads') {
    legend.innerHTML = '<span><i style="background:#8fef9e"></i>Connected to map edge</span><span><i style="background:#f6ae6a"></i>Isolated road network</span>';
  } else if (mode.endsWith('Coverage')) {
    const label = mode === 'schoolCoverage' ? 'School' : mode === 'policeCoverage' ? 'Police' : mode === 'fireCoverage' ? 'Fire' : 'Police & Fire';
    legend.innerHTML = `<span>${label} (last month) · <i style="background:#58d68d"></i>covered <i style="background:#f08c5c"></i>shortfall</span>`;
  } else if (mode.endsWith('Pollution')) {
    legend.innerHTML = '<span>Live exposure · <i style="background:#e8d068"></i>moderate <i style="background:#ed924a"></i>elevated <i style="background:#e24c44"></i>severe</span>';
  } else if (mode === 'elevation') {
    legend.innerHTML = '<span>Terrain elevation (0–6) · <i style="background:#e8604c"></i>steep slope (&gt;1 level)</span>';
  } else {
    legend.innerHTML = '<span><i style="background:#78b88d"></i>Homes</span><span><i style="background:#68afcb"></i>Commerce</span><span><i style="background:#d7a05f"></i>Industry</span><span><i style="background:#b0c96b"></i>Farms</span><span><i style="background:#c8b9ed"></i>Services</span>';
  }
}
$('overlay').onchange = () => {
  userOverlay = $('overlay').value;
  autoOverlayActive = false;
  renderOverlayLegend();
};

syncMapDimensions();
renderTools();
setTool('road');
refresh();
const initLoadBtn = $('load');
if (initLoadBtn) {
  initLoadBtn.disabled = !runtime.hasCheckpoint;
  initLoadBtn.title = runtime.hasCheckpoint ? 'Restore the server checkpoint' : 'Save a server checkpoint first';
}
document.body.dataset.loading = 'false';
$('boot-status')?.remove();
syncPlay();
$('speed').value = String(runtime.speed);
connectionStatus();
setInterval(syncState, 500);
requestAnimationFrame(draw);
// Read-only diagnostic snapshot for QA; all play actions go through the visible interface.
window.citySnapshot = () => JSON.parse(JSON.stringify(world));
window.serverSnapshot = () => ({ ...runtime, connected });

window.cityViewSnapshot = () => viewportBounds && ({...viewportBounds});
