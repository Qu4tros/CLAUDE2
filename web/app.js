// StreamDesk web app: pairing, the button deck and settings. The button
// editor lives in editor.js.
import { initEditor } from './editor.js';

const $ = (s, root = document) => root.querySelector(s);
const TOKEN_KEY = 'sd.token';
const PREFS_KEY = 'sd.prefs';
const DECK_KEY = 'sd.deck';

const state = {
  deck: null, server: null, local: false,
  stack: [], editing: false,
  ws: null, connected: false, rid: 0, pending: new Map(), retry: 0, retryTimer: 0,
  pongDue: 0, pendingPin: null, welcomed: false, localInfo: null, qrUrl: '',
};
const prefs = Object.assign({ colsP: 3, colsL: 5, labels: true, vibrate: true, awake: false },
  readJSON(PREFS_KEY));

function readJSON(key) {
  try { return JSON.parse(localStorage.getItem(key)) || {}; } catch { return {}; }
}

// ---------- UI helpers ----------

let toastTimer = 0;
export function toast(msg, err = false) {
  if (!msg) return;
  const t = $('#toast');
  t.textContent = msg;
  t.classList.toggle('err', err);
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { t.hidden = true; }, err ? 4500 : 2200);
}

function vibrate(p) { if (prefs.vibrate && navigator.vibrate) navigator.vibrate(p); }

function show(id) {
  for (const s of ['loading', 'pairScreen', 'deckScreen']) $('#' + s).hidden = s !== id;
}

function contrast(hex) {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex || '');
  if (!m) return '#fff';
  const n = parseInt(m[1], 16);
  const lum = (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
  return lum > 0.62 ? '#111' : '#fff';
}

export function paintKey(el, b) {
  const c = b.color || '#2d333b';
  el.style.setProperty('--c', c);
  el.style.setProperty('--fg', contrast(c));
  const ic = document.createElement('span');
  ic.className = 'ic';
  ic.textContent = b.icon || '';
  const lb = document.createElement('span');
  lb.className = 'lb';
  lb.textContent = b.label || '';
  el.replaceChildren(ic, lb);
  el.title = b.label || '';
}

function defaultName() {
  const ua = navigator.userAgent;
  if (/iPhone/.test(ua)) return 'iPhone';
  if (/iPad/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1)) return 'iPad';
  if (/Android/.test(ua)) return /Mobile/.test(ua) ? 'Android telefon' : 'Android tablet';
  if (/Windows/.test(ua)) return 'Windows tarayıcı';
  if (/Macintosh/.test(ua)) return 'Mac tarayıcı';
  return 'Tarayıcı';
}

// ---------- pairing & connection ----------

async function pair(pin, name) {
  const r = await fetch('/api/pair', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ pin, name }),
  });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || 'Bağlanılamadı');
  localStorage.setItem(TOKEN_KEY, j.token);
}

function showPair(msg = '') {
  closePanels();
  show('pairScreen');
  $('#pairError').textContent = msg || state.pairError || '';
  state.pairError = '';
  if (!$('#nameInput').value) $('#nameInput').value = defaultName();
  setTimeout(() => $('#pinInput').focus(), 50);
}

$('#pairForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const pin = $('#pinInput').value.replace(/\D/g, '');
  $('#pairError').textContent = '';
  try {
    await pair(pin, $('#nameInput').value.trim() || defaultName());
    $('#pinInput').value = '';
    show('loading');
    connect();
  } catch (err) {
    $('#pairError').textContent = err.message;
    vibrate([30, 40, 30]);
  }
});
$('#pinInput').addEventListener('input', (e) => {
  e.target.value = e.target.value.replace(/\D/g, '').slice(0, 6);
  if (e.target.value.length === 6) $('#pairForm').requestSubmit();
});

function connect() {
  clearTimeout(state.retryTimer);
  if (state.ws && state.ws.readyState <= 1) return;
  const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
  state.ws = ws;
  ws.onopen = () => ws.send(JSON.stringify({ t: 'hello', token: localStorage.getItem(TOKEN_KEY) || '' }));
  ws.onmessage = (ev) => {
    let m;
    try { m = JSON.parse(ev.data); } catch { return; }
    onMessage(m);
  };
  ws.onclose = (ev) => {
    if (state.ws !== ws) return;
    state.ws = null;
    setConnected(false);
    failPending('Bağlantı koptu');
    if (ev.code === 4001 || ev.code === 4003) {
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(DECK_KEY);
      if (state.pendingPin) {
        const pin = state.pendingPin;
        state.pendingPin = null;
        pair(pin, defaultName()).then(connect, (err) => showPair(err.message));
        return;
      }
      showPair(ev.code === 4003 ? 'Bu cihazın bağlantısı bilgisayardan kaldırıldı. Yeniden bağlanmak için PIN gir.' : '');
      return;
    }
    const delay = Math.min(5000, 400 * 2 ** state.retry++);
    state.retryTimer = setTimeout(connect, delay);
  };
}

function reconnectNow() {
  state.retry = 0;
  if (!state.connected) connect();
}

let offlineTimer = 0;
function setConnected(on) {
  state.connected = on;
  const dot = $('#connDot');
  dot.classList.toggle('on', on);
  dot.title = on ? `Bağlı: ${state.server?.name || 'bilgisayar'}` : 'Bağlantı yok';
  document.body.classList.toggle('offline', !on);
  clearTimeout(offlineTimer);
  if (on) $('#offline').hidden = true;
  else offlineTimer = setTimeout(() => { $('#offline').hidden = state.connected; }, 1500);
}

function onMessage(m) {
  switch (m.t) {
    case 'welcome':
      state.retry = 0;
      state.pendingPin = null;
      state.local = !!m.local;
      state.server = m.server;
      setConnected(true);
      setDeck(m.deck);
      show('deckScreen');
      if (!state.welcomed) {
        state.welcomed = true;
        if (state.local) loadLocalInfo().then((info) => { if (info && !info.devices.length) openSettings(); });
      }
      break;
    case 'deck':
      setDeck(m.deck);
      break;
    case 'ack':
    case 'saved': {
      const p = state.pending.get(m.rid);
      if (!p) return;
      state.pending.delete(m.rid);
      clearTimeout(p.timer);
      if (m.ok) p.resolve(m); else p.reject(new Error(m.msg || 'Hata'));
      break;
    }
    case 'devices':
      if (m.added) toast(`Yeni cihaz bağlandı: ${m.added}`);
      if (!$('#settings').hidden) loadLocalInfo().then(renderPairInfo);
      break;
    case 'pong':
      state.pongDue = 0;
      break;
  }
}

function request(msg, timeout = 15000) {
  return new Promise((resolve, reject) => {
    if (!state.connected || !state.ws) { reject(new Error('Bilgisayara bağlı değil')); return; }
    const rid = ++state.rid;
    const timer = setTimeout(() => { state.pending.delete(rid); reject(new Error('Bilgisayardan yanıt gelmedi')); }, timeout);
    state.pending.set(rid, { resolve, reject, timer });
    state.ws.send(JSON.stringify({ ...msg, rid }));
  });
}

function failPending(msg) {
  for (const [, p] of state.pending) { clearTimeout(p.timer); p.reject(new Error(msg)); }
  state.pending.clear();
}

// Heartbeat: detect dead connections (e.g. after the phone slept).
setInterval(() => {
  if (!state.connected || !state.ws) return;
  if (state.pongDue && Date.now() > state.pongDue) { state.ws.close(); return; }
  if (!state.pongDue) state.pongDue = Date.now() + 10000;
  state.ws.send('{"t":"ping"}');
}, 20000);
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'visible') { reconnectNow(); applyAwake(); }
});
addEventListener('online', reconnectNow);

// ---------- deck ----------

function setDeck(deck) {
  if (!deck || !Array.isArray(deck.pages) || !deck.pages.length) return;
  state.deck = deck;
  try { localStorage.setItem(DECK_KEY, JSON.stringify(deck)); } catch { /* storage full */ }
  state.stack = state.stack.filter((id) => deck.pages.some((p) => p.id === id));
  if (!state.stack.length) state.stack = [deck.pages[0].id];
  render();
  editor.deckChanged();
}

function currentPage() {
  const id = state.stack[state.stack.length - 1];
  return state.deck.pages.find((p) => p.id === id) || state.deck.pages[0];
}

function navigate(target) {
  const home = state.deck.pages[0].id;
  if (target === 'back') { if (state.stack.length > 1) state.stack.pop(); }
  else if (target === 'home') state.stack = [home];
  else if (state.deck.pages.some((p) => p.id === target)) {
    if (target === home) state.stack = [home];
    else if (currentPage().id !== target) state.stack.push(target);
  } else { toast('Bu sayfa artık yok', true); return; }
  render();
}

function render() {
  if (!state.deck) return;
  const page = currentPage();
  $('#pageTitle').textContent = page.name;
  $('#backBtn').hidden = state.stack.length < 2;
  document.body.classList.toggle('editing', state.editing);
  document.body.classList.toggle('nolabels', !prefs.labels);
  $('#editBtn').classList.toggle('on', state.editing);
  $('#editBar').hidden = !state.editing;
  const slots = page.buttons.slice();
  if (state.editing) {
    const cols = columns();
    const fill = Math.max(1, cols - (slots.length % cols || cols)) % cols || 1;
    for (let i = 0; i < fill; i++) slots.push(null);
  }
  const grid = $('#grid');
  grid.replaceChildren(...slots.map((b, i) => {
    let el;
    if (b) {
      el = document.createElement('button');
      el.type = 'button';
      el.className = 'key';
      paintKey(el, b);
    } else {
      el = document.createElement('div');
      el.className = 'slot';
      if (state.editing) el.title = 'Buton ekle';
    }
    el.dataset.i = i;
    if (state.editing && editor.isOpen(page.id, i)) el.classList.add('selected');
    return el;
  }));
  layout();
  if (state.editing) renderTabs();
}

function columns() {
  return Math.max(1, +(innerHeight >= innerWidth ? prefs.colsP : prefs.colsL) || 3);
}

function layout() {
  const grid = $('#grid');
  const cols = columns();
  const n = Math.max(1, grid.children.length);
  const rows = Math.ceil(n / cols);
  const gap = Math.round(Math.min(innerWidth, innerHeight) * 0.022) + 6;
  const w = grid.clientWidth - gap * 2;
  const h = grid.clientHeight - gap * 2;
  let size = Math.floor(Math.min((w - gap * (cols - 1)) / cols, (h - gap * (rows - 1)) / rows));
  size = Math.max(56, Math.min(size, 200));
  grid.style.setProperty('--cols', cols);
  grid.style.setProperty('--size', size + 'px');
  grid.style.setProperty('--gap', gap + 'px');
}
new ResizeObserver(() => layout()).observe($('#grid'));
addEventListener('orientationchange', () => setTimeout(render, 200));

// Press on pointerdown for the lowest latency; edit on click.
const grid = $('#grid');
grid.addEventListener('pointerdown', (e) => {
  applyAwake();
  if (state.editing) return;
  const el = e.target.closest('.key');
  if (!el) return;
  e.preventDefault();
  el.classList.add('pressed');
  press(el, currentPage().buttons[+el.dataset.i]);
});
const unpress = () => document.querySelectorAll('.key.pressed').forEach((k) => k.classList.remove('pressed'));
addEventListener('pointerup', unpress);
addEventListener('pointercancel', unpress);
grid.addEventListener('click', (e) => {
  if (!state.editing) return;
  const el = e.target.closest('.key, .slot');
  if (el) editor.open(currentPage().id, +el.dataset.i);
});
grid.addEventListener('contextmenu', (e) => e.preventDefault());

function flash(el, cls) {
  el.classList.remove('ok', 'fail');
  void el.offsetWidth;
  el.classList.add(cls);
  setTimeout(() => el.classList.remove(cls), 800);
}

async function press(el, b) {
  if (!b) return;
  vibrate(12);
  if (b.confirm && !confirm(`"${b.label || b.icon || 'Buton'}" çalıştırılsın mı?`)) { unpress(); return; }
  if (b.action.type === 'page') { navigate(b.action.page); return; }
  if (b.action.type === 'none') return;
  try {
    const r = await request({ t: 'press', page: currentPage().id, id: b.id }, 120000);
    flash(el, 'ok');
    if (r.msg) toast(r.msg);
  } catch (err) {
    flash(el, 'fail');
    vibrate([30, 40, 30]);
    toast(err.message, true);
  }
}

async function saveDeck(deck) {
  const r = await request({ t: 'save', deck }, 15000);
  deck.rev = r.rev;
  setDeck(deck);
}

// ---------- edit mode & pages ----------

function setEditing(on) {
  state.editing = on;
  if (!on) editor.close();
  render();
}
$('#editBtn').addEventListener('click', () => setEditing(!state.editing));
$('#doneBtn').addEventListener('click', () => setEditing(false));
$('#backBtn').addEventListener('click', () => navigate('back'));

function renderTabs() {
  const cur = currentPage().id;
  $('#pageTabs').replaceChildren(...state.deck.pages.map((p) => {
    const b = document.createElement('button');
    b.className = 'chip' + (p.id === cur ? ' current' : '');
    b.textContent = p.name;
    b.addEventListener('click', () => { state.stack = p.id === state.deck.pages[0].id ? [p.id] : [state.deck.pages[0].id, p.id]; render(); });
    return b;
  }));
  $('#deletePageBtn').hidden = cur === state.deck.pages[0].id;
}

const newId = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36).slice(-4);

$('#addPageBtn').addEventListener('click', async () => {
  const name = prompt('Yeni sayfanın adı', 'Yeni sayfa');
  if (!name || !name.trim()) return;
  const deck = structuredClone(state.deck);
  const id = 'p' + newId();
  deck.pages.push({ id, name: name.trim().slice(0, 40), buttons: [
    { id: newId(), icon: '⬅️', label: 'Geri', color: '#111827', action: { type: 'page', page: 'back' } },
  ] });
  try { await saveDeck(deck); navigate(id); toast('Sayfa eklendi. Ana sayfaya bir "Sayfaya git" butonu eklemeyi unutma.'); }
  catch (err) { toast(err.message, true); }
});
$('#renamePageBtn').addEventListener('click', async () => {
  const page = currentPage();
  const name = prompt('Sayfa adı', page.name);
  if (!name || !name.trim()) return;
  const deck = structuredClone(state.deck);
  deck.pages.find((p) => p.id === page.id).name = name.trim().slice(0, 40);
  try { await saveDeck(deck); } catch (err) { toast(err.message, true); }
});
$('#deletePageBtn').addEventListener('click', async () => {
  const page = currentPage();
  if (page.id === state.deck.pages[0].id) return;
  if (!confirm(`"${page.name}" sayfası ve içindeki butonlar silinsin mi?`)) return;
  const deck = structuredClone(state.deck);
  deck.pages = deck.pages.filter((p) => p.id !== page.id);
  for (const p of deck.pages) for (const b of p.buttons) {
    if (b && b.action.type === 'page' && b.action.page === page.id) b.action = { type: 'none' };
  }
  try { await saveDeck(deck); state.stack = [deck.pages[0].id]; render(); } catch (err) { toast(err.message, true); }
});

// ---------- settings ----------

function closePanels() {
  editor.close();
  $('#settings').hidden = true;
  syncPanelClass();
}
function syncPanelClass() {
  document.body.classList.toggle('panel-open', !$('#editor').hidden || !$('#settings').hidden);
  requestAnimationFrame(layout);
}

async function loadLocalInfo() {
  try {
    const r = await fetch('/api/local');
    if (!r.ok) return null;
    state.localInfo = await r.json();
    return state.localInfo;
  } catch { return null; }
}

function renderPairInfo(info) {
  if (!info) return;
  $('#pinText').textContent = info.pin;
  if (!info.urls.includes(state.qrUrl)) state.qrUrl = info.urls[0];
  $('#qrImg').src = '/api/qr.svg?u=' + encodeURIComponent(state.qrUrl);
  $('#urlList').replaceChildren(...info.urls.map((u) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = u;
    b.className = u === state.qrUrl ? 'sel' : '';
    b.addEventListener('click', () => { state.qrUrl = u; renderPairInfo(info); });
    return b;
  }));
  const list = $('#deviceList');
  if (!info.devices.length) {
    const li = document.createElement('li');
    li.innerHTML = '<span class="muted">Henüz eşleşmiş cihaz yok.</span>';
    list.replaceChildren(li);
    return;
  }
  list.replaceChildren(...info.devices.map((d) => {
    const li = document.createElement('li');
    const grow = document.createElement('div');
    grow.className = 'grow';
    const name = document.createElement('div');
    name.textContent = '📱 ' + d.name;
    const sub = document.createElement('div');
    sub.className = 'sub';
    sub.textContent = 'Son görülme: ' + new Date(d.lastSeen).toLocaleString('tr-TR');
    grow.append(name, sub);
    const rm = document.createElement('button');
    rm.type = 'button';
    rm.className = 'chip danger';
    rm.textContent = 'Kaldır';
    rm.addEventListener('click', async () => {
      if (!confirm(`"${d.name}" cihazının bağlantısı kaldırılsın mı?`)) return;
      await fetch('/api/devices/' + encodeURIComponent(d.id), { method: 'DELETE' });
      renderPairInfo(await loadLocalInfo());
    });
    li.append(grow, rm);
    return li;
  }));
}

function fillSelect(sel, from, to, value) {
  sel.replaceChildren(...Array.from({ length: to - from + 1 }, (_, i) => new Option(String(from + i), String(from + i))));
  sel.value = String(value);
}

function openSettings() {
  editor.close();
  fillSelect($('#colsP'), 2, 8, prefs.colsP);
  fillSelect($('#colsL'), 3, 12, prefs.colsL);
  $('#labelsChk').checked = prefs.labels;
  $('#vibrateChk').checked = prefs.vibrate;
  $('#awakeChk').checked = prefs.awake;
  $('#vibrateChk').closest('label').hidden = !navigator.vibrate;
  $('#iosTip').hidden = !/iPhone|iPad/.test(navigator.userAgent) || matchMedia('(display-mode: standalone)').matches;
  $('#pairSection').hidden = !state.local;
  $('#forgetSection').hidden = state.local || !localStorage.getItem(TOKEN_KEY);
  const s = state.server;
  const osName = { windows: 'Windows', darwin: 'macOS', linux: 'Linux' }[s?.os] || s?.os || '';
  $('#about').textContent = `StreamDesk ${s?.version || ''} · ${s?.name || ''} ${osName ? '(' + osName + ')' : ''} · Kesit Cloud`;
  $('#settings').hidden = false;
  syncPanelClass();
  if (state.local) loadLocalInfo().then(renderPairInfo);
}
$('#settingsBtn').addEventListener('click', () => ($('#settings').hidden ? openSettings() : closePanels()));
$('#newPinBtn').addEventListener('click', async () => {
  await fetch('/api/pin', { method: 'POST' });
  renderPairInfo(await loadLocalInfo());
  toast('Yeni PIN oluşturuldu');
});
setInterval(() => { if (state.local && !$('#settings').hidden) loadLocalInfo().then(renderPairInfo); }, 5000);

function savePrefs() {
  localStorage.setItem(PREFS_KEY, JSON.stringify(prefs));
  render();
}
$('#colsP').addEventListener('change', (e) => { prefs.colsP = +e.target.value; savePrefs(); });
$('#colsL').addEventListener('change', (e) => { prefs.colsL = +e.target.value; savePrefs(); });
$('#labelsChk').addEventListener('change', (e) => { prefs.labels = e.target.checked; savePrefs(); });
$('#vibrateChk').addEventListener('change', (e) => { prefs.vibrate = e.target.checked; savePrefs(); vibrate(15); });
$('#awakeChk').addEventListener('change', (e) => { prefs.awake = e.target.checked; savePrefs(); applyAwake(); });

$('#exportBtn').addEventListener('click', () => {
  const blob = new Blob([JSON.stringify({ app: 'streamdesk', deck: state.deck }, null, 2)], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `streamdesk-yedek-${new Date().toISOString().slice(0, 10)}.json`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
});
$('#importFile').addEventListener('change', async (e) => {
  const file = e.target.files[0];
  e.target.value = '';
  if (!file) return;
  try {
    const data = JSON.parse(await file.text());
    const deck = data.deck || data;
    if (!Array.isArray(deck.pages) || !deck.pages.length) throw new Error('Bu dosya bir StreamDesk yedeği değil');
    if (!confirm('Mevcut düzenin yerine yedekteki düzen yüklensin mi?')) return;
    state.stack = [];
    await saveDeck(deck);
    toast('Yedek yüklendi');
  } catch (err) { toast(err.message, true); }
});
$('#forgetBtn').addEventListener('click', () => {
  if (!confirm('Bu cihazın bağlantısı kaldırılsın mı? Yeniden bağlanmak için PIN gerekir.')) return;
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(DECK_KEY);
  const ws = state.ws;
  state.ws = null;
  ws?.close();
  setConnected(false);
  showPair();
});

for (const btn of document.querySelectorAll('[data-close]')) {
  btn.addEventListener('click', () => {
    if (btn.closest('#editor')) editor.close(); else closePanels();
  });
}
addEventListener('keydown', (e) => { if (e.key === 'Escape' && !editor.recording()) closePanels(); });

// ---------- fullscreen & keep awake ----------

const fsBtn = $('#fsBtn');
fsBtn.hidden = !document.fullscreenEnabled;
fsBtn.addEventListener('click', () => {
  if (document.fullscreenElement) document.exitFullscreen();
  else document.documentElement.requestFullscreen({ navigationUI: 'hide' }).catch(() => {});
});

let wakeLock = null;
let awakeVideo = null;
async function applyAwake() {
  if (!prefs.awake) {
    wakeLock?.release?.().catch(() => {});
    wakeLock = null;
    awakeVideo?.pause();
    return;
  }
  if ('wakeLock' in navigator) {
    try {
      if (!wakeLock || wakeLock.released) wakeLock = await navigator.wakeLock.request('screen');
      return;
    } catch { /* fall back to video below */ }
  }
  // Plain http on a LAN is not a secure context, so the Wake Lock API is
  // missing; a tiny looping video keeps most phones awake instead.
  if (!awakeVideo) {
    awakeVideo = document.createElement('video');
    awakeVideo.src = '/awake.mp4';
    awakeVideo.muted = true;
    awakeVideo.loop = true;
    awakeVideo.playsInline = true;
    awakeVideo.setAttribute('playsinline', '');
    awakeVideo.style.cssText = 'position:fixed;width:2px;height:2px;opacity:0.01;pointer-events:none;bottom:0;left:0';
    document.body.append(awakeVideo);
  }
  awakeVideo.play().catch(() => {});
}

// ---------- start ----------

const editor = initEditor({ getDeck: () => state.deck, getServer: () => state.server, saveDeck, request, paintKey, toast, onPanel: syncPanelClass, render });

function boot() {
  setTimeout(() => { $('#loadingHint').hidden = false; }, 5000);
  const url = new URL(location.href);
  const pin = url.searchParams.get('pin');
  if (pin) history.replaceState(null, '', '/');
  const cached = readJSON(DECK_KEY);
  if (cached.pages && localStorage.getItem(TOKEN_KEY)) { setDeck(cached); show('deckScreen'); setConnected(false); }
  if (pin && !localStorage.getItem(TOKEN_KEY)) {
    pair(pin.replace(/\D/g, ''), defaultName()).then(connect, (err) => {
      // The PIN may have changed. Connect anyway: this computer's own browser
      // still gets in, others see the pairing screen with this error.
      state.pairError = err.message;
      connect();
    });
    return;
  }
  if (pin) state.pendingPin = pin.replace(/\D/g, '');
  connect();
}

boot();
