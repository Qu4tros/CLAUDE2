// Button editor panel: appearance, action fields, hotkey recorder, presets.

const EMOJI = ('🎤 🔇 🔊 🔉 ⏯️ ⏭️ ⏮️ ⏹️ ⏺️ 🎵 🎧 🎮 🕹️ 📷 🎥 🎬 🔴 🟢 🟡 🔵 💬 📝 📋 ✂️ 📄 📁 📂 💾 🖥️ 💻 ' +
  '⌨️ 🖱️ 🌐 🔍 🔒 🔓 🔑 ⚙️ 🛠️ 🧮 📊 📈 🗓️ ⏰ ⏱️ ☕ 🍕 🎉 ⭐ ❤️ 🔥 ✅ ❌ ⚠️ 💡 🚀 🏠 ⬅️ ➡️ ⬆️ ⬇️ ' +
  '🔄 📸 🖼️ 🎨 🧩 👋 👍 😂 😎 💤 🌙 ☀️ ⚡ 📢 🔔 🔕 🎙️ 📺 🛒 ✉️ 📞 🧹 🗑️ ⏻').split(' ');
const COLORS = ['#2d333b', '#1f6feb', '#0e7490', '#238636', '#65a30d', '#ca8a04', '#ea580c', '#dc2626',
  '#db2777', '#9333ea', '#4f46e5', '#111827'];

const OPEN_PRESETS = {
  windows: [['📝 Not Defteri', 'notepad'], ['🧮 Hesap Makinesi', 'calc'], ['📂 Dosya Gezgini', 'explorer'],
    ['🖌️ Paint', 'mspaint'], ['⚙️ Ayarlar', 'ms-settings:'], ['🔊 Ses ayarları', 'ms-settings:sound'],
    ['📥 İndirilenler', '%USERPROFILE%\\Downloads'], ['🌐 Web sitesi', 'https://']],
  darwin: [['📝 TextEdit', 'TextEdit'], ['🧮 Hesap Makinesi', 'Calculator'], ['📂 Ev klasörü', '~'],
    ['📥 İndirilenler', '~/Downloads'], ['⚙️ Sistem Ayarları', 'System Settings'], ['🌐 Web sitesi', 'https://']],
  linux: [['🧮 Hesap Makinesi', 'gnome-calculator'], ['📂 Ev klasörü', '~'], ['📥 İndirilenler', '~/Downloads'],
    ['🌐 Web sitesi', 'https://']],
};
const CMD_PRESETS = {
  windows: [['⏻ Bilgisayarı kapat', 'shutdown /s /t 0', true], ['🔁 Yeniden başlat', 'shutdown /r /t 0', true],
    ['💤 Uyku', 'rundll32.exe powrprof.dll,SetSuspendState 0,1,0', true], ['🚪 Oturumu kapat', 'shutdown /l', true],
    ['🗑️ Çöp kutusunu boşalt', 'powershell -NoProfile -Command "Clear-RecycleBin -Force"', true],
    ['🌐 IP adresim', 'powershell -NoProfile -Command "(Get-NetIPAddress -AddressFamily IPv4 | ? IPAddress -notlike \'127.*\').IPAddress"', false]],
  darwin: [['💤 Uyku', 'pmset sleepnow', true], ['🌑 Ekranı kapat', 'pmset displaysleepnow', false]],
  linux: [['💤 Uyku', 'systemctl suspend', true], ['⏻ Kapat', 'systemctl poweroff', true], ['🔁 Yeniden başlat', 'systemctl reboot', true]],
};

const CODE_MAP = {
  Space: 'space', Enter: 'enter', NumpadEnter: 'enter', Escape: 'esc', Tab: 'tab', Backspace: 'backspace',
  Delete: 'delete', Insert: 'insert', Home: 'home', End: 'end', PageUp: 'pageup', PageDown: 'pagedown',
  ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right', PrintScreen: 'printscreen',
  Pause: 'pause', CapsLock: 'capslock', NumLock: 'numlock', ScrollLock: 'scrolllock', ContextMenu: 'menu',
  Minus: 'minus', Equal: 'equal', Comma: 'comma', Period: 'period', Slash: 'slash', Backslash: 'backslash',
  Semicolon: 'semicolon', Quote: 'quote', BracketLeft: 'bracketleft', BracketRight: 'bracketright', Backquote: 'backquote',
  NumpadMultiply: 'nummul', NumpadAdd: 'numadd', NumpadSubtract: 'numsub', NumpadDecimal: 'numdec', NumpadDivide: 'numdiv',
  MediaPlayPause: 'playpause', MediaTrackNext: 'next', MediaTrackPrevious: 'prev', MediaStop: 'stop',
  AudioVolumeUp: 'volup', AudioVolumeDown: 'voldown', AudioVolumeMute: 'mute',
};
const MOD_CODES = { ControlLeft: 'ctrl', ControlRight: 'ctrl', ShiftLeft: 'shift', ShiftRight: 'shift',
  AltLeft: 'alt', AltRight: 'alt', MetaLeft: 'win', MetaRight: 'win', OSLeft: 'win', OSRight: 'win' };
const MOD_ORDER = ['ctrl', 'shift', 'alt', 'win'];

function codeToKey(code) {
  if (CODE_MAP[code]) return CODE_MAP[code];
  let m;
  if ((m = /^Key([A-Z])$/.exec(code))) return m[1].toLowerCase();
  if ((m = /^Digit(\d)$/.exec(code))) return m[1];
  if ((m = /^Numpad(\d)$/.exec(code))) return 'num' + m[1];
  if ((m = /^F(\d{1,2})$/.exec(code))) return 'f' + m[1];
  return null;
}

const newId = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36).slice(-4);

export function initEditor(api) {
  const panel = document.getElementById('editor');
  const form = document.getElementById('btnForm');
  const f = form.elements;
  const preview = document.getElementById('preview');
  const recordBtn = document.getElementById('recordBtn');
  const errBox = document.getElementById('edError');
  let cur = null; // { pageId, index, draft, isNew }
  let recording = null;
  let presetsOS = '';

  // Emoji and color pickers are built once.
  const emojiGrid = document.getElementById('emojiGrid');
  emojiGrid.replaceChildren(...EMOJI.map((e) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = e;
    b.addEventListener('click', () => { f.icon.value = e; sync(); });
    return b;
  }));
  const colorRow = document.getElementById('colorRow');
  const colorInput = document.createElement('input');
  colorInput.type = 'color';
  colorInput.title = 'Özel renk';
  colorInput.addEventListener('input', () => { cur.draft.color = colorInput.value; sync(); });
  colorRow.replaceChildren(...COLORS.map((c) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.style.background = c;
    b.dataset.c = c;
    b.title = c;
    b.addEventListener('click', () => { cur.draft.color = c; sync(); });
    return b;
  }), colorInput);

  recordBtn.hidden = !matchMedia('(hover: hover) and (pointer: fine)').matches;

  function chip(label, onClick) {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'chip';
    b.textContent = label;
    b.addEventListener('click', onClick);
    return b;
  }

  function buildPresets() {
    const os = api.getServer()?.os || 'windows';
    if (os === presetsOS) return;
    presetsOS = os;
    const iconOf = (label) => label.split(' ')[0];
    const nameOf = (label) => label.split(' ').slice(1).join(' ');
    document.getElementById('openPresets').replaceChildren(...(OPEN_PRESETS[os] || OPEN_PRESETS.linux).map(([label, target]) =>
      chip(label, () => {
        f.target.value = target;
        if (!f.label.value) f.label.value = nameOf(label);
        if (!f.icon.value) f.icon.value = iconOf(label);
        sync();
        f.target.focus();
      })));
    document.getElementById('cmdPresets').replaceChildren(...(CMD_PRESETS[os] || []).map(([label, cmd, danger]) =>
      chip(label, () => {
        f.cmd.value = cmd;
        if (!f.label.value) f.label.value = nameOf(label);
        if (!f.icon.value) f.icon.value = iconOf(label);
        if (danger) f.confirm.checked = true;
        sync();
      })));
  }

  function fillPages(selected) {
    const deck = api.getDeck();
    const opts = [new Option('⬅️ Geri (önceki sayfa)', 'back'), new Option('🏠 Ana sayfa', 'home')];
    for (const p of deck.pages) if (p.id !== cur.pageId) opts.push(new Option('📁 ' + p.name, p.id));
    f.page.replaceChildren(...opts);
    f.page.value = selected || (deck.pages.find((p) => p.id !== cur.pageId)?.id ?? 'back');
  }

  function readForm() {
    const d = cur.draft;
    d.label = f.label.value.trim();
    d.icon = f.icon.value.trim();
    d.confirm = f.confirm.checked;
    const type = f.type.value;
    const a = { type };
    if (type === 'hotkey') a.keys = f.keys.value.trim();
    if (type === 'media') a.key = f.key.value;
    if (type === 'text') { a.text = f.text.value; a.enter = f.enter.checked; }
    if (type === 'open') { a.target = f.target.value.trim(); a.args = f.args.value.trim(); }
    if (type === 'command') a.cmd = f.cmd.value.trim();
    if (type === 'page') a.page = f.page.value;
    if (type === 'macro') a.script = f.script.value;
    d.action = a;
  }

  function sync() {
    readForm();
    api.paintKey(preview, cur.draft);
    for (const box of form.querySelectorAll('.fields')) box.hidden = box.dataset.type !== f.type.value;
    for (const b of colorRow.querySelectorAll('button')) b.classList.toggle('sel', b.dataset.c === cur.draft.color);
    for (const b of emojiGrid.children) b.classList.toggle('sel', b.textContent === cur.draft.icon);
    colorInput.value = /^#[0-9a-f]{6}$/i.test(cur.draft.color) ? cur.draft.color : '#2d333b';
    errBox.textContent = '';
  }

  function open(pageId, index) {
    stopRecording();
    const deck = api.getDeck();
    const page = deck.pages.find((p) => p.id === pageId);
    if (!page) return;
    const existing = page.buttons[index];
    const draft = existing ? structuredClone(existing)
      : { id: newId(), label: '', icon: '', color: '#2d333b', action: { type: 'hotkey', keys: '' } };
    cur = { pageId, index, draft, isNew: !existing };
    buildPresets();
    document.getElementById('edTitle').textContent = existing ? 'Butonu düzenle' : 'Yeni buton';
    const a = draft.action;
    f.label.value = draft.label || '';
    f.icon.value = draft.icon || '';
    f.confirm.checked = !!draft.confirm;
    f.type.value = a.type || 'none';
    f.keys.value = a.keys || '';
    f.key.value = a.key || 'playpause';
    f.text.value = a.text || '';
    f.enter.checked = !!a.enter;
    f.target.value = a.target || '';
    f.args.value = a.args || '';
    f.cmd.value = a.cmd || '';
    f.script.value = a.script || '';
    fillPages(a.page);
    document.getElementById('deleteBtn').hidden = !existing;
    document.getElementById('moveLeft').disabled = index === 0;
    document.getElementById('settings').hidden = true;
    panel.hidden = false;
    sync();
    api.onPanel();
    api.render();
    if (!existing) setTimeout(() => f.label.focus(), 60);
  }

  function close() {
    stopRecording();
    if (panel.hidden) return;
    panel.hidden = true;
    cur = null;
    api.onPanel();
    api.render();
  }

  // Writes the draft into a copy of the deck at index and saves it.
  async function commit(index) {
    readForm();
    const deck = structuredClone(api.getDeck());
    const page = deck.pages.find((p) => p.id === cur.pageId);
    if (!page) throw new Error('Sayfa artık yok');
    const from = page.buttons.findIndex((b) => b && b.id === cur.draft.id);
    if (from >= 0) page.buttons[from] = null;
    while (page.buttons.length <= index) page.buttons.push(null);
    const displaced = page.buttons[index];
    page.buttons[index] = cur.draft;
    if (displaced && from >= 0) page.buttons[from] = displaced;
    else if (displaced) page.buttons.splice(index + 1, 0, displaced);
    await api.saveDeck(deck);
    cur.index = index;
    cur.isNew = false;
  }

  form.addEventListener('input', () => cur && sync());
  form.addEventListener('change', () => cur && sync());
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    readForm();
    const a = cur.draft.action;
    if (!cur.draft.icon && !cur.draft.label) { errBox.textContent = 'Bir etiket ya da simge seç.'; return; }
    if (a.type === 'hotkey' && !a.keys) { errBox.textContent = 'Basılacak tuşları yaz ya da kaydet.'; return; }
    if (a.type === 'open' && (!a.target || a.target === 'https://')) { errBox.textContent = 'Neyin açılacağını yaz.'; return; }
    try {
      await commit(cur.index);
      api.toast('Kaydedildi');
      close();
    } catch (err) { errBox.textContent = err.message; }
  });

  document.getElementById('testBtn').addEventListener('click', async () => {
    readForm();
    const a = cur.draft.action;
    if (a.type === 'page') { api.toast('Sayfa butonları telefonda sayfa değiştirir'); return; }
    try {
      const r = await api.request({ t: 'test', action: a }, 120000);
      api.toast(r.msg || 'Çalıştı ✓');
    } catch (err) { api.toast(err.message, true); }
  });

  document.getElementById('deleteBtn').addEventListener('click', async () => {
    if (!confirm('Bu buton silinsin mi?')) return;
    const deck = structuredClone(api.getDeck());
    const page = deck.pages.find((p) => p.id === cur.pageId);
    const i = page ? page.buttons.findIndex((b) => b && b.id === cur.draft.id) : -1;
    if (i < 0) { close(); return; }
    page.buttons[i] = null;
    try { await api.saveDeck(deck); close(); } catch (err) { errBox.textContent = err.message; }
  });

  async function move(delta) {
    const to = cur.index + delta;
    if (to < 0) return;
    try {
      await commit(to);
      document.getElementById('moveLeft').disabled = to === 0;
      document.getElementById('deleteBtn').hidden = false;
      api.render();
    } catch (err) { errBox.textContent = err.message; }
  }
  document.getElementById('moveLeft').addEventListener('click', () => move(-1));
  document.getElementById('moveRight').addEventListener('click', () => move(1));

  // Hotkey recorder: press the combination on the computer's keyboard.
  function stopRecording() {
    if (!recording) return;
    removeEventListener('keydown', recording.down, true);
    removeEventListener('keyup', recording.up, true);
    clearTimeout(recording.timer);
    recording = null;
    recordBtn.textContent = '⏺ Kaydet';
    recordBtn.classList.remove('rec');
  }
  recordBtn.addEventListener('click', () => {
    if (recording) { stopRecording(); return; }
    const held = new Set();
    const finish = (combo) => { stopRecording(); f.keys.value = combo; sync(); };
    const down = (e) => {
      e.preventDefault();
      e.stopPropagation();
      const mod = MOD_CODES[e.code];
      if (mod) { held.add(mod); return; }
      const k = codeToKey(e.code);
      if (!k) return;
      if (e.ctrlKey) held.add('ctrl');
      if (e.shiftKey) held.add('shift');
      if (e.altKey) held.add('alt');
      if (e.metaKey) held.add('win');
      finish([...MOD_ORDER.filter((m) => held.has(m)), k].join('+'));
    };
    const up = (e) => {
      if (MOD_CODES[e.code] && held.size) finish(MOD_ORDER.filter((m) => held.has(m)).join('+'));
    };
    recording = { down, up, timer: setTimeout(stopRecording, 10000) };
    addEventListener('keydown', down, true);
    addEventListener('keyup', up, true);
    recordBtn.textContent = 'Tuşlara bas…';
    recordBtn.classList.add('rec');
  });

  return {
    open,
    close,
    isOpen: (pageId, index) => !!cur && cur.pageId === pageId && cur.index === index,
    recording: () => !!recording,
    deckChanged() {
      if (!cur) return;
      const page = api.getDeck().pages.find((p) => p.id === cur.pageId);
      if (!page) close();
    },
  };
}
