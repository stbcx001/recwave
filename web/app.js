/* RecWave 配网录波分析 — 前端逻辑（原生 JS + Canvas） */
(() => {
'use strict';

// ============================================================================
// 基础工具
// ============================================================================
const $ = (id) => document.getElementById(id);
const clamp = (v, lo, hi) => (v < lo ? lo : v > hi ? hi : v);
const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const pad2 = (n) => String(n).padStart(2, '0');

function fmtNum(v, digits) {
  if (v == null || !isFinite(v)) return '—';
  const a = Math.abs(v);
  if (a === 0) return '0';
  if (a >= 100000) return v.toExponential(2);
  if (a >= 1000) return v.toFixed(0);
  if (a >= 100) return v.toFixed(1);
  if (a >= 10) return v.toFixed(2);
  if (a >= 1) return v.toFixed(digits == null ? 3 : digits + 1);
  if (a >= 0.001) return v.toFixed(digits == null ? 4 : digits + 3);
  return v.toExponential(2);
}
function fmtVal(v, unit) {
  return fmtNum(v) + (unit ? ' ' + unit : '');
}
function fmtMs(ms, dec) {
  if (ms == null || !isFinite(ms)) return '—';
  const d = dec == null ? 2 : dec;
  return (ms > 0 ? '+' : '') + ms.toFixed(d) + ' ms';
}
function fmtMsPlain(ms, dec) {
  if (ms == null || !isFinite(ms)) return '—';
  return ms.toFixed(dec == null ? 2 : dec);
}
function wrapDeg(d) {
  d = d % 360;
  if (d > 180) d -= 360;
  if (d <= -180) d += 360;
  return d;
}
function groupOf(cat) {
  if (!cat) return 'other';
  if (cat.startsWith('ground')) return 'ground';
  if (cat.startsWith('short')) return 'short';
  if (cat === 'normal') return 'normal';
  return 'other';
}
function dirClass(r) {
  if (r === '区内') return 'in';
  if (r === '区外') return 'out';
  if (r === '不确定') return 'uncertain';
  return 'na';
}
function confClass(level) { return level === '高' ? 'high' : level === '低' ? 'low' : ''; }

function fmtClock(ms) {
  const d = new Date(ms);
  return pad2(d.getHours()) + ':' + pad2(d.getMinutes()) + ':' + pad2(d.getSeconds()) + '.' + String(d.getMilliseconds()).padStart(3, '0');
}
function fmtDateTime(ms) {
  const d = new Date(ms);
  return d.getFullYear() + '-' + pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + ' ' + fmtClock(ms);
}
function shortDate(ms) {
  const d = new Date(ms);
  return pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + ' ' + pad2(d.getHours()) + ':' + pad2(d.getMinutes()) + ':' + pad2(d.getSeconds());
}
function timestampName() {
  const d = new Date();
  return '' + d.getFullYear() + pad2(d.getMonth() + 1) + pad2(d.getDate()) + '_' + pad2(d.getHours()) + pad2(d.getMinutes()) + pad2(d.getSeconds());
}

async function apiGet(url) {
  const r = await fetch(url);
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || ('请求失败 HTTP ' + r.status));
  return j;
}
async function apiPost(url, body) {
  const r = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body || {}) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || ('请求失败 HTTP ' + r.status));
  return j;
}

let toastTimer = null;
function toast(msg, isErr, ms) {
  const t = $('toast');
  t.textContent = msg;
  t.className = 'toast' + (isErr ? ' err' : '');
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { t.hidden = true; }, ms || (isErr ? 5200 : 3200));
}
let busyCount = 0;
function setBusy(on, text) {
  busyCount = Math.max(0, busyCount + (on ? 1 : -1));
  const b = $('busy');
  if (busyCount > 0) { if (text) $('busy-text').textContent = text; b.hidden = false; }
  else b.hidden = true;
}

// ============================================================================
// 通道颜色
// ============================================================================
const COL = { A: '#fbbf24', B: '#34d399', C: '#f87171', U0: '#38bdf8', I0: '#c084fc' };
const EXTRA = ['#60a5fa', '#f472b6', '#a3e635', '#fb923c', '#22d3ee', '#e879f9', '#facc15', '#4ade80'];
const sansFont = '"Microsoft YaHei UI","Microsoft YaHei","PingFang SC","Segoe UI",sans-serif';
const monoFont = '"JetBrains Mono","Cascadia Mono",Consolas,"Courier New",monospace';

function guessColor(name, unit, idx) {
  const raw = String(name || '');
  const n = raw.toUpperCase().replace(/[\s_\-]/g, '');
  const u = String(unit || '').trim().toUpperCase();
  // 电子式互感器电流可能以 V 输出：通道名 I 开头/含“电流”优先判为电流
  const nameI = /^I/.test(n) || /电流/.test(raw);
  const nameV = !nameI && (/^[UV]/.test(n) || /电压/.test(raw));
  const isI = nameI || (!nameV && isCurrByUnit(u) && !/^V|KV|伏/.test(u));
  const isV = !isI && (nameV || /^V|KV|伏/.test(u));
  // 零序：含“零”或 Z/0/3U/3I/UN/IN，且不是以 A/B/C 为相别字母的组合
  const isZero = /零/.test(raw) || /Z/.test(n) || /0/.test(n) || /^3[UI]/.test(n) || n === 'UN' || n === 'IN';
  if (isZero) return isI ? COL.I0 : COL.U0;
  const letters = (n.replace(/^[0-9]+/, '').replace(/^[3]?[UI]+/, '').replace(/[0-9]+$/, ''));
  let phases = 0, ph = '';
  for (const c of ['A', 'B', 'C']) if (letters.includes(c)) { phases++; ph = c; }
  if (phases === 1 && COL[ph]) return COL[ph];
  return EXTRA[idx % EXTRA.length];
}
function isCurrByUnit(u) { return u === 'A' || u === 'KA' || u === 'MA'; }

// ============================================================================
// 状态
// ============================================================================
const state = {
  cfg: { lastDir: '', correction: { swapAC: false, invertI: false }, recursive: false },
  ws: { dir: '', recursive: false, entries: [], summary: {}, notices: [], activePath: null, filter: 'all', query: '' },
  rec: null, autoMapping: null, mapping: null, userMapping: null,
  correction: { swapAC: false, invertI: false },
  diag: null,
  region: null, sel: null, regionBusy: false, regionSeq: 0,
  view: { t0: 0, t1: 1 },
  gains: {},
  pinned: null,            // 固定游标（时间 ms，相对触发）
  hover: { t: null, x: -1, y: -1, inside: false, lane: -1 },
  drag: null,              // {type:'select'|'pan', x0, x, view0, view1}
  mode: 'select',
  tab: 'diag',
  showAllDigital: false,
  phase: { a: null, b: null, user: false },
  layout: null,
  primed: null,            // 派生缓存（relT, colors, chMax, energy, digActive）
  loadingRec: false,
  booted: false,
};

// ============================================================================
// 工作区（文件夹批量）
// ============================================================================
function corrQuery() {
  const c = state.correction;
  return 'swapAC=' + (c.swapAC ? '1' : '0') + '&invertI=' + (c.invertI ? '1' : '0');
}
function saveConfig() {
  state.cfg.lastDir = state.ws.dir || state.cfg.lastDir;
  state.cfg.correction = { ...state.correction };
  state.cfg.recursive = state.ws.recursive;
  apiPost('/api/config', state.cfg).catch(() => {});
}

async function loadWorkspace(dir, opts = {}) {
  dir = (dir || '').trim().replace(/^"|"$/g, '');
  if (!dir) { toast('请输入或选择录波文件夹', true); return; }
  const recursive = opts.recursive != null ? opts.recursive : $('chk-recursive').checked;
  setBusy(true, '正在扫描并初步分析录波文件…');
  try {
    const res = await apiGet('/api/list?dir=' + encodeURIComponent(dir) + '&recursive=' + (recursive ? 1 : 0) + '&' + corrQuery());
    state.ws.dir = res.dir;
    state.ws.recursive = !!res.recursive;
    state.ws.entries = res.entries || [];
    state.ws.summary = res.summary || {};
    state.ws.notices = res.notices || [];
    const dh = $('dir-hint');
    if (dh) {
      dh.innerHTML = `当前工作区：<b>${esc(res.dir)}</b>（${res.count || 0} 份录波）`;
      dh.title = res.dir;
    }
    $('chk-recursive').checked = state.ws.recursive;
    saveConfig();
    renderWorkspaceHead(res);
    renderFileList();
    $('btn-export-summary').disabled = state.ws.entries.length === 0;
    if (res.notices && res.notices.length) toast(res.notices[0], false, 5000);
    if (opts.openFirst && state.ws.entries.length && !opts.keepActive) {
      const first = state.ws.entries.find((e) => e.ok) || state.ws.entries[0];
      if (first) await openFile(first.path, { fromWorkspace: true });
    }
  } catch (e) {
    toast('加载文件夹失败：' + e.message, true);
  } finally {
    setBusy(false);
  }
}

function renderWorkspaceHead(res) {
  $('ws-count').textContent = (res.count || 0) + ' 份';
  const s = res.summary || {};
  const chips = [];
  chips.push(`<span class="sum-chip">共 ${res.count || 0} 份</span>`);
  if (s.ground) chips.push(`<span class="sum-chip">接地 ${s.ground}</span>`);
  if (s.short) chips.push(`<span class="sum-chip">短路 ${s.short}</span>`);
  const other = (s.other || 0) + (s.open || 0);
  if (other) chips.push(`<span class="sum-chip">失压/扰动 ${other}</span>`);
  if (s.normal) chips.push(`<span class="sum-chip">正常 ${s.normal}</span>`);
  if (s.inZone) chips.push(`<span class="sum-chip">区内 ${s.inZone}</span>`);
  if (s.outZone) chips.push(`<span class="sum-chip">区外 ${s.outZone}</span>`);
  $('ws-summary').innerHTML = chips.join('');
}

function filteredEntries() {
  const q = state.ws.query.trim().toLowerCase();
  return state.ws.entries.filter((e) => {
    const b = e.brief;
    if (state.ws.filter !== 'all') {
      const g = b ? b.group : 'other';
      if (state.ws.filter === 'other') { if (!(g === 'other' || g === 'open')) return false; }
      else if (g !== state.ws.filter) return false;
    }
    if (q) {
      const hay = ((e.name || '') + ' ' + (e.device || '') + ' ' + (b ? b.type + ' ' + b.short : '')).toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
}

function renderFileList() {
  const list = $('file-list');
  const items = filteredEntries();
  if (!state.ws.entries.length) {
    list.innerHTML = '<div class="empty-hint">该文件夹中没有找到 .cfg 录波文件。<br>请确认选择的是包含 COMTRADE 配置文件的目录。</div>';
    return;
  }
  if (!items.length) {
    list.innerHTML = '<div class="empty-hint">没有符合当前筛选条件的文件</div>';
    return;
  }
  const html = items.map((e) => {
    const b = e.brief;
    const active = e.path === state.ws.activePath ? ' active' : '';
    let badge = '<span class="fi-badge g-other">未分析</span>';
    let meta = '';
    if (!e.ok && e.error) {
      badge = '<span class="fi-badge g-other">读取失败</span>';
      meta = `<span class="fi-err" title="${esc(e.error)}">${esc(e.error)}</span>`;
    } else if (b) {
      const g = groupOf(b.category);
      badge = `<span class="fi-badge g-${g}">${esc(b.short || b.type)}</span>`;
      const zCls = dirClass(b.dirResult);
      const zTxt = b.dirResult === '区内' || b.dirResult === '区外' ? b.dirLabel : '方向 —';
      meta = `<span class="fi-zone ${zCls}">${esc(zTxt)}</span><span style="margin-left:auto">${Math.round((b.confidence || 0) * 100)}% · ${esc(b.level || '')}</span>`;
    }
    const time = e.modTime ? shortDate(e.modTime) : '';
    const sub = e.device || e.station || e.rel || '';
    const tip = b ? (b.type + (b.faultPhase && b.faultPhase !== '—' ? ' · ' + b.faultPhase : '') + '\n' + b.summary) : (e.error || '');
    return `<div class="file-item${active}${e.ok ? '' : ' disabled'}" data-path="${esc(e.path)}" title="${esc(tip)}">
      <div class="fi-top"><span class="fi-time">${esc(time)}</span>${badge}</div>
      <div class="fi-name">${esc(e.name.replace(/\.cfg$/i, ''))}</div>
      <div class="fi-meta"><span class="fi-dev" style="overflow:hidden;text-overflow:ellipsis">${esc(sub)}</span>${meta}</div>
    </div>`;
  }).join('');
  list.innerHTML = html;
}

function setActiveInList() {
  document.querySelectorAll('.file-item').forEach((el) => {
    el.classList.toggle('active', el.dataset.path === state.ws.activePath);
  });
}

// ============================================================================
// 打开 / 加载录波
// ============================================================================
async function openFile(path, opts = {}) {
  if (!path) return;
  state.ws.activePath = path;
  setActiveInList();
  $('btn-report').disabled = true;
  $('wave-loading').hidden = false;
  state.loadingRec = true;
  try {
    const res = await apiGet('/api/record?file=' + encodeURIComponent(path));
    const rec = res.record;
    state.rec = rec;
    state.autoMapping = res.autoMapping;
    if (!state.userMapping) state.mapping = res.autoMapping;
    state.region = null; state.sel = null; state.pinned = null;
    state.regionSeq++;
    initRecordCache(rec);
    state.view = { t0: state.primed.relT[0], t1: state.primed.relT[rec.sampleCount - 1] };
    state.gains = {};
    state.phase = { a: null, b: null, user: false };
    $('wave-empty').hidden = true;
    $('btn-report').disabled = false;
    renderTopCurrent();
    await diagnoseCurrent();
    renderInfobar();
    if (state.tab === 'measure') renderMeasure();
    if (state.tab === 'phase') renderPhase();
    if (state.tab === 'cursor') renderCursor();
    scheduleDraw();
  } catch (e) {
    toast('打开录波失败：' + e.message, true);
  } finally {
    state.loadingRec = false;
    $('wave-loading').hidden = true;
  }
}

function initRecordCache(rec) {
  const n = rec.sampleCount, na = rec.analog.length;
  const relT = new Float64Array(n);
  for (let i = 0; i < n; i++) relT[i] = rec.timesMs[i] - rec.triggerOfsMs;
  const colors = rec.analog.map((a, i) => guessColor(a.name, a.unit, i));
  const chMax = new Array(na).fill(0);
  const energy = new Float64Array(n);
  for (let c = 0; c < na; c++) {
    const arr = rec.analogData[c];
    let m = 0;
    for (let i = 0; i < n; i++) { const a = Math.abs(arr[i]); if (a > m) m = a; }
    chMax[c] = m || 1;
  }
  const inv = chMax.map((m) => 1 / m);
  for (let i = 0; i < n; i++) {
    let s = 0;
    for (let c = 0; c < na; c++) { const v = rec.analogData[c][i] * inv[c]; s += v * v; }
    energy[i] = Math.sqrt(s / Math.max(1, na));
  }
  const digActive = rec.digital.map((_, c) => {
    const arr = rec.digitalData[c];
    if (!arr) return false;
    for (let i = 1; i < n; i++) if (arr[i] !== arr[0]) return true;
    return false;
  });
  state.primed = { relT, colors, chMax, energy, digActive };
}

async function diagnoseCurrent() {
  const rec = state.rec;
  if (!rec) return;
  try {
    const d = await apiPost('/api/diagnose', {
      file: rec.path,
      mapping: state.userMapping || null,
      useAuto: !state.userMapping,
      correction: state.correction,
    });
    state.diag = d;
    if (!state.userMapping) state.mapping = d.mapping;
    renderDiag();
    renderTopCurrent();
    renderInfobar();
    renderMeasure();
    renderPhase();
    if (state.tab === 'cursor') renderCursor();
    scheduleDraw();
    scheduleOverview();
  } catch (e) {
    toast('分析失败：' + e.message, true);
  }
}

// ============================================================================
// 顶栏 / 信息条
// ============================================================================
function renderTopCurrent() {
  const el = $('top-current');
  const rec = state.rec, d = state.diag;
  if (!rec) { el.innerHTML = '<span class="muted">尚未打开录波文件</span>'; return; }
  const corr = state.correction.swapAC || state.correction.invertI;
  el.innerHTML = `<div class="tc-file">
    <span class="tc-name" title="${esc(rec.path)}">${esc(rec.name)}</span>
    <span class="tc-tag">${esc(rec.device || rec.station || 'COMTRADE')}</span>
    ${d ? `<span class="tc-tag">${esc(d.diagnosis.short)}${d.diagnosis.faultPhases && d.diagnosis.faultPhases !== '—' ? ' · ' + esc(d.diagnosis.faultPhases) : ''}${d.diagnosis.direction.result === '区内' || d.diagnosis.direction.result === '区外' ? ' · ' + esc(d.diagnosis.direction.label) : ''}</span>` : ''}
    ${corr ? `<span class="tc-tag warn" title="分析已启用电流接线校正：${esc(d ? d.correctionText : '')}">接线已校正</span>` : ''}
  </div>`;
}

function renderInfobar() {
  const el = $('infobar'), rec = state.rec, d = state.diag;
  if (!rec) { el.innerHTML = '<div class="info-empty">打开一份录波后，这里显示装置、时标与诊断结论摘要</div>'; return; }
  const corr = state.correction.swapAC || state.correction.invertI;
  const chips = [];
  chips.push(`<span class="info-chip">额定 <b>${fmtNum(rec.lineFreq)} Hz</b></span>`);
  chips.push(`<span class="info-chip">采样率 <b>${fmtNum(rec.sampleRate)} Hz</b></span>`);
  chips.push(`<span class="info-chip">采样点 <b>${rec.sampleCount}</b></span>`);
  chips.push(`<span class="info-chip">时长 <b>${rec.durationMs.toFixed(1)} ms</b></span>`);
  chips.push(`<span class="info-chip">模拟 <b>${rec.analog.length}</b> / 开关 <b>${rec.digital.length}</b></span>`);
  if (rec.device) chips.push(`<span class="info-chip">装置 <b>${esc(rec.device)}</b></span>`);
  if (corr) chips.push(`<span class="info-chip corr">${esc(d ? d.correctionText : '接线校正已启用')}（仅分析）</span>`);
  el.innerHTML = `<div class="info-file"><b title="${esc(rec.name)}">${esc(rec.name)}</b><span title="录波起点 ${esc(rec.startTime)}">起点 ${esc(rec.startTime)} · 触发 ${esc(rec.triggerTime)}</span></div>
    <div class="info-chips">${chips.join('')}</div>`;
}

// ============================================================================
// 波形绘制
// ============================================================================
const waveCanvas = $('wave'), waveCtx = waveCanvas.getContext('2d');
const ovCanvas = $('overview'), ovCtx = ovCanvas.getContext('2d');
let drawQueued = false, ovQueued = false;
function scheduleDraw() { if (drawQueued) return; drawQueued = true; requestAnimationFrame(() => { drawQueued = false; drawWave(); }); }
function scheduleOverview() { if (ovQueued) return; ovQueued = true; requestAnimationFrame(() => { ovQueued = false; drawOverview(); }); }

function resizeCanvas(canvas, ctx) {
  const dpr = window.devicePixelRatio || 1;
  const w = canvas.clientWidth, h = canvas.clientHeight;
  if (w <= 0 || h <= 0) return null;
  if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
    canvas.width = Math.round(w * dpr); canvas.height = Math.round(h * dpr);
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  return { w, h };
}

function visibleRange() {
  const rec = state.rec, relT = state.primed.relT, n = rec.sampleCount;
  let i1 = lowerBound(relT, state.view.t0) - 1; if (i1 < 0) i1 = 0;
  let i2 = upperBound(relT, state.view.t1) + 1; if (i2 > n) i2 = n;
  return [i1, i2];
}
function lowerBound(arr, v) { let lo = 0, hi = arr.length; while (lo < hi) { const m = (lo + hi) >> 1; if (arr[m] < v) lo = m + 1; else hi = m; } return lo; }
function upperBound(arr, v) { let lo = 0, hi = arr.length; while (lo < hi) { const m = (lo + hi) >> 1; if (arr[m] <= v) lo = m + 1; else hi = m; } return lo; }

function timeToX(t) {
  const L = state.layout; if (!L) return 0;
  return L.plotL + (t - state.view.t0) / (state.view.t1 - state.view.t0) * L.plotW;
}
function xToTime(x) {
  const L = state.layout; if (!L) return 0;
  return state.view.t0 + (x - L.plotL) / L.plotW * (state.view.t1 - state.view.t0);
}
function sampleAtTime(t) {
  const relT = state.primed.relT, n = relT.length;
  if (t <= relT[0]) return 0;
  if (t >= relT[n - 1]) return n - 1;
  const i = lowerBound(relT, t);
  return i;
}
function analogValueAt(ch, t) {
  const relT = state.primed.relT, arr = state.rec.analogData[ch], n = relT.length;
  if (t < relT[0] || t > relT[n - 1]) return null;
  const i = clamp(lowerBound(relT, t), 1, n - 1);
  const t0 = relT[i - 1], t1 = relT[i];
  const f = t1 > t0 ? (t - t0) / (t1 - t0) : 0;
  return arr[i - 1] + (arr[i] - arr[i - 1]) * f;
}
function activeLayout(w, h) {
  const rec = state.rec, pr = state.primed;
  const nAnalog = rec.analog.length;
  const digChans = [];
  for (let c = 0; c < rec.digital.length; c++) {
    if (state.showAllDigital || pr.digActive[c]) digChans.push(c);
  }
  const maxRows = 8;
  const shownDig = digChans.slice(0, maxRows);
  const digRowH = 15;
  const digPadTop = 8;
  const digBodyH = shownDig.length ? (shownDig.length * digRowH + 14) : 26;
  const digH = digBodyH + digPadTop;
  const plotL = 122, plotR = 14, rulerH = 26, footH = 6;
  const analogTop = rulerH + 2;
  const analogBottom = Math.max(analogTop + 40, nAnalog ? h - digH - footH : h - footH - 10);
  const laneH = nAnalog ? (analogBottom - analogTop) / nAnalog : 0;
  return { w, h, plotL, plotR, plotW: Math.max(10, w - plotL - plotR), rulerH, analogTop, analogBottom, laneH, nAnalog, digChans, shownDig, digTop: analogBottom, digRowH, digPadTop, digBodyH, digH, footH, yBottom: h - footH };
}

function niceStep(span, target) {
  const raw = span / Math.max(1, target);
  const p = Math.pow(10, Math.floor(Math.log10(raw)));
  const m = raw / p;
  let s;
  if (m <= 1.2) s = 1; else if (m <= 2.2) s = 2; else if (m <= 5.5) s = 5; else s = 10;
  return s * p;
}
function axisDecimals(step) {
  if (step >= 10) return 0;
  if (step >= 1) return step % 1 === 0 ? 0 : 1;
  const d = Math.ceil(-Math.log10(step));
  return d + (Math.abs(step / Math.pow(10, -d) - Math.round(step / Math.pow(10, -d))) > 1e-6 ? 1 : 0);
}

function drawWave() {
  if (!state.rec) { waveCtx.clearRect(0, 0, waveCanvas.width, waveCanvas.height); return; }
  const size = resizeCanvas(waveCanvas, waveCtx);
  if (!size) return;
  const ctx = waveCtx, { w, h } = size;
  const L = activeLayout(w, h);
  state.layout = L;
  const rec = state.rec, pr = state.primed, relT = pr.relT, n = rec.sampleCount;
  const { plotL, plotW, plotR, rulerH, analogTop, analogBottom, laneH, nAnalog } = L;
  const plotRgt = plotL + plotW;
  const [iL, iR] = visibleRange();
  const t0 = state.view.t0, t1 = state.view.t1, span = t1 - t0;
  const tToX = (t) => plotL + (t - t0) / span * plotW;

  ctx.fillStyle = '#0b1322';
  ctx.fillRect(0, 0, w, h);

  // ---------------- 模拟量通道 ----------------
  for (let lane = 0; lane < nAnalog; lane++) {
    const ch = lane, an = rec.analog[ch], color = pr.colors[ch];
    const y0 = analogTop + lane * laneH, y1 = y0 + laneH, cy = y0 + laneH / 2;
    // 背景（交替）
    if (state.hover.lane === lane) { ctx.fillStyle = 'rgba(96,165,250,0.08)'; ctx.fillRect(plotL, y0, plotW, laneH); }
    else if (lane % 2 === 1) { ctx.fillStyle = 'rgba(255,255,255,0.018)'; ctx.fillRect(plotL, y0, plotW, laneH); }
    // 分隔线
    ctx.strokeStyle = 'rgba(148,163,184,0.14)'; ctx.lineWidth = 1;
    ctx.beginPath(); ctx.moveTo(0, Math.round(y0) + 0.5); ctx.lineTo(w, Math.round(y0) + 0.5); ctx.stroke();

    // 纵向量程：可见范围极值（对称）+ 增益
    const arr = rec.analogData[ch];
    let m = 0;
    for (let i = iL; i < iR; i++) { const a = Math.abs(arr[i]); if (a > m) m = a; }
    if (m < 1e-12) m = 1;
    const gain = state.gains[ch] || 1;
    const yMax = m * 1.10 / gain;
    const yScale = (laneH / 2 - 7) / yMax;

    // 数量级提示（右上）
    ctx.font = '10.5px ' + monoFont;
    ctx.fillStyle = 'rgba(148,163,184,0.75)';
    ctx.textAlign = 'right'; ctx.textBaseline = 'top';
    ctx.fillText('±' + fmtNum(yMax) + (an.unit ? ' ' + an.unit : ''), plotRgt - 5, y0 + 4);

    // 零线
    ctx.strokeStyle = 'rgba(148,163,184,0.22)';
    ctx.setLineDash([]);
    ctx.beginPath(); ctx.moveTo(plotL, Math.round(cy) + 0.5); ctx.lineTo(plotRgt, Math.round(cy) + 0.5); ctx.stroke();

    // 波形（裁剪到绘图区）
    ctx.save();
    ctx.beginPath(); ctx.rect(plotL, y0 + 1, plotW, laneH - 2); ctx.clip();
    ctx.strokeStyle = color; ctx.fillStyle = color; ctx.lineWidth = Math.min(1.8, Math.max(1.1, (window.devicePixelRatio || 1) * 0.9));
    ctx.lineJoin = 'round'; ctx.lineCap = 'round';
    const nVis = iR - iL;
    if (nVis > plotW * 2.2) {
      // 像素列 min/max 抽取
      ctx.beginPath();
      const cols = Math.ceil(plotW);
      for (let px = 0; px < cols; px++) {
        const x = plotL + px;
        const ta = t0 + px / plotW * span, tb = t0 + (px + 1) / plotW * span;
        let a = lowerBound(relT, ta), b = upperBound(relT, tb);
        if (b <= a) b = Math.min(n, a + 1);
        if (a >= n) break;
        let mn = Infinity, mx = -Infinity;
        for (let i = a; i < b; i++) { const v = arr[i]; if (v < mn) mn = v; if (v > mx) mx = v; }
        if (mn === Infinity) continue;
        const ya = cy - clamp(mx, -yMax, yMax) * yScale, yb = cy - clamp(mn, -yMax, yMax) * yScale;
        ctx.moveTo(x + 0.5, ya); ctx.lineTo(x + 0.5, yb + (ya === yb ? 0.8 : 0));
      }
      ctx.stroke();
    } else {
      ctx.beginPath();
      let started = false;
      for (let i = iL; i < iR; i++) {
        const x = tToX(relT[i]);
        const yv = cy - arr[i] * yScale;
        if (!started) { ctx.moveTo(x, yv); started = true; } else ctx.lineTo(x, yv);
      }
      ctx.stroke();
    }
    ctx.restore();

    // 左侧标签：色条 + 名称 + 实时值
    ctx.fillStyle = color;
    ctx.fillRect(8, y0 + Math.max(6, (laneH - 26) / 2), 3, 26);
    ctx.textAlign = 'left'; ctx.textBaseline = 'top';
    ctx.font = '600 12px ' + sansFont;
    ctx.fillStyle = '#e2e8f0';
    ctx.fillText(an.name, 17, y0 + Math.max(4, (laneH - 30) / 2));
    const cv = state.hover.inside && state.hover.t != null ? analogValueAt(ch, state.hover.t) : (state.pinned != null ? analogValueAt(ch, state.pinned) : null);
    ctx.font = '11.5px ' + monoFont;
    ctx.fillStyle = cv == null ? 'rgba(148,163,184,0.55)' : color;
    const valTxt = cv == null ? '—' : fmtNum(cv) + (an.unit ? ' ' + an.unit : '');
    ctx.fillText(valTxt, 17, y0 + Math.max(4, (laneH - 30) / 2) + 16);
  }
  // 模拟区底线
  if (nAnalog) {
    ctx.strokeStyle = 'rgba(148,163,184,0.28)'; ctx.beginPath();
    ctx.moveTo(0, Math.round(analogBottom) + 0.5); ctx.lineTo(w, Math.round(analogBottom) + 0.5); ctx.stroke();
  }

  // ---------------- 开关量区 ----------------
  const digTop = L.digTop;
  ctx.fillStyle = 'rgba(255,255,255,0.025)';
  ctx.fillRect(0, digTop, w, h - digTop);
  ctx.strokeStyle = 'rgba(148,163,184,0.14)'; ctx.lineWidth = 1;
  ctx.beginPath(); ctx.moveTo(0, Math.round(digTop) + 0.5); ctx.lineTo(w, Math.round(digTop) + 0.5); ctx.stroke();
  ctx.textAlign = 'left'; ctx.textBaseline = 'top';
  ctx.font = '600 10.5px ' + sansFont;
  ctx.fillStyle = 'rgba(148,163,184,0.8)';
  if (!L.shownDig.length) {
    ctx.fillText(rec.digital.length ? '开关量：无变位通道（点击工具栏「开关量：变位」查看全部）' : '无开关量通道', plotL, digTop + 8);
  } else {
    // 标题行
    const digScope = state.showAllDigital
      ? ` · 全部 ${L.shownDig.length}/${L.digChans.length} 路`
      : (L.digChans.length > L.shownDig.length ? ` · 显示前 ${L.shownDig.length}/${L.digChans.length} 个变位通道` : ' · 变位通道');
    ctx.fillText('开关量（1 绿 / 0 红）' + digScope, plotL, digTop + 3);
    const rowTop0 = digTop + L.digPadTop + 8;
    const DIG_ON = '#4ade80', DIG_OFF = '#f87171', DIG_EDGE = 'rgba(226,232,240,0.7)';
    L.shownDig.forEach((dc, r) => {
      const ry = rowTop0 + r * L.digRowH, rh = L.digRowH - 2, dch = rec.digital[dc];
      ctx.fillStyle = '#cbd5e1'; ctx.font = '11px ' + sansFont; ctx.textBaseline = 'middle';
      ctx.fillText(dch.name, 12, ry + rh / 2 + 0.5);
      // 行背景
      ctx.fillStyle = 'rgba(148,163,184,0.05)'; ctx.fillRect(plotL, ry + 1, plotW, rh - 2);
      // 阶梯波形：按电平分段着色，1=绿、0=红，跳变处用亮线标出
      ctx.save(); ctx.beginPath(); ctx.rect(plotL, ry, plotW, rh); ctx.clip();
      const arr = rec.digitalData[dc];
      const hiY = ry + 3, loY = ry + rh - 3;
      ctx.lineWidth = 1.8;
      let segStart = null, segVal = null;
      const drawSeg = (x0, x1, val) => {
        if (x0 == null || x1 == null) return;
        ctx.strokeStyle = val ? DIG_ON : DIG_OFF;
        ctx.beginPath(); ctx.moveTo(x0, val ? hiY : loY); ctx.lineTo(x1, val ? hiY : loY); ctx.stroke();
      };
      for (let i = iL; i < iR; i++) {
        const x = tToX(relT[i]), val = arr[i] ? 1 : 0;
        if (segStart == null) { segStart = x; segVal = val; continue; }
        if (val !== segVal) {
          drawSeg(segStart, x, segVal);
          ctx.strokeStyle = DIG_EDGE; ctx.lineWidth = 1;
          ctx.beginPath(); ctx.moveTo(x, segVal ? hiY : loY); ctx.lineTo(x, val ? hiY : loY); ctx.stroke();
          ctx.lineWidth = 1.8;
          segStart = x; segVal = val;
        }
      }
      if (segStart != null) drawSeg(segStart, tToX(relT[Math.max(iL, iR - 1)]), segVal);
      ctx.restore();
    });
  }

  // ---------------- 时间刻度尺 ----------------
  ctx.fillStyle = '#0d1628'; ctx.fillRect(0, 0, w, rulerH);
  ctx.strokeStyle = 'rgba(148,163,184,0.22)'; ctx.beginPath(); ctx.moveTo(0, rulerH + 0.5); ctx.lineTo(w, rulerH + 0.5); ctx.stroke();
  const step = niceStep(span, Math.max(4, Math.min(12, plotW / 95)));
  const dec = axisDecimals(step);
  ctx.font = '11px ' + monoFont; ctx.textBaseline = 'middle'; ctx.textAlign = 'center';
  const startTick = Math.ceil(t0 / step) * step;
  for (let t = startTick; t <= t1 + step * 1e-6; t += step) {
    const x = tToX(t);
    if (x < plotL - 1 || x > plotRgt + 1) continue;
    ctx.fillStyle = 'rgba(148,163,184,0.4)';
    ctx.fillRect(Math.round(x), rulerH - 7, 1, 7);
    ctx.fillStyle = '#94a3b8';
    ctx.fillText(t.toFixed(dec), x, 11);
    // 纵向网格
    ctx.fillStyle = 'rgba(148,163,184,0.055)';
    ctx.fillRect(Math.round(x), rulerH + 1, 1, h - rulerH - 1);
  }
  ctx.textAlign = 'right'; ctx.fillStyle = '#64748b'; ctx.font = '10.5px ' + sansFont;
  ctx.fillText('t / ms（相对触发）', w - 10, 11);

  // ---------------- 事件区间底色 ----------------
  const dg = state.diag;
  if (dg && dg.event && dg.event.found) {
    const ex1 = Math.max(plotL, tToX(dg.event.t1)), ex2 = Math.min(plotRgt, tToX(dg.event.t2));
    if (ex2 > ex1) {
      ctx.save();
      ctx.beginPath(); ctx.rect(plotL, rulerH + 1, plotW, h - rulerH - 1); ctx.clip();
      ctx.fillStyle = 'rgba(251,191,36,0.055)';
      ctx.fillRect(ex1, rulerH + 1, ex2 - ex1, h - rulerH - 1);
      ctx.strokeStyle = 'rgba(251,191,36,0.45)'; ctx.setLineDash([4, 4]); ctx.lineWidth = 1;
      ctx.beginPath(); ctx.moveTo(Math.round(ex1) + 0.5, rulerH + 1); ctx.lineTo(Math.round(ex1) + 0.5, h); ctx.stroke();
      ctx.beginPath(); ctx.moveTo(Math.round(ex2) + 0.5, rulerH + 1); ctx.lineTo(Math.round(ex2) + 0.5, h); ctx.stroke();
      ctx.restore();
      // 事件标签
      ctx.setLineDash([]);
      const lab = '扰动事件 ' + fmtMsPlain(dg.event.t1, 1) + ' ~ ' + fmtMsPlain(dg.event.t2, 1) + ' ms';
      ctx.font = '600 10.5px ' + sansFont;
      const tw = ctx.measureText(lab).width + 12;
      let lx = clamp((ex1 + ex2) / 2 - tw / 2, plotL + 2, plotRgt - tw - 2);
      ctx.fillStyle = 'rgba(120,53,15,0.92)'; ctx.fillRect(lx, rulerH + 4, tw, 17);
      ctx.fillStyle = '#fde68a'; ctx.textAlign = 'left'; ctx.textBaseline = 'middle';
      ctx.fillText(lab, lx + 6, rulerH + 13);
    }
  }

  // ---------------- 选区 ----------------
  const sel = state.sel;
  if (sel) {
    const s1 = relT[sel.i1], s2 = relT[sel.i2 - 1];
    const sx1 = Math.max(plotL, tToX(s1)), sx2 = Math.min(plotRgt, tToX(s2));
    if (sx2 > sx1) {
      ctx.fillStyle = 'rgba(59,130,246,0.15)';
      ctx.fillRect(sx1, rulerH + 1, sx2 - sx1, h - rulerH - 1 - (L.footH || 0));
      ctx.fillStyle = 'rgba(96,165,250,0.9)';
      ctx.fillRect(Math.round(sx1), rulerH + 1, 1.5, h - rulerH - 1 - (L.footH || 0));
      ctx.fillRect(Math.round(sx2) - 1.5, rulerH + 1, 1.5, h - rulerH - 1 - (L.footH || 0));
      // 顶部标签
      const txt = '选区 ' + (relT[sel.i2 - 1] - relT[sel.i1]).toFixed(2) + ' ms';
      ctx.font = '600 10.5px ' + sansFont;
      const tw = ctx.measureText(txt).width + 12;
      const lx = clamp((sx1 + sx2) / 2 - tw / 2, plotL + 2, plotRgt - tw - 2);
      ctx.fillStyle = 'rgba(30,64,175,0.94)'; ctx.fillRect(lx, rulerH + 4, tw, 17);
      ctx.fillStyle = '#dbeafe'; ctx.textAlign = 'left'; ctx.textBaseline = 'middle';
      ctx.fillText(txt, lx + 6, rulerH + 13);
    }
  }
  // 拖动预览
  if (state.drag && state.drag.type === 'select') {
    const a = clamp(state.drag.x0, plotL, plotRgt), b = clamp(state.drag.x, plotL, plotRgt);
    const x = Math.min(a, b), ww = Math.abs(b - a);
    if (ww > 1) {
      ctx.fillStyle = 'rgba(59,130,246,0.13)'; ctx.fillRect(x, rulerH + 1, ww, h - rulerH - 1 - L.footH);
      ctx.strokeStyle = 'rgba(147,197,253,0.95)'; ctx.lineWidth = 1; ctx.setLineDash([5, 4]);
      ctx.strokeRect(Math.round(x) + 0.5, rulerH + 1.5, Math.round(ww), h - rulerH - 3 - L.footH);
      ctx.setLineDash([]);
      const ta = xToTime(a), tb = xToTime(b);
      const txt = 'Δt = ' + Math.abs(tb - ta).toFixed(2) + ' ms';
      ctx.font = '600 11px ' + monoFont;
      const tw = ctx.measureText(txt).width + 12;
      const cx = clamp((a + b) / 2, plotL + tw / 2 + 2, plotRgt - tw / 2 - 2);
      ctx.fillStyle = 'rgba(30,64,175,0.96)'; ctx.fillRect(cx - tw / 2, rulerH + 24, tw, 19);
      ctx.fillStyle = '#fff'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
      ctx.fillText(txt, cx, rulerH + 34);
    }
  }

  // ---------------- 触发线 T0 ----------------
  if (t0 <= 0 && t1 >= 0) {
    const x = Math.round(tToX(0)) + 0.5;
    ctx.strokeStyle = 'rgba(248,113,113,0.55)'; ctx.lineWidth = 1; ctx.setLineDash([6, 4]);
    ctx.beginPath(); ctx.moveTo(x, rulerH + 1); ctx.lineTo(x, h); ctx.stroke();
    ctx.setLineDash([]);
    ctx.fillStyle = 'rgba(185,28,28,0.92)'; ctx.fillRect(x - 13, rulerH + 24, 27, 16);
    ctx.fillStyle = '#fff'; ctx.font = '600 10px ' + sansFont; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
    ctx.fillText('T0', x + 0.5, rulerH + 32);
  }

  // ---------------- 固定游标 A ----------------
  if (state.pinned != null && state.pinned >= t0 && state.pinned <= t1) {
    const x = Math.round(tToX(state.pinned)) + 0.5;
    ctx.strokeStyle = 'rgba(251,191,36,0.95)'; ctx.lineWidth = 1.4; ctx.setLineDash([]);
    ctx.beginPath(); ctx.moveTo(x, rulerH + 1); ctx.lineTo(x, h); ctx.stroke();
    ctx.fillStyle = '#f59e0b';
    ctx.beginPath(); ctx.moveTo(x - 5, rulerH + 1); ctx.lineTo(x + 5, rulerH + 1); ctx.lineTo(x, rulerH + 9); ctx.closePath(); ctx.fill();
    ctx.font = '600 10px ' + monoFont; ctx.textAlign = 'left'; ctx.textBaseline = 'bottom';
    ctx.fillStyle = '#fbbf24';
    ctx.fillText('A ' + fmtMs(state.pinned, 2), Math.min(x + 6, plotRgt - 80), h - 8);
  }

  // ---------------- 悬停十字线 ----------------
  const hv = state.hover;
  if (hv.inside && hv.t != null && hv.t >= t0 && hv.t <= t1) {
    const x = Math.round(tToX(hv.t)) + 0.5;
    ctx.strokeStyle = 'rgba(226,232,240,0.62)'; ctx.lineWidth = 1; ctx.setLineDash([3, 3]);
    ctx.beginPath(); ctx.moveTo(x, rulerH + 1); ctx.lineTo(x, h); ctx.stroke();
    ctx.setLineDash([]);
    // 时间标签
    const txt = fmtMsPlain(hv.t, dec > 1 ? 2 : 1) + ' ms';
    ctx.font = '600 11px ' + monoFont;
    const tw = ctx.measureText(txt).width + 12;
    const lx = clamp(x - tw / 2, plotL, plotRgt - tw);
    ctx.fillStyle = 'rgba(226,232,240,0.95)'; ctx.fillRect(lx, 2, tw, 18);
    ctx.fillStyle = '#0b1322'; ctx.textAlign = 'left'; ctx.textBaseline = 'middle';
    ctx.fillText(txt, lx + 6, 11.5);
  }
}

// ============================================================================
// 总览条
// ============================================================================
function drawOverview() {
  if (!state.rec) { ovCtx.clearRect(0, 0, ovCanvas.width, ovCanvas.height); return; }
  const size = resizeCanvas(ovCanvas, ovCtx);
  if (!size) return;
  const ctx = ovCtx, { w, h } = size, rec = state.rec, pr = state.primed, relT = pr.relT;
  ctx.clearRect(0, 0, w, h);
  const padL = 4, padR = 4, W = w - padL - padR;
  const tMin = relT[0], tMax = relT[relT.length - 1], span = tMax - tMin || 1;
  const tToX = (t) => padL + (t - tMin) / span * W;
  const top = 4, bot = h - 4, mid = (top + bot) / 2;
  // 能量包络
  const n = rec.sampleCount, cols = Math.max(20, Math.floor(W));
  ctx.beginPath(); ctx.moveTo(padL, bot);
  for (let c = 0; c < cols; c++) {
    const a = Math.floor(c / cols * n), b = Math.max(a + 1, Math.floor((c + 1) / cols * n));
    let mx = 0;
    for (let i = a; i < b && i < n; i++) if (pr.energy[i] > mx) mx = pr.energy[i];
    const y = bot - mx * (bot - top) * 0.92;
    ctx.lineTo(padL + (c + 0.5) / cols * W, y);
  }
  ctx.lineTo(padL + W, bot); ctx.closePath();
  const grad = ctx.createLinearGradient(0, top, 0, bot);
  grad.addColorStop(0, 'rgba(56,189,248,0.55)'); grad.addColorStop(1, 'rgba(56,189,248,0.10)');
  ctx.fillStyle = grad; ctx.fill();
  ctx.strokeStyle = 'rgba(125,211,252,0.85)'; ctx.lineWidth = 1; ctx.stroke();

  // 事件区间
  const dg = state.diag;
  if (dg && dg.event && dg.event.found) {
    const x1 = tToX(dg.event.t1), x2 = tToX(dg.event.t2);
    ctx.fillStyle = 'rgba(251,191,36,0.22)';
    ctx.fillRect(x1, top, Math.max(1, x2 - x1), bot - top);
  }
  // 选区
  const sel = state.sel;
  if (sel) {
    const x1 = tToX(relT[sel.i1]), x2 = tToX(relT[sel.i2 - 1]);
    ctx.fillStyle = 'rgba(59,130,246,0.35)';
    ctx.fillRect(x1, top, Math.max(1.5, x2 - x1), bot - top);
  }
  // 视口
  const vx1 = tToX(state.view.t0), vx2 = tToX(state.view.t1);
  ctx.fillStyle = 'rgba(255,255,255,0.07)';
  ctx.fillRect(vx1, 0, Math.max(3, vx2 - vx1), h);
  ctx.strokeStyle = 'rgba(226,232,240,0.9)'; ctx.lineWidth = 1.2;
  ctx.strokeRect(Math.round(vx1) + 0.5, 1.5, Math.max(3, vx2 - vx1), h - 3);
  ctx.fillStyle = '#e2e8f0';
  ctx.fillRect(vx1, 0, 3, h); ctx.fillRect(vx2 - 3, 0, 3, h);
  state.ovLayout = { padL, W, tMin, tMax, span, vx1, vx2 };
}

function ovXToTime(x) {
  const o = state.ovLayout; if (!o) return 0;
  return o.tMin + (x - o.padL) / o.W * o.span;
}

// ============================================================================
// 视图操作：缩放 / 平移 / 复位
// ============================================================================
function domain() { const relT = state.primed.relT; return [relT[0], relT[relT.length - 1]]; }
function minSpan() { return Math.max(0.25, 4 * 1000 / state.rec.sampleRate); }

function setView(t0, t1) {
  const [d0, d1] = domain();
  const full = d1 - d0;
  let span = clamp(t1 - t0, minSpan(), full);
  t0 = clamp(t0, d0, d1 - span);
  t1 = t0 + span;
  state.view = { t0, t1 };
  scheduleDraw(); scheduleOverview(); updateReadout();
}
function zoomTime(factor, centerT) {
  if (!state.rec) return;
  const { t0, t1 } = state.view, span = t1 - t0;
  const c = centerT == null ? (t0 + t1) / 2 : centerT;
  const ns = clamp(span * factor, minSpan(), domain()[1] - domain()[0]);
  const ratio = (c - t0) / span;
  setView(c - ratio * ns, c + (1 - ratio) * ns);
}
function zoomY(factor, ch) {
  if (!state.rec) return;
  const list = ch == null ? state.rec.analog.map((_, i) => i) : [ch];
  for (const c of list) {
    state.gains[c] = clamp((state.gains[c] || 1) * factor, 0.02, 500);
  }
  scheduleDraw();
}
function resetAll() {
  if (!state.rec) return;
  const [d0, d1] = domain();
  state.gains = {};
  state.view = { t0: d0, t1: d1 };
  scheduleDraw(); scheduleOverview(); updateReadout();
}
function panBy(dt) {
  const { t0, t1 } = state.view; setView(t0 + dt, t1 + dt);
}
function updateReadout() {
  const el = $('tb-readout');
  if (!state.rec) { el.innerHTML = ''; return; }
  const span = state.view.t1 - state.view.t0;
  const cyc = span / (1000 / state.rec.lineFreq);
  let s = `视窗 <b>${fmtMsPlain(span, 2)} ms</b>（${cyc.toFixed(2)} 周波）`;
  if (state.sel) {
    const relT = state.primed.relT;
    s += ` · 选区 <b>${fmtMsPlain(relT[state.sel.i2 - 1] - relT[state.sel.i1], 2)} ms</b>`;
  }
  if (state.pinned != null) s += ` · 游标A <b>${fmtMsPlain(state.pinned, 2)} ms</b>`;
  el.innerHTML = s;
}

// ============================================================================
// 指针交互
// ============================================================================
function localPos(e, canvas) {
  const r = canvas.getBoundingClientRect();
  return { x: e.clientX - r.left, y: e.clientY - r.top };
}

waveCanvas.addEventListener('pointerdown', (e) => {
  if (!state.rec) return;
  const { x, y } = localPos(e, waveCanvas);
  const L = state.layout; if (!L) return;
  waveCanvas.setPointerCapture(e.pointerId);
  if (e.button === 1 || state.mode === 'pan' || (e.button === 0 && e.altKey)) {
    state.drag = { type: 'pan', x0: x, x, view0: state.view.t0, view1: state.view.t1 };
    waveCanvas.classList.add('panning');
    e.preventDefault();
    return;
  }
  if (e.button !== 0) return;
  if (x < L.plotL - 60 || x > L.plotL + L.plotW + 8) { return; }
  state.drag = { type: 'select', x0: clamp(x, L.plotL, L.plotL + L.plotW), x: clamp(x, L.plotL, L.plotL + L.plotW), moved: false };
});

waveCanvas.addEventListener('pointermove', (e) => {
  if (!state.rec) return;
  const { x, y } = localPos(e, waveCanvas);
  const L = state.layout; if (!L) return;
  // 悬停位置
  const inPlot = x >= L.plotL && x <= L.plotL + L.plotW && y >= 0 && y <= L.h;
  state.hover.x = x; state.hover.y = y; state.hover.inside = inPlot || !!state.drag;
  if (x >= L.plotL && x <= L.plotL + L.plotW) {
    state.hover.t = clamp(xToTime(x), state.view.t0, state.view.t1);
  } else if (inPlot) {
    state.hover.t = x < L.plotL ? state.view.t0 : state.view.t1;
  } else state.hover.t = null;
  // 所在通道
  state.hover.lane = -1;
  if (y >= L.analogTop && y < L.analogBottom && L.nAnalog) {
    state.hover.lane = clamp(Math.floor((y - L.analogTop) / L.laneH), 0, L.nAnalog - 1);
  }
  const d = state.drag;
  if (d) {
    if (d.type === 'pan') {
      const dx = x - d.x0;
      const span = d.view1 - d.view0;
      const shift = -(dx / L.plotW) * span;
      setView(d.view0 + shift, d.view1 + shift);
      return;
    }
    if (d.type === 'select') {
      d.x = clamp(x, L.plotL, L.plotL + L.plotW);
      if (Math.abs(d.x - d.x0) > 3) d.moved = true;
      updateTooltip();
      scheduleDraw();
      return;
    }
  }
  updateTooltip();
  scheduleDraw();
  updateReadoutMaybe();
});

let readoutTimer = 0;
function updateReadoutMaybe() { /* 读数条仅随视图/选区更新，悬停不重排 */ }

waveCanvas.addEventListener('pointerup', (e) => {
  const d = state.drag; state.drag = null;
  waveCanvas.classList.remove('panning');
  if (!d || !state.rec) return;
  const L = state.layout;
  if (d.type === 'select') {
    if (d.moved) {
      const a = Math.min(d.x0, d.x), b = Math.max(d.x0, d.x);
      finalizeSelection(xToTime(a), xToTime(b));
    } else {
      // 单击：固定/移动游标 A，并把右侧面板切到“游标读数”显示该时刻各通道数据
      const t = clamp(xToTime(clamp(d.x0, L.plotL, L.plotL + L.plotW)), state.view.t0, state.view.t1);
      if (state.pinned != null && Math.abs(state.pinned - t) < (state.view.t1 - state.view.t0) * 0.004) state.pinned = null;
      else state.pinned = t;
      updateReadout();
      switchTab('cursor');
    }
    scheduleDraw();
  }
});

waveCanvas.addEventListener('pointerleave', () => {
  if (!state.drag) {
    state.hover.inside = false; state.hover.t = null; state.hover.lane = -1;
    $('tooltip').hidden = true;
    scheduleDraw();
  }
});

waveCanvas.addEventListener('wheel', (e) => {
  if (!state.rec) return;
  e.preventDefault();
  const { x, y } = localPos(e, waveCanvas);
  const L = state.layout; if (!L) return;
  if (e.ctrlKey || e.metaKey) {
    // 纵向幅值缩放：作用于鼠标所在通道（不在任何通道则全部）
    let ch = null;
    if (y >= L.analogTop && y < L.analogBottom && L.nAnalog) ch = clamp(Math.floor((y - L.analogTop) / L.laneH), 0, L.nAnalog - 1);
    const f = e.deltaY < 0 ? 1.18 : 1 / 1.18;
    zoomY(f, ch);
  } else if (e.shiftKey) {
    const span = state.view.t1 - state.view.t0;
    panBy((e.deltaY > 0 ? 1 : -1) * span * 0.12);
  } else {
    if (Math.abs(e.deltaX) > Math.abs(e.deltaY) && Math.abs(e.deltaX) > 0) {
      const span = state.view.t1 - state.view.t0;
      panBy((e.deltaX > 0 ? 1 : -1) * span * 0.08);
      return;
    }
    const t = xToTime(clamp(x, L.plotL, L.plotL + L.plotW));
    zoomTime(e.deltaY > 0 ? 1.22 : 1 / 1.22, t);
  }
  updateTooltip();
}, { passive: false });

waveCanvas.addEventListener('dblclick', () => { if (state.rec) resetAll(); });
waveCanvas.addEventListener('contextmenu', (e) => e.preventDefault());

// 总览条交互
ovCanvas.addEventListener('pointerdown', (e) => {
  if (!state.rec || !state.ovLayout) return;
  const { x } = localPos(e, ovCanvas);
  const o = state.ovLayout;
  ovCanvas.setPointerCapture(e.pointerId);
  const vx1 = o.vx1, vx2 = o.vx2;
  let mode;
  if (x >= vx1 - 6 && x <= vx2 + 6) {
    mode = { type: 'pan', offset: (x - (vx1 + vx2) / 2), span: state.view.t1 - state.view.t0 };
  } else {
    const t = ovXToTime(x);
    const span = state.view.t1 - state.view.t0;
    setView(t - span / 2, t + span / 2);
    mode = { type: 'pan', offset: 0, span };
  }
  const move = (ev) => {
    const p = localPos(ev, ovCanvas);
    const t = ovXToTime(p.x) - mode.offset / o.W * o.span;
    setView(t - mode.span / 2, t + mode.span / 2);
  };
  const up = (ev) => {
    ovCanvas.removeEventListener('pointermove', move);
    ovCanvas.removeEventListener('pointerup', up);
  };
  ovCanvas.addEventListener('pointermove', move);
  ovCanvas.addEventListener('pointerup', up);
});

// 键盘
window.addEventListener('keydown', (e) => {
  const tag = (e.target && e.target.tagName) || '';
  if (tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA') return;
  if ($('modal-help').hidden === false || $('modal-mapping').hidden === false) {
    if (e.key === 'Escape') closeModals();
    return;
  }
  if (!state.rec) return;
  const span = state.view.t1 - state.view.t0;
  switch (e.key) {
    case '+': case '=': zoomTime(1 / 1.35); e.preventDefault(); break;
    case '-': case '_': zoomTime(1.35); e.preventDefault(); break;
    case 'f': case 'F': resetAll(); break;
    case 'v': case 'V': state.gains = {}; scheduleDraw(); break;
    case 'ArrowLeft': panBy(-span * 0.12); e.preventDefault(); break;
    case 'ArrowRight': panBy(span * 0.12); e.preventDefault(); break;
    case 'Escape':
      if (state.sel) { clearSelection(); } else if (state.pinned != null) { state.pinned = null; updateReadout(); if (state.tab === 'cursor') renderCursor(); scheduleDraw(); }
      break;
  }
});

function clearSelection() {
  state.sel = null; state.region = null; state.regionSeq++;
  if (state.tab === 'measure') renderMeasure();
  renderPhase();
  updateReadout(); scheduleDraw(); scheduleOverview();
}

// ============================================================================
// 选区 → 后端测量
// ============================================================================
function finalizeSelection(tA, tB) {
  const relT = state.primed.relT, n = state.rec.sampleCount;
  const i1 = clamp(lowerBound(relT, Math.min(tA, tB)), 0, n - 1);
  let i2 = clamp(lowerBound(relT, Math.max(tA, tB)), 0, n);
  if (i2 <= i1) i2 = Math.min(n, i1 + 4);
  if (i2 - i1 < 4) { i1 = clamp(i2 - 4, 0, n - 4); }
  state.sel = { i1, i2 };
  state.pinned = null;
  state.region = null;
  state.regionBusy = true;
  switchTab('measure');
  renderMeasure();
  updateReadout(); scheduleDraw(); scheduleOverview();
  fetchRegion();
}

async function fetchRegion() {
  if (!state.sel || !state.rec) return;
  const seq = ++state.regionSeq;
  const { i1, i2 } = state.sel;
  try {
    const r = await apiPost('/api/region', {
      file: state.rec.path, mapping: state.userMapping || null, useAuto: !state.userMapping,
      correction: state.correction, i1, i2,
    });
    if (seq !== state.regionSeq) return;
    state.region = r; state.regionBusy = false;
    renderMeasure();
    renderPhase();
  } catch (e) {
    if (seq !== state.regionSeq) return;
    state.regionBusy = false; state.region = null;
    toast('选区测量失败：' + e.message, true);
    renderMeasure();
  }
}

function selectEventWindow(switchTabToMeasure) {
  const d = state.diag; if (!d || !d.event || !d.event.found) { toast('未检测到明显扰动事件'); return; }
  const w = d.analysisWin;
  state.sel = { i1: w.i1, i2: w.i2 };
  state.pinned = null;
  // 视图聚焦到事件前后
  const relT = state.primed.relT, n = state.rec.sampleCount;
  const pad = Math.max(5, (d.event.durationMs || 20) * 0.35);
  const tA = Math.max(relT[0], d.event.t1 - pad - 5), tB = Math.min(relT[n - 1], d.event.t2 + pad + 5);
  setView(tA, tB);
  state.region = null; state.regionBusy = true;
  if (switchTabToMeasure) switchTab('measure');
  renderMeasure();
  updateReadout(); scheduleDraw(); scheduleOverview();
  fetchRegion();
  renderPhase();
}
function selectFullRecord() {
  if (!state.rec) return;
  state.sel = { i1: 0, i2: state.rec.sampleCount };
  state.region = null; state.regionBusy = true;
  switchTab('measure');
  renderMeasure(); updateReadout(); scheduleDraw(); scheduleOverview();
  fetchRegion();
}

// ============================================================================
// 悬停浮窗
// ============================================================================
function updateTooltip() {
  const tip = $('tooltip'), rec = state.rec;
  if (!rec || !state.hover.inside || state.hover.t == null) { tip.hidden = true; return; }
  const t = state.hover.t, pr = state.primed;
  const abs = rec.startMs + rec.triggerOfsMs + t;
  let html = `<div class="tt-head"><div><div class="tt-time">t = ${fmtMs(t, 2)}</div>`;
  if (state.pinned != null) html += `<div class="tt-delta">游标A ${fmtMs(state.pinned, 2)} · Δ = ${fmtMs(t - state.pinned, 2)}</div>`;
  html += `</div><div class="tt-abs">${fmtClock(abs)}</div></div>`;
  rec.analog.forEach((a, ch) => {
    const v = analogValueAt(ch, t);
    html += `<div class="tt-row"><i class="tt-dot" style="background:${pr.colors[ch]}"></i><span class="tt-name">${esc(a.name)}</span><span class="tt-val">${v == null ? '—' : fmtNum(v)}<span class="tt-unit">${esc(a.unit || '')}</span></span></div>`;
  });
  if (rec.digital.length) {
    html += '<div class="tt-sep"></div><div class="tt-dig">';
    const idx = clamp(lowerBound(pr.relT, t), 0, rec.sampleCount - 1);
    let any = false;
    rec.digital.forEach((d, c) => {
      const v = rec.digitalData[c][idx];
      if (v || pr.digActive[c]) { any = true; html += `<span class="${v ? 'dig-hi' : 'dig-lo'}">${esc(d.name)}<b>${v}</b></span>`; }
    });
    if (!any) html += '<span class="dig-none">无开关量变位</span>';
    html += '</div>';
  }
  tip.innerHTML = html;
  tip.hidden = false;
  // 定位，避免遮挡鼠标与溢出
  const wrap = $('wave-wrap'), ww = wrap.clientWidth, wh = wrap.clientHeight;
  const tw = tip.offsetWidth, th = tip.offsetHeight;
  let x = state.hover.x + 18, y = state.hover.y + 14;
  if (x + tw > ww - 6) x = state.hover.x - tw - 16;
  if (y + th > wh - 6) y = Math.max(4, wh - th - 6);
  if (y < 4) y = 4;
  tip.style.left = Math.max(4, x) + 'px'; tip.style.top = y + 'px';
}

// ============================================================================
// 右侧面板：Tab 切换
// ============================================================================
function switchTab(tab) {
  state.tab = tab;
  document.querySelectorAll('.tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === tab));
  ['diag', 'measure', 'phase', 'cursor'].forEach((k) => { $('tab-' + k).hidden = k !== tab; });
  if (tab === 'diag' && state.rec) renderDiag();
  if (tab === 'measure') renderMeasure();
  if (tab === 'phase') renderPhase();
  if (tab === 'cursor') renderCursor();
}
document.querySelectorAll('.tab').forEach((b) => b.addEventListener('click', () => switchTab(b.dataset.tab)));

// ============================================================================
// 游标读数面板（单击波形固定的游标 A）
// ============================================================================
function renderCursor() {
  const el = $('tab-cursor'), rec = state.rec;
  if (!rec) {
    el.innerHTML = '<div class="empty-hint">打开录波文件后，在波形区单击即可固定黄色游标 A 并查看该时刻各通道读数。</div>';
    return;
  }
  if (state.pinned == null) {
    el.innerHTML = `<div class="empty-hint" style="padding-top:26px">在波形区<b>单击</b>即可固定黄色游标 A，这里将显示该时刻：<br>全部模拟量通道的瞬时值、所在周波有效值 / 峰值，以及各开关量状态。<br><span style="color:var(--muted)">再次单击同一位置或按 Esc 取消游标；按住拖动仍可框选区间测量。</span></div>`;
    return;
  }
  const pr = state.primed, n = rec.sampleCount, t = state.pinned;
  const absMs = rec.startMs + rec.triggerOfsMs + t;
  const period = 1000 / (rec.lineFreq || 50);
  const cycPos = ((t % period) + period) % period;
  const ii = clamp(sampleAtTime(t), 0, n - 1);
  const W = Math.max(8, Math.round(rec.sampleRate / (rec.lineFreq || 50)));
  let a = ii - Math.floor(W / 2), b = a + W;
  if (a < 0) { a = 0; b = Math.min(n, W); }
  if (b > n) { b = n; a = Math.max(0, b - W); }

  let html = `<div class="sec" style="margin-top:0"><div class="sec-title">游标 A · 时刻定位</div>
    <div class="dir-metrics" style="margin-top:6px">
      <div class="dir-metric"><span>相对触发 t</span><b>${fmtMs(t, 2)}</b></div>
      <div class="dir-metric"><span>绝对时刻</span><b style="font-size:11.5px">${fmtClock(absMs)}</b></div>
      <div class="dir-metric"><span>采样点</span><b>#${ii + 1} / ${n}</b></div>
      <div class="dir-metric"><span>周波内位置</span><b>${(cycPos / period * 360).toFixed(0)}°</b></div>
    </div></div>`;

  html += `<div class="sec"><div class="sec-title">模拟量瞬时读数（游标 A 时刻）</div>
    <div class="tbl-wrap"><table class="mtbl"><thead><tr>
      <th>通道</th><th>瞬时值</th><th>周波有效值</th><th>周波峰值</th>
    </tr></thead><tbody>`;
  rec.analog.forEach((an, ch) => {
    const arr = rec.analogData[ch];
    const inst = analogValueAt(ch, t);
    let sq = 0, pk = 0;
    for (let k = a; k < b; k++) {
      const v = arr[k]; sq += v * v;
      const av = v < 0 ? -v : v; if (av > pk) pk = av;
    }
    const rm = b > a ? Math.sqrt(sq / (b - a)) : 0;
    html += `<tr>
      <td class="ch"><i class="ch-swatch" style="background:${pr.colors[ch]}"></i>${esc(an.name)}<span class="ch-unit">${esc(an.unit || '')}</span></td>
      <td class="hl">${inst == null ? '—' : fmtNum(inst)}</td>
      <td>${fmtNum(rm)}</td>
      <td>${fmtNum(pk)}</td>
    </tr>`;
  });
  html += `</tbody></table></div>
    <div class="msub">瞬时值为游标时刻的采样线性插值；周波有效值 / 峰值为以该时刻为中心的 1 个工频周波（${fmtNum(period, 2)} ms）统计，用于判断该时刻的幅值水平。数值单位同通道标注。</div></div>`;

  if (rec.digital.length) {
    const items = rec.digital.map((d, c) => ({ name: d.name, v: (rec.digitalData[c] || [])[ii] ? 1 : 0 }));
    const onN = items.filter((x) => x.v).length;
    html += `<div class="sec"><div class="sec-title">开关量状态（<span class="dig-legend-hi">1 / 合·动作 ${onN}</span> · <span class="dig-legend-lo">0 / 分·复归 ${items.length - onN}</span>）</div><div class="dig-grid">`;
    for (const it of items) {
      html += `<span class="dig-item ${it.v ? 'on' : 'off'}" title="${esc(it.name)}：${it.v ? '1（合 / 动作，绿色）' : '0（分 / 复归，红色）'}">${esc(it.name)}<b>${it.v}</b></span>`;
    }
    html += `</div><div class="msub">状态取游标时刻所在采样点；<b class="dig-legend-hi">绿色 = 1（合 / 动作 / 投入）</b>，<b class="dig-legend-lo">红色 = 0（分 / 复归 / 退出）</b>，波形区跳变处用亮线标出。</div></div>`;
  }

  html += `<div class="msub">提示：在波形区移动鼠标时浮窗会显示各通道瞬时值及与游标 A 的时间差 Δt；左侧通道名下方也同步显示游标 A 时刻的瞬时值。</div>`;
  el.innerHTML = html;
}

// ============================================================================
// 诊断面板
// ============================================================================
function renderDiag() {
  const el = $('tab-diag'), d = state.diag, rec = state.rec;
  if (!d || !rec) { el.innerHTML = '<div class="empty-hint">打开录波后自动显示故障类型、区内/区外方向与判据。</div>'; return; }
  const g = d.diagnosis, grp = groupOf(g.category);
  const heroCls = grp === 'ground' ? 'ground' : grp === 'short' ? 'short' : grp === 'normal' ? 'normal' : '';
  const pct = Math.round((g.confidence || 0) * 100);
  const dir = g.direction || {};
  const showDir = dir.result === '区内' || dir.result === '区外' || dir.result === '不确定';

  let html = `<div class="diag-hero ${heroCls}">
    <div class="hero-top">
      <span class="pill type ${grp === 'normal' ? 'normal' : grp === 'ground' ? 'ground' : grp === 'short' ? 'short' : ''}">${esc(g.short || '扰动')}</span>
      ${showDir ? `<span class="pill dir ${dirClass(dir.result)}">${esc(dir.label || dir.result)}</span>` : ''}
      <div class="conf-wrap"><div class="conf-num">${pct}<small>%</small></div><div class="conf-lvl">置信度 · ${esc(g.level || '—')}</div></div>
    </div>
    <div class="conf-bar ${confClass(g.level)}"><i style="width:${pct}%"></i></div>
    <div class="diag-type">${esc(g.type || '')}</div>
    ${g.faultPhases && g.faultPhases !== '—' ? `<div class="diag-phases">故障相别：<b>${esc(g.faultPhases)}</b>${g.groundType ? ` · 接地性质：${{ arc: '弧光', metal: '金属性', resistance: '过渡电阻较大' }[g.groundType] || g.groundType}` : ''}</div>` : (g.groundType ? `<div class="diag-phases">接地性质：${{ arc: '弧光（间歇性电弧）', metal: '金属性', resistance: '过渡电阻较大' }[g.groundType] || g.groundType}</div>` : '')}
    <p class="diag-summary">${esc(g.summary || '')}</p>
  </div>`;

  // 事件信息
  if (d.event && d.event.found) {
    html += `<div class="sec"><div class="sec-title">扰动事件与测量窗</div>
      <div class="dir-metrics" style="margin-top:0">
        <div class="dir-metric"><span>事件起止</span><b style="font-size:11.5px">${fmtMsPlain(d.event.t1, 1)} ~ ${fmtMsPlain(d.event.t2, 1)} ms</b></div>
        <div class="dir-metric"><span>持续时长</span><b>${fmtNum(d.event.durationMs)} ms</b></div>
        <div class="dir-metric"><span>能量显著度</span><b>${fmtNum(d.event.strength)}</b></div>
        ${d.analysisWin ? `<div class="dir-metric"><span>稳态分析窗</span><b style="font-size:11.5px">${fmtMsPlain(d.analysisWin.t1, 1)} ~ ${fmtMsPlain(d.analysisWin.t2, 1)} ms</b></div>` : ''}
      </div></div>`;
  }

  // 方向判别卡
  if (dir.applicable || showDir) {
    const isShortIn = dir.method === '短路区内认定';
    html += `<div class="sec"><div class="sec-title">${isShortIn ? '短路区内认定（方向参考）' : '区内 / 区外方向判别'}</div><div class="dir-card">
      <div class="dc-head"><span class="pill dir ${dirClass(dir.result)}">${esc(dir.label || dir.result || '—')}</span><span class="dc-method">${esc(dir.method || '')}</span></div>
      <div class="dc-basis">${esc(dir.basis || '')}</div>`;
    if (dir.method === '零序功率方向法') {
      html += `<div class="dir-metrics">
        <div class="dir-metric"><span>φ₀ = ∠U₀−∠I₀</span><b>${fmtNum(dir.phi)}°</b></div>
        <div class="dir-metric"><span>cosφ₀</span><b>${fmtNum(dir.cos)}</b></div>
        <div class="dir-metric"><span>P₀</span><b>${fmtNum(dir.p)}</b></div>
        <div class="dir-metric"><span>Q₀</span><b>${fmtNum(dir.q)}</b></div>
      </div>`;
    } else if (isShortIn || dir.method === '正序功率方向法') {
      html += `<div class="dir-metrics">
        <div class="dir-metric"><span>φ = ∠U₁−∠I₁（参考）</span><b>${fmtNum(dir.phi)}°</b></div>
        <div class="dir-metric"><span>cosφ（参考）</span><b>${fmtNum(dir.cos)}</b></div>
        <div class="dir-metric"><span>阻抗角（参考）</span><b>${fmtNum(dir.phi)}°</b></div>
      </div>`;
    }
    html += `</div></div>`;
  } else if (grp === 'ground' || grp === 'short') {
    html += `<div class="sec"><div class="sec-title">区内 / 区外方向判别</div><div class="dir-card"><div class="dc-basis">当前通道配置或数据不足以进行方向判别：${esc((d.diagnosis.notes || []).find((n) => n.includes('方向')) || '零序/正序电压电流通道不完整或幅值过小。')}</div></div></div>`;
  }

  // 弧光特征（如为接地类）
  if (d.arc && d.arc.available && grp === 'ground') {
    const a = d.arc;
    html += `<div class="sec"><div class="sec-title">弧光接地特征量</div><div class="kv-grid">
      <div class="kv"><span>弧光综合评分</span><b>${a.score.toFixed(2)}<small>${a.score >= 0.5 ? '≥0.50' : '<0.50'}</small></b></div>
      <div class="kv"><span>U₀ THD（分析窗/最大周波）</span><b>${a.thdU0.toFixed(1)}<small>/ ${a.thdU0Max.toFixed(1)} %</small></b></div>
      <div class="kv"><span>I₀ THD（分析窗/最大周波）</span><b>${a.thdI0.toFixed(1)}<small>/ ${a.thdI0Max.toFixed(1)} %</small></b></div>
      <div class="kv"><span>过零“零休”时长</span><b>${a.zeroRestMs.toFixed(2)}<small>ms ${a.zeroRest ? '· 有' : ''}</small></b></div>
      <div class="kv"><span>燃弧间歇性</span><b>${a.intermittent ? '有' : '未见'}<small>${a.bursts} 次突发</small></b></div>
      <div class="kv"><span>U₀ 幅值波动系数</span><b>${(a.u0Fluct * 100).toFixed(0)}<small>%</small></b></div>
    </div></div>`;
  }

  // 判据依据
  if (g.criteria && g.criteria.length) {
    html += `<div class="sec"><div class="sec-title">判据与依据 <span class="count">${g.criteria.length} 项</span></div><div class="crit-list">`;
    for (const c of g.criteria) {
      html += `<div class="crit ${esc(c.level || 'info')}"><span class="dot"></span><div><div class="c-name">${esc(c.name)}</div><div class="c-val">${esc(c.value)}</div><div class="c-judge">${esc(c.judge)}</div></div></div>`;
    }
    html += `</div></div>`;
  }

  // 数据质量提示
  if ((g.notes && g.notes.length) || (d.warnings && d.warnings.length)) {
    const notes = [...(g.notes || []), ...(d.warnings || [])];
    html += `<div class="sec"><div class="sec-title warn">数据质量提示 <span class="count">${notes.length} 项</span></div><div class="note-list">`;
    for (const n of notes) html += `<div class="note-item">${esc(n)}</div>`;
    html += `</div></div>`;
  }

  // 操作
  html += `<div class="diag-actions">
    <button class="btn primary" data-act="select-event" ${d.event && d.event.found ? '' : 'disabled'}>定位事件并测量</button>
    <button class="btn" data-act="meas-all">全记录测量</button>
    <button class="btn" data-act="open-mapping">调整通道映射</button>
  </div>
  <div class="sec"><div class="sec-title">通道角色映射（${state.userMapping ? '手动' : '自动识别'}）</div>
    <div class="kv-grid" style="grid-template-columns:repeat(4,1fr)">${roleChipsHTML()}</div>
  </div>
  <div class="phase-src">分析对象：${esc(rec.path)}</div>`;
  el.innerHTML = html;
}

const ROLE_DEFS = [
  ['ua', 'A相电压'], ['ub', 'B相电压'], ['uc', 'C相电压'],
  ['ia', 'A相电流'], ['ib', 'B相电流'], ['ic', 'C相电流'],
  ['u0', '零序电压'], ['i0', '零序电流'],
];
function roleChipsHTML() {
  const rec = state.rec, m = state.mapping || {};
  return ROLE_DEFS.map(([k, label]) => {
    const ch = m[k];
    const val = ch != null && ch >= 0 && rec.analog[ch] ? esc(rec.analog[ch].name) : '<span style="color:#94a3b8">未用</span>';
    return `<div class="kv"><span>${label}</span><b style="font-size:11.5px">${val}</b></div>`;
  }).join('');
}

// ============================================================================
// 选区测量面板
// ============================================================================
function renderMeasure() {
  const el = $('tab-measure'), rec = state.rec, d = state.diag;
  if (!rec) { el.innerHTML = '<div class="empty-hint">打开录波后，在波形区框选区间进行测量。</div>'; return; }
  const relT = state.primed.relT;
  let head = '';
  if (state.sel) {
    const { i1, i2 } = state.sel;
    const dur = relT[i2 - 1] - relT[i1];
    head = `<div class="measure-head">
      <span class="range-chip blue">选区 ${fmtMsPlain(relT[i1], 2)} ~ ${fmtMsPlain(relT[i2 - 1], 2)} ms</span>
      <span class="range-chip">Δt ${dur.toFixed(2)} ms</span>
      <span class="range-chip">${i2 - i1} 点 · ${(dur / (1000 / rec.lineFreq)).toFixed(2)} 周波</span>
    </div>`;
  }
  const hasSel = !!state.sel;
  if (!hasSel) {
    el.innerHTML = `<div class="empty-hint" style="padding-top:26px">按住鼠标左键在波形区拖动，框选要分析的区间；<br>然后在右侧查看各通道有效值、基波、峰值与相位。</div>
      <div class="measure-actions" style="justify-content:center">
        <button class="btn primary" data-act="select-event" ${d && d.event && d.event.found ? '' : 'disabled'}>选取事件分析窗</button>
        <button class="btn" data-act="meas-all">全记录测量</button>
      </div>
      <div class="phase-src" style="text-align:center">提示：双击波形复位全图；Ctrl+滚轮可调整鼠标所在通道的幅值显示比例。</div>`;
    return;
  }
  if (state.regionBusy || !state.region) {
    el.innerHTML = head + `<div class="empty-hint"><div class="spinner dark" style="margin:0 auto 10px"></div>正在计算选区指标…</div>`;
    return;
  }
  const r = state.region;
  const corr = state.correction.swapAC || state.correction.invertI;
  let html = head;
  if (corr) html += `<div class="msub" style="color:#b45309">已启用接线校正（${esc(d ? d.correctionText : '')}），下表为校正后的等效数值。</div>`;
  if (r.warnings && r.warnings.length) html += r.warnings.map((w) => `<div class="warn-box">${esc(w)}</div>`).join('');

  // 表格
  html += `<div class="tbl-wrap"><table class="mtbl"><thead><tr>
    <th>通道</th><th>有效值</th><th>基波有效值</th><th>最大幅值</th><th>峰峰值</th><th>直流</th><th>相位°</th><th>THD%</th>
  </tr></thead><tbody>`;
  for (const c of r.channels) {
    const color = state.primed.colors[c.index];
    html += `<tr>
      <td class="ch"><i class="ch-swatch" style="background:${color}"></i>${esc(c.name)}<span class="ch-unit">${esc(c.unit || '')}</span></td>
      <td class="hl">${fmtNum(c.rms)}</td>
      <td>${fmtNum(c.fundRms)}</td>
      <td class="hl">${fmtNum(c.peak)}</td>
      <td>${fmtNum(c.p2p)}</td>
      <td>${fmtNum(c.dc)}</td>
      <td>${fmtNum(c.angleDeg, 1)}</td>
      <td>${(c.thd * 100).toFixed(1)}</td>
    </tr>`;
  }
  html += `</tbody></table></div>
  <div class="msub">有效值/峰峰值含全部谐波与直流；基波有效值、相位、THD 由全周波 DFT 计算（50 Hz）。有效值单位同通道标注。</div>`;

  // 序分量
  const seq = r.seq;
  if (seq && (seq.uValid || seq.iValid)) {
    html += `<div class="sec"><div class="sec-title">序分量（基波有效值 / 相角）</div><div class="kv-grid">`;
    if (seq.uValid) {
      html += `<div class="kv"><span>U₁ 正序</span><b>${fmtNum(seq.u1)}<small>∠${fmtNum(seq.u1Ang, 1)}°</small></b></div>
        <div class="kv"><span>U₂ 负序</span><b>${fmtNum(seq.u2)}<small>∠${fmtNum(seq.u2Ang, 1)}°</small></b></div>
        <div class="kv"><span>U₀ 零序（派生）</span><b>${fmtNum(seq.u0)}<small>∠${fmtNum(seq.u0Ang, 1)}°</small></b></div>`;
    }
    if (seq.iValid) {
      html += `<div class="kv"><span>I₁ 正序</span><b>${fmtNum(seq.i1)}<small>∠${fmtNum(seq.i1Ang, 1)}°</small></b></div>
        <div class="kv"><span>I₂ 负序</span><b>${fmtNum(seq.i2)}<small>∠${fmtNum(seq.i2Ang, 1)}°</small></b></div>
        <div class="kv"><span>I₀ 零序（派生）</span><b>${fmtNum(seq.i0)}<small>∠${fmtNum(seq.i0Ang, 1)}°</small></b></div>`;
    }
    html += `</div>`;
    if (seq.valid) html += `<div class="msub">正序功率方向：φ = ∠U₁ − ∠I₁ = <b>${fmtNum(seq.phiUI, 1)}°</b>，cosφ = ${fmtNum(Math.cos(seq.phiUI * Math.PI / 180))}</div>`;
    html += `</div>`;
  }

  // 零序功率
  const z = r.zero;
  if (z && z.s > 1e-12 && z.u0 > 1e-9 && z.i0 > 1e-9) {
    const dj = judgeZeroLocal(z);
    html += `<div class="sec"><div class="sec-title">零序功率方向（选区）</div><div class="zero-card">
      <div class="zc-top"><span class="pill dir ${dirClass(dj.result)}">${esc(dj.label)}</span>
        <span class="muted" style="font-size:11.5px">${z.source === 'measured' ? '实测零序通道' : '三相派生零序'}</span></div>
      <div class="kv-grid" style="grid-template-columns:repeat(4,1fr)">
        <div class="kv"><span>U₀ / I₀</span><b style="font-size:11.5px">${fmtNum(z.u0)} / ${fmtNum(z.i0)}</b></div>
        <div class="kv"><span>φ₀</span><b>${fmtNum(z.phi, 1)}°</b></div>
        <div class="kv"><span>P₀</span><b>${fmtNum(z.p)}</b></div>
        <div class="kv"><span>Q₀</span><b>${fmtNum(z.q)}</b></div>
      </div>
      <div class="dc-basis" style="margin-top:7px;font-size:12px;color:#334155;line-height:1.65">${esc(dj.basis)}</div>
    </div></div>`;
  }

  html += `<div class="measure-actions">
    <button class="btn" data-act="select-event" ${d && d.event && d.event.found ? '' : 'disabled'}>重选事件分析窗</button>
    <button class="btn ghost" data-act="meas-all">全记录测量</button>
    <button class="btn ghost" data-act="clear-sel">清除选区</button>
  </div>`;
  el.innerHTML = html;
}

function judgeZeroLocal(z) {
  if (z.cosPhi >= 0.15) return { result: '区内', label: '区内 · 故障线路', basis: 'cosφ₀ ≥ 0.15，零序有功分量 P₀ > 0：接地电流由母线流向本线路，符合故障线路（区内）特征。' };
  if (z.cosPhi <= -0.15) return { result: '区外', label: '区外 · 健全线路', basis: 'cosφ₀ ≤ −0.15，零序有功分量 P₀ < 0：零序有功由线路流向母线，符合健全线路/区外故障特征。' };
  if (z.q > 0) return { result: '区内', label: '区内 · 故障线路', basis: '|cosφ₀| < 0.15，Q₀ > 0：零序电流 I₀ 滞后 U₀ 约 90°，符合不接地系统故障线路（区内）特征。' };
  if (z.q < 0) return { result: '区外', label: '区外 · 健全线路', basis: '|cosφ₀| < 0.15，Q₀ < 0：零序电流 I₀ 超前 U₀ 约 90°，符合健全线路自身对地电容电流（区外故障）特征。' };
  return { result: '不确定', label: '方向不确定', basis: '零序有功/无功分量均接近 0，方向特征不明显。' };
}

// ============================================================================
// 相位差面板
// ============================================================================
function isCurrChannel(a) {
  const raw = String(a.name || ''), n = raw.trim().toUpperCase();
  if (/^I/.test(n) || /电流/.test(raw)) return true;
  if (/^U|^V/.test(n) || /电压/.test(raw)) return false;
  const u = String(a.unit || '').trim().toUpperCase();
  return u === 'A' || u === 'KA' || u === 'MA';
}
function isVoltChannel(a) {
  const raw = String(a.name || ''), n = raw.trim().toUpperCase();
  if (/^I/.test(n) || /电流/.test(raw)) return false;
  if (/^U|^V/.test(n) || /电压/.test(raw)) return true;
  return /^V|KV|伏/i.test(String(a.unit || '').trim());
}

function ensurePhaseDefaults(src) {
  const rec = state.rec, m = state.mapping || {};
  const validCh = (c) => c != null && c >= 0 && c < rec.analog.length;
  if (state.phase.user && validCh(state.phase.a) && validCh(state.phase.b)) return;
  let a = null, b = null, bestScore = -1;
  const chs = src && src.channels;
  if (chs) {
    const defs = [['ua', 'ia'], ['ub', 'ib'], ['uc', 'ic'], ['ia', 'ib'], ['ib', 'ic'], ['u0', 'i0'], ['ua', 'ub'], ['uc', 'ic']];
    for (const [ra, rb] of defs) {
      const ca = m[ra], cb = m[rb];
      if (!validCh(ca) || !validCh(cb) || ca === cb) continue;
      const A = chs[ca], B = chs[cb];
      if (!A || !B) continue;
      const relA = Math.min(1, A.fundRms / (state.primed.chMax[ca] || 1));
      const relB = Math.min(1, B.fundRms / (state.primed.chMax[cb] || 1));
      if (relA < 0.015 || relB < 0.015) continue;
      const score = Math.min(relA, relB) * 10 + relA + relB;
      if (score > bestScore) { bestScore = score; a = ca; b = cb; }
    }
  }
  if (a == null) {
    a = validCh(m.ua) ? m.ua : 0;
    b = validCh(m.ia) ? m.ia : Math.min(1, rec.analog.length - 1);
    if (a === b && rec.analog.length > 1) b = (a + 1) % rec.analog.length;
  }
  state.phase = { a, b, user: false };
}

function phaseSourceInfo() {
  // 返回用于相位差计算的指标集合与来源说明
  if (state.region && state.sel && !state.regionBusy) {
    return { channels: state.region.channels, label: `基于选区 ${fmtMsPlain(state.region.t1, 2)} ~ ${fmtMsPlain(state.region.t2, 2)} ms（${state.region.cycles.toFixed(2)} 周波）`, valid: state.region.valid, region: state.region };
  }
  if (state.diag && state.diag.channels && state.diag.channels.length) {
    const w = state.diag.analysisWin;
    return { channels: state.diag.channels, label: `基于诊断分析窗 ${fmtMsPlain(w.t1, 1)} ~ ${fmtMsPlain(w.t2, 1)} ms（未框选时自动采用）`, valid: true };
  }
  return null;
}

function computePhase(aCh, bCh, channels) {
  const A = channels[aCh], B = channels[bCh];
  if (!A || !B) return null;
  const dphi = wrapDeg(A.angleDeg - B.angleDeg);
  return { A, B, dphi };
}

function isZeroName(n) {
  const s = String(n || '').toUpperCase().replace(/[\s_\-]/g, '');
  return /零/.test(n) || /Z/.test(s) || /0/.test(s) || /^3[UI]/.test(s) || s === 'UN' || s === 'IN';
}
function interpretPhase(aCh, bCh, dphi) {
  const A = state.rec.analog[aCh], B = state.rec.analog[bCh];
  const aV = isVoltChannel(A), bV = isVoltChannel(B);
  const aI = isCurrChannel(A), bI = isCurrChannel(B);
  const res = { text: '', hint: '', warn: false };
  const ad = Math.abs(dphi).toFixed(1);
  // 零序电压–零序电流：按零序功率方向解释
  if ((aV && bI) || (aI && bV)) {
    const zA = isZeroName(A.name), zB = isZeroName(B.name);
    if (zA && zB) {
      const src = phaseSourceInfo();
      let phi = dphi, Uc, Ic, un, iname;
      if (aV) { phi = dphi; Uc = A; Ic = B; } else { phi = -dphi; Uc = B; Ic = A; }
      const mU = src && src.channels ? src.channels[aV ? aCh : bCh] : null;
      const mI = src && src.channels ? src.channels[aV ? bCh : aCh] : null;
      const u = mU ? mU.fundRms : Uc.fundRms, i = mI ? mI.fundRms : Ic.fundRms;
      const p = u * i * Math.cos(phi * Math.PI / 180), q = u * i * Math.sin(phi * Math.PI / 180);
      res.text = `零序电流 ${Ic.name} ${phi >= 0 ? '滞后' : '超前'}零序电压 ${Uc.name} ${Math.abs(phi).toFixed(1)}°（φ₀ = ${phi.toFixed(1)}°）`;
      if (phi >= 60 && phi <= 120) {
        res.hint = `φ₀ 接近 +90°，I₀ 滞后 U₀：零序无功 Q₀ = +${fmtNum(q)} > 0、P₀ ≈ ${fmtNum(p)}。符合中性点不接地系统【故障线路（区内）】的零序电流方向特征（故障线路零序电流为全网非故障元件电容电流之和，方向由线路流向母线）。`;
      } else if (phi <= -60 && phi >= -120) {
        res.hint = `φ₀ 接近 −90°，I₀ 超前 U₀：零序无功 Q₀ = ${fmtNum(q)} < 0。符合【健全线路（区外故障）】自身对地电容电流的方向特征（容性电流由母线流向线路）。`;
        res.warn = true;
      } else if (Math.abs(phi) < 45) {
        res.hint = `φ₀ 接近 0°，I₀ 与 U₀ 近似同相：零序有功 P₀ = +${fmtNum(p)} > 0、cosφ₀ = ${Math.cos(phi * Math.PI / 180).toFixed(2)}。符合消弧线圈（过补偿）或小电阻接地系统【故障线路（区内）】的有功分量方向特征。`;
      } else if (Math.abs(phi) > 135) {
        res.hint = `φ₀ 接近 ±180°，I₀ 与 U₀ 近似反相：零序有功 P₀ = ${fmtNum(p)} < 0，零序有功由线路流向母线，符合【健全线路（区外故障）】特征。`;
        res.warn = true;
      } else if (phi > 0) {
        res.hint = `φ₀ = ${phi.toFixed(1)}°，Q₀ = ${fmtNum(q)}，P₀ = ${fmtNum(p)}：方向位于过渡区，请结合故障类型与线路参数综合判断（0°~180° 滞后区间偏区内，−90°~0° 超前区间偏区外）。`;
      } else {
        res.hint = `φ₀ = ${phi.toFixed(1)}°，Q₀ = ${fmtNum(q)}，P₀ = ${fmtNum(p)}：I₀ 超前 U₀，偏健全线路（区外）特征，请结合零序通道极性与接线校正复核。`;
        res.warn = true;
      }
      res.hint += ` 注：上述方向按“电压、电流均为规定正方向（母线→线路）”约定；若 CT 进/出线侧接反，请开启左侧“电流接线校正”。`;
      return res;
    }
  }
  if ((aV && bI) || (aI && bV)) {
    // 统一为“电压超前电流多少” φ = ∠U − ∠I
    let phi, uName, iName;
    if (aV) { phi = dphi; uName = A.name; iName = B.name; } else { phi = -dphi; uName = B.name; iName = A.name; }
    if (phi >= 0) {
      res.text = `电流 ${iName} 滞后电压 ${uName} ${Math.abs(phi).toFixed(1)}°`;
      if (phi >= 0 && phi <= 90) res.hint = '电压超前、电流滞后的感性关系：在规定的电压/电流正方向下，通常对应正向功率（电流由母线流向线路）。若为故障录波且电流滞后 20°~85°，多对应区内（正向）故障。';
      else res.hint = '相位关系超出常见功率因数角范围：请检查通道极性、接线校正设置及所选区间是否为故障稳态段。';
    } else {
      res.text = `电流 ${iName} 超前电压 ${uName} ${ad}°`;
      res.hint = '电流超前电压（容性/反向功率特征）：若为故障录波，常见于反向故障（区外）、容性负荷或电流极性接反（可开启电流接线校正）。';
      res.warn = true;
    }
    res.hint += ' 注意：FTU 电压多取自母线侧，电流取自线路侧，二者极性约定（减极性）需一致。';
  } else if (aV && bV) {
    res.text = `电压 ${A.name} 与 ${B.name} 相位差 ${dphi >= 0 ? '+' : ''}${dphi.toFixed(1)}°`;
    const m = Math.abs(dphi);
    if (m < 15) res.hint = '两电压接近同相。';
    else if (Math.abs(m - 120) < 15) res.hint = '相差约 120°，符合三相对称相电压关系（两者相序/极性正常）。';
    else if (Math.abs(m - 180) < 15) res.hint = '接近反相（180°），请检查极性或是否为线电压。';
    else res.hint = '两电压相位差偏离 120° 对称关系，可能存在电压不平衡、PT 接线异常或谐波影响。';
  } else if (aI && bI) {
    res.text = `电流 ${A.name} 与 ${B.name} 相位差 ${dphi >= 0 ? '+' : ''}${dphi.toFixed(1)}°`;
    const m = Math.abs(dphi);
    if (m < 15) res.hint = '两电流接近同相（如零序通道与某相电流，或负荷分配不均）。';
    else if (Math.abs(m - 120) < 15 || Math.abs(m - 120) < 15) res.hint = '两电流相差约 120°。两相短路时故障相电流通常接近反相（180°）；三相对称时互差 120°。';
    else if (Math.abs(m - 180) < 15) res.hint = '两电流接近反相（180°）：两相短路（如 BC 相间短路 Ib 与 Ic 反相）或电流互感器极性异常的典型特征。';
    else if (Math.abs(m - 60) < 15) res.hint = '两电流相差约 60°。';
    else res.hint = '请结合各相电流幅值判断故障相别与区内外。';
  } else {
    res.text = `相位差 Δφ = ${dphi >= 0 ? '+' : ''}${dphi.toFixed(1)}°（∠${A.name} − ∠${B.name}）`;
    res.hint = 'Δφ 定义为通道 A 基波初相角减通道 B 基波初相角；正值表示 A 超前 B。';
  }
  return res;
}

function renderPhase() {
  const el = $('tab-phase'), rec = state.rec;
  if (!rec) { el.innerHTML = '<div class="empty-hint">打开录波后可比较任意两个通道的基波相位差。</div>'; return; }
  const src = phaseSourceInfo();
  if (!src) { el.innerHTML = '<div class="empty-hint">暂无测量数据。</div>'; return; }
  ensurePhaseDefaults(src);
  const { a, b } = state.phase;
  const names = rec.analog.map((an, i) => `${an.name}${an.unit ? '（' + an.unit + '）' : ''}`);
  const opts = (sel) => rec.analog.map((an, i) => `<option value="${i}" ${i === sel ? 'selected' : ''}>${esc(names[i])}</option>`).join('');
  let html = `<div class="phase-pick">
      <label>通道 A（被减数）<select class="psel" id="phase-a">${opts(a)}</select></label>
      <button class="swap-btn" id="phase-swap" title="交换 A / B">⇄</button>
      <label>通道 B（减数）<select class="psel" id="phase-b">${opts(b)}</select></label>
    </div>
    <div class="quick-pairs" id="quick-pairs">${quickPairsHTML()}</div>`;

  const res = computePhase(a, b, src.channels);
  if (!res) { html += '<div class="empty-hint">所选通道在当前测量窗口无数据。</div>'; el.innerHTML = html; bindPhaseControls(); return; }
  const interp = interpretPhase(a, b, res.dphi);
  const A = res.A, B = res.B;
  const ratio = B.fundRms > 1e-12 ? A.fundRms / B.fundRms : NaN;
  html += `<div class="phase-result">
    <div class="pr-top"><div class="pr-big">${res.dphi >= 0 ? '+' : ''}${res.dphi.toFixed(1)}<small>°</small></div><div class="pr-label">Δφ = ∠${esc(A.name)} − ∠${esc(B.name)}<br>（正值：${esc(A.name)} 超前 ${esc(B.name)}）</div></div>
    <div class="pr-sent ${interp.warn ? 'warn' : ''}">${esc(interp.text)}</div>
    <div class="pr-detail">
      <div class="pr-box"><span>${esc(A.name)} 基波有效值 / 相角</span><b>${fmtNum(A.fundRms)} ${esc(A.unit || '')} ∠ ${fmtNum(A.angleDeg, 1)}°</b></div>
      <div class="pr-box"><span>${esc(B.name)} 基波有效值 / 相角</span><b>${fmtNum(B.fundRms)} ${esc(B.unit || '')} ∠ ${fmtNum(B.angleDeg, 1)}°</b></div>
      <div class="pr-box"><span>幅值比 |A| / |B|</span><b>${isFinite(ratio) ? ratio.toFixed(3) : '—'}</b></div>
      <div class="pr-box"><span>测量窗口</span><b style="font-size:11.5px">${src.channels === (state.region && state.region.channels) ? '选区' : '诊断分析窗'}</b></div>
    </div>
  </div>
  <canvas id="phasor"></canvas>
  <div class="pr-hint">${esc(interp.hint)}</div>
  <div class="phase-src">${esc(src.label)}${state.correction.swapAC || state.correction.invertI ? ' · 已应用电流接线校正' : ''}</div>`;
  el.innerHTML = html;
  bindPhaseControls();
  drawPhasor(res.A, res.B, res.dphi);
}

function quickPairsHTML() {
  const m = state.mapping || {}, rec = state.rec;
  const defs = [['ua', 'ia', 'Ua–Ia'], ['ub', 'ib', 'Ub–Ib'], ['uc', 'ic', 'Uc–Ic'], ['ia', 'ib', 'Ia–Ib'], ['ib', 'ic', 'Ib–Ic'], ['ua', 'ub', 'Ua–Ub'], ['u0', 'i0', 'U0–I0']];
  let h = '';
  for (const [ra, rb, label] of defs) {
    const a = m[ra], b = m[rb];
    if (a != null && a >= 0 && b != null && b >= 0 && rec.analog[a] && rec.analog[b]) {
      h += `<button class="chip" data-pa="${a}" data-pb="${b}">${esc(rec.analog[a].name)} – ${esc(rec.analog[b].name)}</button>`;
    }
  }
  return h || '<span class="muted small">当前映射下没有常用的电压-电流配对，请直接选择上方通道。</span>';
}

function bindPhaseControls() {
  const selA = $('phase-a'), selB = $('phase-b');
  if (selA) selA.addEventListener('change', () => { state.phase.a = +selA.value; state.phase.user = true; renderPhase(); });
  if (selB) selB.addEventListener('change', () => { state.phase.b = +selB.value; state.phase.user = true; renderPhase(); });
  const sw = $('phase-swap');
  if (sw) sw.addEventListener('click', () => { const t = state.phase.a; state.phase.a = state.phase.b; state.phase.b = t; state.phase.user = true; renderPhase(); });
  const qp = $('quick-pairs');
  if (qp) qp.querySelectorAll('button').forEach((btn) => btn.addEventListener('click', () => {
    state.phase = { a: +btn.dataset.pa, b: +btn.dataset.pb, user: true };
    renderPhase();
  }));
}

function drawPhasor(A, B, dphi) {
  const cvs = $('phasor'); if (!cvs) return;
  const size = resizeCanvas(cvs, cvs.getContext('2d'));
  if (!size) return;
  const ctx = cvs.getContext('2d'), { w, h } = size;
  ctx.clearRect(0, 0, w, h);
  ctx.fillStyle = '#0b1322'; ctx.fillRect(0, 0, w, h);
  const cx = w / 2, cy = h / 2 + 4, R = Math.min(w, h) * 0.34;
  // 背景圆与坐标轴
  ctx.strokeStyle = 'rgba(148,163,184,0.18)'; ctx.lineWidth = 1;
  ctx.beginPath(); ctx.arc(cx, cy, R, 0, Math.PI * 2); ctx.stroke();
  ctx.beginPath(); ctx.arc(cx, cy, R * 0.5, 0, Math.PI * 2); ctx.stroke();
  ctx.strokeStyle = 'rgba(148,163,184,0.12)';
  ctx.beginPath(); ctx.moveTo(cx - R - 22, cy); ctx.lineTo(cx + R + 22, cy); ctx.moveTo(cx, cy - R - 16); ctx.lineTo(cx, cy + R + 16); ctx.stroke();
  // 参考角标注
  ctx.fillStyle = '#64748b'; ctx.font = '10px ' + monoFont; ctx.textAlign = 'left'; ctx.textBaseline = 'middle';
  ctx.fillText('0°', cx + R + 6, cy); ctx.fillText('+90°', cx - 12, cy - R - 8); ctx.fillText('180°', cx - R - 30, cy);
  // 相量（数学角度逆时针为正；canvas y 向下）
  const drawVec = (mag, angDeg, color, label, dash) => {
    const rad = angDeg * Math.PI / 180;
    const x = cx + R * Math.cos(rad), y = cy - R * Math.sin(rad);
    ctx.strokeStyle = color; ctx.fillStyle = color; ctx.lineWidth = 2.4;
    ctx.setLineDash(dash ? [5, 4] : []);
    ctx.beginPath(); ctx.moveTo(cx, cy); ctx.lineTo(x, y); ctx.stroke();
    ctx.setLineDash([]);
    // 箭头
    const a = Math.atan2(y - cy, x - cx), hd = 9;
    ctx.beginPath(); ctx.moveTo(x, y);
    ctx.lineTo(x - hd * Math.cos(a - 0.4), y - hd * Math.sin(a - 0.4));
    ctx.lineTo(x - hd * Math.cos(a + 0.4), y - hd * Math.sin(a + 0.4));
    ctx.closePath(); ctx.fill();
    // 标签
    ctx.font = '600 11.5px ' + sansFont; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
    const lx = cx + (R + 26) * Math.cos(rad), ly = cy - (R + 26) * Math.sin(rad);
    ctx.fillText(`${label} ∠${angDeg.toFixed(1)}°`, clamp(lx, 46, w - 46), clamp(ly, 12, h - 10));
    ctx.beginPath(); ctx.arc(cx, cy, 3, 0, Math.PI * 2); ctx.fillStyle = '#e2e8f0'; ctx.fill();
  };
  // 夹角扇形
  const radA = A.angleDeg * Math.PI / 180, radB = B.angleDeg * Math.PI / 180;
  const drad = dphi * Math.PI / 180;
  ctx.strokeStyle = 'rgba(226,232,240,0.4)'; ctx.lineWidth = 1.2;
  ctx.beginPath(); ctx.arc(cx, cy, R * 0.34, -radA, -(radA - drad), drad > 0); ctx.stroke();
  drawVec(A.fundRms, A.angleDeg, COL.A, A.name);
  drawVec(B.fundRms, B.angleDeg, '#38bdf8', B.name, true);
  ctx.fillStyle = '#cbd5e1'; ctx.font = '600 12px ' + monoFont; ctx.textAlign = 'center'; ctx.textBaseline = 'top';
  ctx.fillText('Δφ = ' + (dphi >= 0 ? '+' : '') + dphi.toFixed(1) + '°', cx, 8);
}

// ============================================================================
// 通道映射弹窗
// ============================================================================
function openMappingModal() {
  const rec = state.rec; if (!rec) { toast('请先打开一份录波'); return; }
  const cur = state.userMapping || state.mapping || state.autoMapping || {};
  const grid = $('map-grid');
  grid.innerHTML = ROLE_DEFS.map(([k, label]) => {
    const sel = cur[k] != null ? cur[k] : -1;
    const isZero = k === 'u0' || k === 'i0';
    const opts = [`<option value="-1" ${sel === -1 ? 'selected' : ''}>${isZero ? '（不使用，由三相量派生）' : '（未指定）'}</option>`]
      .concat(rec.analog.map((a, i) => `<option value="${i}" ${i === sel ? 'selected' : ''}>${esc(a.name)}${a.unit ? ' · ' + esc(a.unit) : ''}${a.phase ? ' · ' + esc(a.phase) : ''}</option>`)).join('');
    return `<div class="map-row"><label>${label}</label><select data-role="${k}">${opts}</select></div>`;
  }).join('');
  $('map-note').textContent = '自动识别结果：' + ROLE_DEFS.map(([k, label]) => `${label}=${(state.autoMapping || {})[k] >= 0 ? rec.analog[(state.autoMapping || {})[k]].name : '未用'}`).join('，');
  $('modal-mapping').hidden = false;
}
function closeModals() {
  $('modal-mapping').hidden = true;
  $('modal-help').hidden = true;
}
document.querySelectorAll('[data-close]').forEach((b) => b.addEventListener('click', closeModals));
document.querySelectorAll('.modal').forEach((m) => m.addEventListener('mousedown', (e) => { if (e.target === m) closeModals(); }));

$('map-auto').addEventListener('click', () => {
  const auto = state.autoMapping || {};
  document.querySelectorAll('#map-grid select').forEach((s) => { s.value = auto[s.dataset.role] != null ? auto[s.dataset.role] : -1; });
});
$('map-apply').addEventListener('click', async () => {
  const vals = {};
  document.querySelectorAll('#map-grid select').forEach((s) => { vals[s.dataset.role] = +s.value; });
  state.userMapping = vals; state.mapping = vals;
  closeModals();
  state.region = null;
  await diagnoseCurrent();
  if (state.sel) { state.regionBusy = true; renderMeasure(); fetchRegion(); }
  toast('通道映射已更新并重新分析');
});

// ============================================================================
// 报告 / 汇总导出
// ============================================================================
function buildReportHTML() {
  const rec = state.rec, d = state.diag, g = d.diagnosis, dir = g.direction || {};
  const snap = waveCanvas.toDataURL('image/png');
  const now = fmtDateTime(Date.now());
  const corr = state.correction.swapAC || state.correction.invertI;
  let h = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>录波分析报告 - ${esc(rec.name)}</title><style>
    body{font-family:"Microsoft YaHei","PingFang SC",sans-serif;color:#1e293b;max-width:1000px;margin:0 auto;padding:28px 30px 50px;line-height:1.7;font-size:13.5px;background:#fff}
    h1{font-size:22px;margin:0 0 2px} .sub{color:#64748b;font-size:12px;margin-bottom:16px}
    h2{font-size:15px;border-left:4px solid #2563eb;padding-left:8px;margin:24px 0 8px}
    table{border-collapse:collapse;width:100%;font-size:12.5px;margin:6px 0} td,th{border:1px solid #d7dfea;padding:5px 8px;text-align:left;vertical-align:top} th{background:#f1f5fa;font-weight:600}
    .kv td:first-child{width:130px;background:#f8fafc;color:#475569;font-weight:600}
    .hero{border:1px solid #cbd5e1;border-left:6px solid #f59e0b;border-radius:8px;padding:12px 14px;background:#fffbf4;margin:8px 0}
    .hero.short{border-left-color:#dc2626;background:#fff7f7} .hero.normal{border-left-color:#059669;background:#f4fbf8}
    .badge{display:inline-block;padding:2px 10px;border-radius:20px;color:#fff;background:#334155;font-weight:700;font-size:12px;margin-right:6px}
    .badge.in{background:#b91c1c}.badge.out{background:#1d4ed8}.badge.na{background:#64748b}
    .big{font-size:20px;font-weight:800;margin:6px 0 2px}
    .crit td:first-child{width:120px;font-weight:600} .warn{background:#fff7e6;color:#92400e;border:1px solid #f3d59a;padding:7px 10px;border-radius:6px;margin:5px 0;font-size:12.5px}
    img{max-width:100%;border:1px solid #cbd5e1;border-radius:6px;margin-top:6px}
    code{background:#f1f5f9;padding:1px 5px;border-radius:4px}
    .foot{margin-top:28px;color:#94a3b8;font-size:11.5px;border-top:1px solid #e2e8f0;padding-top:10px}
  </style></head><body>
  <h1>配网故障录波分析报告</h1><div class="sub">文件：${esc(rec.path)} · 生成时间：${now} · 工具：RecWave 配网录波分析</div>
  <h2>一、录波基本信息</h2><table class="kv">
    <tr><td>装置 / 站名</td><td>${esc(rec.device || '—')} / ${esc(rec.station || '—')}</td><td>COMTRADE 版本</td><td>${rec.revYear}</td></tr>
    <tr><td>录波起点</td><td>${esc(rec.startTime)}</td><td>触发时刻</td><td>${esc(rec.triggerTime)}</td></tr>
    <tr><td>额定频率 / 采样率</td><td>${fmtNum(rec.lineFreq)} Hz / ${fmtNum(rec.sampleRate)} Hz</td><td>采样点 / 时长</td><td>${rec.sampleCount} 点 / ${rec.durationMs.toFixed(1)} ms</td></tr>
    <tr><td>通道数</td><td>模拟量 ${rec.analog.length} 路，开关量 ${rec.digital.length} 路</td><td>电流接线校正</td><td>${corr ? esc(d.correctionText) + '（仅分析，波形为原始采样）' : '未启用'}</td></tr>
  </table>
  <h2>二、智能诊断结论</h2>
  <div class="hero ${groupOf(g.category) === 'short' ? 'short' : groupOf(g.category) === 'normal' ? 'normal' : ''}">
    <div><span class="badge">${esc(g.short)}</span>${dir.result === '区内' || dir.result === '区外' || dir.result === '不确定' ? `<span class="badge ${dirClass(dir.result)}">${esc(dir.label || dir.result)}</span>` : ''}<b>置信度 ${Math.round((g.confidence || 0) * 100)}%（${esc(g.level)}）</b>${g.faultPhases && g.faultPhases !== '—' ? ` · 故障相别：${esc(g.faultPhases)}` : ''}</div>
    <div class="big">${esc(g.type)}</div>
    <div>${esc(g.summary)}</div>
  </div>`;
  if (d.event && d.event.found) {
    h += `<table class="kv"><tr><td>扰动事件</td><td>t = ${fmtMsPlain(d.event.t1, 2)} ~ ${fmtMsPlain(d.event.t2, 2)} ms（时长 ${fmtNum(d.event.durationMs)} ms）</td><td>稳态分析窗</td><td>t = ${fmtMsPlain(d.analysisWin.t1, 2)} ~ ${fmtMsPlain(d.analysisWin.t2, 2)} ms</td></tr></table>`;
  }
  if (dir.applicable) {
    const isShortIn = dir.method === '短路区内认定';
    h += `<h2>三、${isShortIn ? '短路区内认定（方向参考）' : '区内 / 区外方向判别'}</h2><table class="kv"><tr><td>判别方法</td><td>${esc(dir.method)}</td><td>结论</td><td><b>${esc(dir.label)}</b>（${esc(dir.result)}）</td></tr><tr><td>依据</td><td colspan="3">${esc(dir.basis)}</td></tr>`;
    if (dir.method === '零序功率方向法') h += `<tr><td>特征量</td><td colspan="3">φ₀ = ${fmtNum(dir.phi)}°，cosφ₀ = ${fmtNum(dir.cos)}，P₀ = ${fmtNum(dir.p)}，Q₀ = ${fmtNum(dir.q)}</td></tr>`;
    if (isShortIn || dir.method === '正序功率方向法') h += `<tr><td>方向参考量</td><td colspan="3">φ = ∠U₁ − ∠I₁ = ${fmtNum(dir.phi)}°，cosφ = ${fmtNum(dir.cos)}（短路不据此判区外）</td></tr>`;
    h += `</table>`;
  }
  h += `<h2>${dir.applicable ? '四' : '三'}、判据与依据</h2><table class="crit"><tr><th>判据项</th><th>实测值</th><th>判定</th></tr>`;
  for (const c of g.criteria || []) h += `<tr><td>${esc(c.name)}</td><td>${esc(c.value)}</td><td>${esc(c.judge)}</td></tr>`;
  h += `</table>`;
  const notes = [...(g.notes || []), ...(d.warnings || [])];
  if (notes.length) {
    h += `<h2>${dir.applicable ? '五' : '四'}、数据质量提示</h2>` + notes.map((n) => `<div class="warn">${esc(n)}</div>`).join('');
  }
  // 选区测量
  const r = state.region;
  if (r && state.sel) {
    h += `<h2>选区测量（t = ${fmtMsPlain(r.t1, 2)} ~ ${fmtMsPlain(r.t2, 2)} ms，${r.samples} 点，${r.cycles.toFixed(2)} 周波）</h2>`;
    if (r.warnings && r.warnings.length) h += r.warnings.map((w) => `<div class="warn">${esc(w)}</div>`).join('');
    h += `<table><tr><th>通道</th><th>有效值</th><th>基波有效值</th><th>最大幅值</th><th>峰峰值</th><th>直流</th><th>相位(°)</th><th>THD(%)</th></tr>`;
    for (const c of r.channels) h += `<tr><td>${esc(c.name)}${c.unit ? ' (' + esc(c.unit) + ')' : ''}</td><td>${fmtNum(c.rms)}</td><td>${fmtNum(c.fundRms)}</td><td>${fmtNum(c.peak)}</td><td>${fmtNum(c.p2p)}</td><td>${fmtNum(c.dc)}</td><td>${fmtNum(c.angleDeg, 1)}</td><td>${(c.thd * 100).toFixed(1)}</td></tr>`;
    h += `</table>`;
    if (r.zero && r.zero.s > 1e-12) {
      const dj = judgeZeroLocal(r.zero);
      h += `<table class="kv"><tr><td>选区零序功率方向</td><td colspan="3"><b>${esc(dj.label)}</b>：${esc(dj.basis)}（U₀=${fmtNum(r.zero.u0)}，I₀=${fmtNum(r.zero.i0)}，φ₀=${fmtNum(r.zero.phi, 1)}°，P₀=${fmtNum(r.zero.p)}，Q₀=${fmtNum(r.zero.q)}）</td></tr></table>`;
    }
  }
  // 相位差
  if (state.rec) {
    const src = phaseSourceInfo();
    if (src) {
      ensurePhaseDefaults(src);
      const pr = computePhase(state.phase.a, state.phase.b, src.channels);
      if (pr) {
        const it = interpretPhase(state.phase.a, state.phase.b, pr.dphi);
        h += `<h2>相位差分析</h2><table class="kv"><tr><td>通道 A / B</td><td>${esc(pr.A.name)} / ${esc(pr.B.name)}</td><td>Δφ = ∠A − ∠B</td><td><b>${(pr.dphi >= 0 ? '+' : '') + pr.dphi.toFixed(1)}°</b></td></tr>
          <tr><td>幅值（基波有效值）</td><td>${fmtNum(pr.A.fundRms)} / ${fmtNum(pr.B.fundRms)}</td><td>相角</td><td>${fmtNum(pr.A.angleDeg, 1)}° / ${fmtNum(pr.B.angleDeg, 1)}°</td></tr>
          <tr><td>判定</td><td colspan="3"><b>${esc(it.text)}</b>。${esc(it.hint)}（${esc(src.label)}）</td></tr></table>`;
      }
    }
  }
  h += `<h2>波形截图</h2><img src="${snap}" alt="waveform"/>
  <div class="foot">本报告由 RecWave 自动生成，诊断结论基于通用工程判据与录波数据特征，仅供运维分析参考；复杂故障请结合保护动作信息、定值与现场检查综合判断。</div>
  </body></html>`;
  return h;
}

$('btn-report').addEventListener('click', async () => {
  if (!state.rec || !state.diag) return;
  try {
    setBusy(true, '正在生成分析报告…');
    const html = buildReportHTML();
    const filename = `录波分析报告_${state.rec.name}_${timestampName()}.html`;
    const res = await apiPost('/api/save-report', { filename, content: html, filter: 'html', title: '保存录波分析报告（HTML）' });
    if (res.cancelled) { toast('已取消保存'); return; }
    toast('报告已保存：' + res.path, false, 5200);
  } catch (e) {
    toast('导出报告失败：' + e.message, true);
  } finally { setBusy(false); }
});

function csvCell(v) {
  const s = String(v == null ? '' : v);
  return /[",\r\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
}
$('btn-export-summary').addEventListener('click', async () => {
  const entries = state.ws.entries;
  if (!entries.length) return;
  const header = ['序号', '文件名', '相对路径', '装置', '站名', '录波起点', '触发时刻', '采样率Hz', '采样点', '初判类型', '类别', '故障相别', '方向', '置信度', '事件起点ms', '事件终点ms', '摘要'];
  const groupName = { ground: '小电流接地', short: '短路', open: '断线', normal: '正常', other: '失压/扰动' };
  const rows = [header.join(',')];
  entries.forEach((e, i) => {
    const b = e.brief || {};
    rows.push([i + 1, e.name, e.rel, e.device || '', e.station || '', e.startTime || '', e.triggerTime || '', e.sampleRate || '', e.sampleCount || '', b.type || (e.error ? '读取失败: ' + e.error : ''), groupName[b.group] || '', b.faultPhases || '', b.dirResult || '', b.confidence != null ? (b.confidence * 100).toFixed(0) + '%' : '', b.t1 != null ? b.t1.toFixed(2) : '', '', b.summary || ''].map(csvCell).join(','));
  });
  try {
    setBusy(true, '正在生成汇总表…');
    const res = await apiPost('/api/export-summary', {
      filename: `录波初判汇总_${timestampName()}.csv`, content: '\ufeff' + rows.join('\r\n'),
      filter: 'csv', title: '保存录波初判汇总表 (CSV)',
    });
    if (res.cancelled) { toast('已取消保存'); return; }
    toast('汇总表已保存：' + res.path, false, 5200);
  } catch (e) {
    toast('导出汇总失败：' + e.message, true);
  } finally { setBusy(false); }
});

// ============================================================================
// 校正控件
// ============================================================================
function applyCorrectionUI() {
  const c = state.correction;
  $('corr-swap').checked = !!c.swapAC;
  $('corr-inv').checked = !!c.invertI;
  const on = c.swapAC || c.invertI;
  const st = $('corr-state');
  st.textContent = on ? (c.swapAC && c.invertI ? '进出线接反校正' : c.swapAC ? 'IA↔IC 已互换' : '电流反 180°') : '未启用';
  st.classList.toggle('on', on);
}
async function onCorrectionChanged() {
  state.correction = { swapAC: $('corr-swap').checked, invertI: $('corr-inv').checked };
  applyCorrectionUI();
  saveConfig();
  const active = state.ws.activePath || (state.rec && state.rec.path);
  if (state.ws.dir) {
    setBusy(true, '正在按新的接线校正重新分析工作区…');
    try {
      const res = await apiGet('/api/list?dir=' + encodeURIComponent(state.ws.dir) + '&recursive=' + (state.ws.recursive ? 1 : 0) + '&' + corrQuery());
      state.ws.entries = res.entries || []; state.ws.summary = res.summary || {};
      renderWorkspaceHead(res); renderFileList();
    } catch (e) { toast('刷新工作区失败：' + e.message, true); }
    finally { setBusy(false); }
  }
  if (active) state.ws.activePath = active;
  setActiveInList();
  if (state.rec) {
    await diagnoseCurrent();
    if (state.sel) { state.regionBusy = true; renderMeasure(); fetchRegion(); }
    toast(state.correction.swapAC || state.correction.invertI ? '已启用电流接线校正，分析结论已更新' : '已取消接线校正');
  }
}
$('corr-swap').addEventListener('change', onCorrectionChanged);
$('corr-inv').addEventListener('change', onCorrectionChanged);
$('corr-preset').addEventListener('click', () => {
  $('corr-swap').checked = true; $('corr-inv').checked = true; onCorrectionChanged();
});
$('corr-clear').addEventListener('click', () => {
  $('corr-swap').checked = false; $('corr-inv').checked = false; onCorrectionChanged();
});

// ============================================================================
// 其他事件绑定
// ============================================================================
$('btn-open-file').addEventListener('click', async () => {
  try {
    setBusy(true, '请选择 .cfg 录波文件…');
    const r = await apiGet('/api/pick-file?dir=' + encodeURIComponent(state.ws.dir || state.cfg.lastDir || ''));
    setBusy(false);
    if (r.cancelled || !r.path) return;
    const dir = r.path.replace(/[\\/][^\\/]*$/, '');
    if (dir && dir !== state.ws.dir) {
      await loadWorkspace(dir, { keepActive: true });
    }
    const existing = state.ws.entries.find((e) => e.path.toLowerCase() === r.path.toLowerCase());
    if (!existing) {
      state.ws.activePath = r.path;
      setActiveInList();
      toast('该文件不在当前工作区列表中，已单独打开');
    }
    await openFile(r.path, { fromWorkspace: !!existing });
  } catch (e) { setBusy(false); toast('打开文件失败：' + e.message, true); }
});
$('chk-recursive').addEventListener('change', () => {
  if (state.ws.dir) loadWorkspace(state.ws.dir, { keepActive: true });
});
$('btn-mapping').addEventListener('click', openMappingModal);
$('btn-help').addEventListener('click', () => { $('modal-help').hidden = false; });

$('file-list').addEventListener('click', (e) => {
  const item = e.target.closest('.file-item'); if (!item) return;
  openFile(item.dataset.path, { fromWorkspace: true });
});
$('ws-search').addEventListener('input', (e) => { state.ws.query = e.target.value; renderFileList(); });
$('ws-chips').addEventListener('click', (e) => {
  const chip = e.target.closest('.chip'); if (!chip) return;
  state.ws.filter = chip.dataset.group;
  document.querySelectorAll('#ws-chips .chip').forEach((c) => c.classList.toggle('active', c === chip));
  renderFileList();
});

// 工具栏按钮
$('mode-select').addEventListener('click', () => setMode('select'));
$('mode-pan').addEventListener('click', () => setMode('pan'));
function setMode(m) {
  state.mode = m;
  $('mode-select').classList.toggle('active', m === 'select');
  $('mode-pan').classList.toggle('active', m === 'pan');
  waveCanvas.classList.toggle('pan', m === 'pan');
}
$('zoom-in').addEventListener('click', () => zoomTime(1 / 1.4));
$('zoom-out').addEventListener('click', () => zoomTime(1.4));
$('y-in').addEventListener('click', () => zoomY(1.25));
$('y-out').addEventListener('click', () => zoomY(1 / 1.25));
$('fit').addEventListener('click', resetAll);
$('toggle-digital').addEventListener('click', () => {
  state.showAllDigital = !state.showAllDigital;
  $('toggle-digital').textContent = state.showAllDigital ? '开关量：全部' : '开关量：变位';
  scheduleDraw();
});
$('ch-filter-all').addEventListener('click', () => { scheduleDraw(); });

// 面板内事件委托
$('inspector').addEventListener('click', (e) => {
  const btn = e.target.closest('[data-act]'); if (!btn) return;
  const act = btn.dataset.act;
  if (act === 'select-event') selectEventWindow(true);
  else if (act === 'meas-all') selectFullRecord();
  else if (act === 'clear-sel') clearSelection();
  else if (act === 'open-mapping') openMappingModal();
  else if (act === 'open-help') $('modal-help').hidden = false;
});

const origResizeObserver = new ResizeObserver(() => { if (state.rec) { scheduleDraw(); scheduleOverview(); } });
origResizeObserver.observe($('wave-wrap'));
origResizeObserver.observe($('overview'));

// ============================================================================
// 启动
// ============================================================================
async function boot() {
  try {
    state.cfg = await apiGet('/api/config');
    state.correction = state.cfg.correction || { swapAC: false, invertI: false };
    applyCorrectionUI();
    $('chk-recursive').checked = !!state.cfg.recursive;
  } catch (e) { /* ignore */ }
  state.booted = true;
  const params = new URLSearchParams(location.search);
  let openPath = params.get('open') || '';
  openPath = openPath.trim();
  if (openPath) {
    if (/\.cfg$/i.test(openPath)) {
      const dir = openPath.replace(/[\\/][^\\/]*$/, '');
      await loadWorkspace(dir, { keepActive: true });
      await openFile(openPath);
      return;
    }
    await loadWorkspace(openPath, { openFirst: true });
    return;
  }
  if (state.cfg.lastDir) {
    await loadWorkspace(state.cfg.lastDir, { openFirst: true });
  }
}

// 调试/自动化验收钩子（不影响正常使用）
window.__recwave = { get state() { return state; }, buildReportHTML };

// 页面存活心跳（SSE 长连接）：浏览器 --app 回退模式下，窗口关闭后本地服务据此自动退出
try { window.__rwAlive = new EventSource('/api/alive'); } catch (e) { /* ignore */ }

boot();
})();
