// UI 自动化验收脚本：启动无头 Edge，经 CDP 驱动真实交互并截图。
// 用法: node tools/cdp_test.js <baseURL> <openFilePath>
const { spawn } = require('child_process');
const fs = require('fs');
const path = require('path');
const os = require('os');

const EDGE = 'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe';
const PORT = 9333;
const baseURL = process.argv[2] || 'http://127.0.0.1:18766/';
const openFile = process.argv[3] || '';
const outDir = path.join(__dirname, '..', 'shots');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  fs.mkdirSync(outDir, { recursive: true });
  const profile = path.join(os.tmpdir(), 'rw-edge-' + Date.now());
  const edge = spawn(EDGE, [
    '--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check', '--hide-scrollbars',
    '--remote-debugging-port=' + PORT, '--user-data-dir=' + profile, '--window-size=1560,940', 'about:blank',
  ], { stdio: 'ignore' });
  const cleanup = () => { try { edge.kill(); } catch (e) {} };
  process.on('exit', cleanup);

  let ver = null;
  for (let i = 0; i < 50; i++) {
    try { ver = await (await fetch(`http://127.0.0.1:${PORT}/json/version`)).json(); break; } catch (e) { await sleep(200); }
  }
  if (!ver) throw new Error('Edge DevTools 未启动');
  const target = await (await fetch(`http://127.0.0.1:${PORT}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  let seq = 0; const pending = new Map(); const errors = [];
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { const p = pending.get(m.id); pending.delete(m.id); m.error ? p.rej(new Error(JSON.stringify(m.error))) : p.res(m.result); return; }
    if (m.method === 'Runtime.exceptionThrown') {
      const d = m.params.exceptionDetails;
      errors.push('EXCEPTION: ' + (d.exception && d.exception.description || d.text) + ' @' + d.url + ':' + d.lineNumber);
    } else if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') {
      errors.push('CONSOLE.ERROR: ' + m.params.args.map((a) => a.value || a.description).join(' '));
    } else if (m.method === 'Log.entryAdded' && m.params.entry.level === 'error') {
      errors.push('LOG: ' + m.params.entry.text + ' ' + (m.params.entry.url || ''));
    }
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const id = ++seq; pending.set(id, { res, rej }); ws.send(JSON.stringify({ id, method, params })); });
  const evaluate = async (expression) => {
    const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (r.exceptionDetails) throw new Error('eval error: ' + (r.exceptionDetails.exception && r.exceptionDetails.exception.description || r.exceptionDetails.text));
    return r.result.value;
  };
  const shot = async (name) => {
    const r = await send('Page.captureScreenshot', { format: 'png' });
    const f = path.join(outDir, name);
    fs.writeFileSync(f, Buffer.from(r.data, 'base64'));
    console.log('  [shot]', name, (fs.statSync(f).size / 1024).toFixed(0) + 'KB');
  };
  const mouse = async (type, x, y, extra = {}) => send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: type === 'mouseMoved' ? 0 : 1, ...extra });

  await send('Page.enable'); await send('Runtime.enable'); await send('Log.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1560, height: 940, deviceScaleFactor: 1, mobile: false });
  const url = baseURL + (openFile ? '?open=' + encodeURIComponent(openFile) : '');
  await send('Page.navigate', { url });
  await sleep(3200);

  const log = async (label) => {
    const info = await evaluate(`(() => ({
      top: document.getElementById('top-current').innerText.replace(/\\n/g,' '),
      readout: document.getElementById('tb-readout').innerText,
      tab: document.querySelector('.tab.active').innerText,
      files: document.querySelectorAll('.file-item').length,
      loading: !document.getElementById('wave-loading').hidden,
    }))()`);
    console.log('  [' + label + ']', JSON.stringify(info));
    return info;
  };

  console.log('== 1. 初始加载（弧光接地样例）');
  await log('init');
  await shot('t01_init.png');

  console.log('== 2. 鼠标悬停读数');
  await mouse('mouseMoved', 620, 250);
  await sleep(350);
  const tip = await evaluate(`document.getElementById('tooltip').hidden ? '(hidden)' : document.getElementById('tooltip').innerText.replace(/\\n/g,' | ')`);
  console.log('  tooltip:', tip.slice(0, 260));
  await shot('t02_hover.png');
  await mouse('mouseMoved', 60, 60);

  console.log('== 3. 拖动框选 → 选区测量');
  await mouse('mousePressed', 560, 300);
  for (let x = 580; x <= 800; x += 20) { await mouse('mouseMoved', x, 300, { buttons: 1 }); await sleep(20); }
  await mouse('mouseReleased', 800, 300);
  await sleep(700);
  await log('after-select');
  const meas = await evaluate(`document.getElementById('tab-measure').innerText.replace(/\\n+/g,' | ').slice(0, 520)`);
  console.log('  measure:', meas);
  await shot('t03_measure.png');

  console.log('== 4. 相位差 Tab');
  await evaluate(`document.querySelector('.tab[data-tab="phase"]').click()`);
  await sleep(400);
  const ph = await evaluate(`document.getElementById('tab-phase').innerText.replace(/\\n+/g,' | ').slice(0, 420)`);
  console.log('  phase:', ph);
  await shot('t04_phase.png');

  console.log('== 5. 滚轮缩放时间轴 + Ctrl 滚轮缩放幅值');
  await send('Input.dispatchMouseEvent', { type: 'mouseWheel', x: 700, y: 300, deltaX: 0, deltaY: -240 });
  await sleep(250);
  await log('po-zoom');
  await send('Input.dispatchMouseEvent', { type: 'mouseWheel', x: 700, y: 170, deltaX: 0, deltaY: -200, modifiers: 2 });
  await sleep(350);
  await shot('t05_zoomed.png');

  console.log('== 6. 单击固定游标 A');
  await evaluate(`document.getElementById('fit').click()`);
  await sleep(250);
  await mouse('mousePressed', 900, 200); await mouse('mouseReleased', 900, 200);
  await sleep(300);
  await log('pinned');
  const curTab = await evaluate(`document.querySelector('.tab.active') && document.querySelector('.tab.active').dataset.tab`);
  const curText = await evaluate(`document.getElementById('tab-cursor').hidden ? '(hidden)' : document.getElementById('tab-cursor').innerText.replace(/\\n+/g,' | ').slice(0, 420)`);
  console.log('  active tab:', curTab, 'cursor panel:', curText);
  await shot('t11_cursor.png');
  // 再次点击同一位置 → 取消游标，面板应回到提示状态
  await mouse('mousePressed', 900, 200); await mouse('mouseReleased', 900, 200);
  await sleep(250);
  const curOff = await evaluate(`document.getElementById('tab-cursor').innerText.replace(/\\n+/g,' | ').slice(0, 80)`);
  console.log('  after second click (unpin):', curOff);
  // 重新固定游标 A 供后续步骤使用
  await mouse('mousePressed', 900, 200); await mouse('mouseReleased', 900, 200);
  await sleep(250);

  console.log('== 7. 开启“进出线接反”校正');
  await evaluate(`document.getElementById('corr-preset').click()`);
  await sleep(1600);
  const after = await log('corrected');
  const briefs = await evaluate(`[...document.querySelectorAll('.file-item')].slice(0,6).map(e=>e.innerText.replace(/\\n/g,' / ')).join(' || ')`);
  console.log('  briefs:', briefs.slice(0, 520));
  await shot('t06_correction.png');

  console.log('== 8. 点击另一份文件（两相短路样例）');
  await evaluate(`(() => { const el=[...document.querySelectorAll('.file-item')].find(e=>e.dataset.path.includes('0347')); if(el) el.click(); return !!el; })()`);
  await sleep(1500);
  await log('file-0347');
  const diag = await evaluate(`document.getElementById('tab-diag').innerText.replace(/\\n+/g,' | ').slice(0,420)`);
  console.log('  diag:', diag);
  await shot('t07_0347.png');

  console.log('== 9. 关闭校正并打开事件分析窗');
  await evaluate(`document.getElementById('corr-clear').click()`);
  await sleep(1400);
  await evaluate(`(() => { const b=document.querySelector('[data-act="select-event"]'); if(b) b.click(); return !!b; })()`);
  await sleep(900);
  await log('event-window');
  await shot('t08_event_window.png');

  console.log('== 9.5 报告 HTML 生成校验（不弹保存框）');
  const rep = await evaluate(`window.__recwave.buildReportHTML()`);
  fs.writeFileSync(path.join(outDir, 'sample_report.html'), rep);
  console.log('  report html length:', rep.length, 'has img:', rep.includes('data:image/png'), 'has table:', rep.includes('正序功率方向') || rep.includes('零序功率方向'));
  const noZero = await evaluate(`document.getElementById('tab-measure').innerText.includes('零序功率方向（选区）')`);
  console.log('  0347 选区是否出现零序方向卡（应为 false）:', noZero);

  console.log('== 10. 打开通道映射弹窗并截图，然后关闭');
  await evaluate(`document.getElementById('btn-mapping').click()`);
  await sleep(300);
  await shot('t09_mapping.png');
  await evaluate(`document.querySelector('#modal-mapping [data-close]').click()`);

  console.log('== 11. 打开算法说明弹窗');
  await evaluate(`document.getElementById('btn-help').click()`);
  await sleep(300);
  await shot('t10_help.png');
  await evaluate(`document.querySelector('#modal-help [data-close]').click()`);

  console.log('\n== 控制台错误 ==');
  console.log(errors.length ? errors.join('\n') : '(无)');
  ws.close(); cleanup();
  await sleep(300);
  process.exit(errors.length ? 2 : 0);
}
main().catch((e) => { console.error('TEST FAILED:', e); process.exit(1); });
