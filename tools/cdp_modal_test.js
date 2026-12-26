// 真实鼠标点击验收：右上角“通道映射 / 算法说明”按钮（非 JS .click()）
const { spawn } = require('child_process');
const fs = require('fs');
const path = require('path');
const os = require('os');
const EDGE = 'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe';
const PORT = 9334;
const baseURL = process.argv[2] || 'http://127.0.0.1:18766/';
const openFile = process.argv[3] || '';
const outDir = path.join(__dirname, '..', 'shots');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  const profile = path.join(os.tmpdir(), 'rw-modal-' + Date.now());
  const edge = spawn(EDGE, ['--headless=new', '--disable-gpu', '--no-first-run', '--hide-scrollbars',
    '--remote-debugging-port=' + PORT, '--user-data-dir=' + profile, '--window-size=1840,1120', 'about:blank'], { stdio: 'ignore' });
  let ver = null;
  for (let i = 0; i < 50; i++) { try { ver = await (await fetch(`http://127.0.0.1:${PORT}/json/version`)).json(); break; } catch (e) { await sleep(200); } }
  if (!ver) throw new Error('Edge 未启动');
  const target = await (await fetch(`http://127.0.0.1:${PORT}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  let seq = 0; const pending = new Map(); const errors = [];
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { const p = pending.get(m.id); pending.delete(m.id); m.error ? p.rej(new Error(JSON.stringify(m.error))) : p.res(m.result); return; }
    if (m.method === 'Runtime.exceptionThrown') errors.push('EXC: ' + (m.params.exceptionDetails.exception && m.params.exceptionDetails.exception.description || m.params.exceptionDetails.text));
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const id = ++seq; pending.set(id, { res, rej }); ws.send(JSON.stringify({ id, method, params })); });
  const ev = async (expression) => { const r = await send('Runtime.evaluate', { expression, returnByValue: true }); if (r.exceptionDetails) throw new Error(r.exceptionDetails.text); return r.result.value; };
  const shot = async (name) => { const r = await send('Page.captureScreenshot', { format: 'png' }); fs.writeFileSync(path.join(outDir, name), Buffer.from(r.data, 'base64')); console.log('  [shot]', name); };
  const clickEl = async (sel) => {
    const rect = await ev(`(() => { const r = document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return {x: r.left + r.width/2, y: r.top + r.height/2}; })()`);
    await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: rect.x, y: rect.y });
    await send('Input.dispatchMouseEvent', { type: 'mousePressed', x: rect.x, y: rect.y, button: 'left', clickCount: 1 });
    await send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: rect.x, y: rect.y, button: 'left', clickCount: 1 });
    return rect;
  };
  await send('Page.enable'); await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1840, height: 1120, deviceScaleFactor: 1, mobile: false });
  await send('Page.navigate', { url: baseURL + (openFile ? '?open=' + encodeURIComponent(openFile) : '') });
  await sleep(3200);

  console.log('== 真实鼠标点击「通道映射」');
  const r1 = await clickEl('#btn-mapping');
  await sleep(400);
  console.log('  rect:', JSON.stringify(r1), 'modal hidden =', await ev(`document.getElementById('modal-mapping').hidden`), 'options =', await ev(`document.querySelectorAll('#map-grid select').length`));
  await shot('t09_mapping.png');
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await sleep(300);
  console.log('  Esc 后 modal hidden =', await ev(`document.getElementById('modal-mapping').hidden`));

  console.log('== 真实鼠标点击「算法说明」');
  const r2 = await clickEl('#btn-help');
  await sleep(400);
  console.log('  rect:', JSON.stringify(r2), 'modal hidden =', await ev(`document.getElementById('modal-help').hidden`), 'text len =', await ev(`document.querySelector('#modal-help .help-body').innerText.length`));
  await shot('t10_help.png');
  console.log('  console errors:', errors.length ? errors.join(' | ') : '(无)');
  ws.close(); try { edge.kill(); } catch (e) {}
  await sleep(300);
  process.exit(errors.length ? 2 : 0);
}
main().catch((e) => { console.error('FAILED', e); process.exit(1); });
