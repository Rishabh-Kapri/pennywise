// The opening film, as a function of time: render(t) draws the frame at t seconds.
// Screens are DOM snapshots of the real app (screens/), so text stays sharp at any zoom.
const $ = (q, el = document) => el.querySelector(q);
const TALL = new URLSearchParams(location.search).get('f') === 'tall';
const [W, H] = TALL ? [1080, 1350] : [1920, 1200];
const FRAME = TALL ? { x: 40, y: 262, w: 1000, h: 1048 } : { x: 160, y: 176, w: 1600, h: 1000 };
const [VW, VH] = TALL ? [900, 943] : [1440, 900]; // the app's viewport when it was captured
const DURATION = 39;

const clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v));
const p = (t, a, b) => clamp((t - a) / (b - a));
const io = (x) => (x < 0.5 ? 4 * x ** 3 : 1 - (-2 * x + 2) ** 3 / 2);
const out = (x) => 1 - (1 - x) ** 4;
const inn = (x) => x ** 2.4;
const mix = (a, b, x) => a + (b - a) * x;

document.documentElement.style.setProperty('--vw', VW + 'px');
document.documentElement.style.setProperty('--vh', VH + 'px');
const stage = $('#stage'), frame = $('#frame'), cam = $('#cam'), mail = $('#mail'), caption = $('#caption'), glow = $('#glow');
Object.assign(stage.style, { width: W + 'px', height: H + 'px' });
Object.assign(frame.style, { left: FRAME.x + 'px', top: FRAME.y + 'px', width: FRAME.w + 'px', height: FRAME.h + 'px' });
Object.assign(caption.style, TALL
  ? { left: '40px', right: '40px', top: '62px', fontSize: '68px' }
  : { left: 0, right: 0, top: '60px', fontSize: '60px' });

// --- The icon as a place: emails fall into the water and become its reflection lines.
const K = TALL ? 1.75 : 1.9, HZ = H * 0.5;
const LINES = [[192, 18], [136, 44], [80, 70], [32, 96]];
$('#world').innerHTML = `<svg viewBox="0 0 ${W} ${H}">
  <defs><clipPath id="air"><rect x="0" y="${-H}" width="${W}" height="${HZ + H}"/></clipPath><linearGradient id="deep" x2="0" y2="1"><stop offset=".72" stop-color="#0d1a26"/><stop offset="1" stop-color="#0d1a26" stop-opacity="0"/></linearGradient></defs>
  <rect y="${-H}" width="${W}" height="${H + HZ + 1}" fill="#3176aa"/><rect y="${HZ}" width="${W}" height="${H - HZ + H * 0.3}" fill="url(#deep)"/>
  <g clip-path="url(#air)"><circle id="sun" cx="${W / 2}" cy="${HZ}" r="${112 * K}" fill="#fff"/>
  ${LINES.map((_, i) => `<g class="env" id="env${i}"><rect x="-57" y="-80" width="114" height="80" rx="15" fill="#fff"/><path d="M-40 -59L0 -30L40 -59" fill="none" stroke="#3176aa" stroke-width="9.5" stroke-linecap="round" stroke-linejoin="round"/></g>`).join('')}</g>
  ${LINES.map(([w, y], i) => `<rect class="ln" id="ln${i}" x="${W / 2 - (w * K) / 2}" y="${HZ + y * K}" width="${w * K}" height="${12 * K}" rx="${6 * K}" fill="#add2eb"/>`).join('')}
  <text id="word" x="${W / 2}" y="${HZ + 330}" text-anchor="middle" fill="#fff" font-size="${TALL ? 104 : 100}" font-weight="700" letter-spacing="-4">Pennywise</text></svg>`;

function world(t) {
  const down = io(p(t, 3.0, 4.4)) - io(p(t, 34.1, 35.5));
  $('#world').style.transform = `translateY(${-down * H * 1.3}px)`;
  $('#world').style.visibility = down >= 1 ? 'hidden' : 'visible';
  const set = io(p(t, 37.4, 38.6));
  const rise = t < 20 ? out(p(t, 1.3, 2.3)) : 1 - set;
  $('#sun').setAttribute('cy', HZ + (1 - rise) * 122 * K);
  LINES.forEach((_, i) => {
    const at = 0.12 + i * 0.27, fall = p(t, at, at + 0.55);
    const env = $('#env' + i), land = p(t, at + 0.55, at + 0.68);
    env.setAttribute('transform', `translate(${W / 2} ${mix(-20, HZ, inn(fall)) + land * 30}) scale(1 ${1 - land * 0.8})`);
    env.style.opacity = fall > 0 && land < 1 ? 1 : 0;
    const open = t < 20 ? out(p(t, at + 0.55, at + 1.05)) : 1 - io(p(t, 37.4 + (3 - i) * 0.12, 38.1 + (3 - i) * 0.12));
    const ln = $('#ln' + i), [w] = LINES[i];
    ln.setAttribute('width', w * K * open); ln.setAttribute('x', W / 2 - (w * K * open) / 2); ln.style.opacity = open > 0.02 ? 1 : 0;
  });
  const word = t < 20 ? out(p(t, 1.75, 2.45)) : 1 - p(t, 37.3, 37.9);
  $('#word').style.opacity = word;
  $('#word').style.transform = `translateY(${t < 20 ? (1 - word) * 26 : 0}px)`;
}

// --- The app window and its camera. Points are in app pixels ; z is over "fills the frame".
const CUT = { txn1: 9.9, dash: 12.2, penny0: 13.5, penny1: 14.6, penny2: 16.5, penny3: 17.2, penny4: 18.1, penny5: 19.0, penny6: 19.2, owed0: 23.3, owed1: 26.25, plan: 28.9 };
const SCREENS = ['txn0', ...Object.keys(CUT)];
const FADE = { dash: 0.34, owed0: 0.34, plan: 0.34 }; // going to another page; anything else changes in place
// [time, x, y, z]: hold until the next key differs. Set in load(), once the targets are measured.
let CAMERA, AT;
const shots = () => {
  const mid = [VW / 2, VH / 2, 1], { panel, card, alert } = AT, px = panel.x + panel.w / 2;
  const table = TALL ? [440, 340, 1.12] : [720, 420, 1.07], ask = TALL ? 1.7 : 1.62;
  const refund = TALL ? [card.x + card.w / 2 - 20, 380, 1.35] : [card.x + card.w / 2, 390, 1.36];
  const short = TALL ? [450, 400, 1.12] : [alert.x + alert.w / 2, 420, 1.15];
  return [[0, mid], [9.5, mid], [10.7, table], [11.9, table], [12.5, mid], [13.6, mid], [14.7, [px, VH - 280, ask]], [16.5, [px, VH - 280, ask]],
    [17.4, [px, panel.y + 270, ask]], [22.8, [px, panel.y + 270, ask]], [23.4, mid], [24.0, mid], [25.1, refund], [28.5, refund], [29.1, mid], [31.2, mid], [32.3, short], [40, short]]
    .map(([t, k]) => [t, ...k]);
};
const base = Math.max(FRAME.w / VW, FRAME.h / VH);
function camera(t) {
  let i = CAMERA.findIndex((k) => k[0] > t);
  if (i < 1) i = CAMERA.length - 1;
  const [a, b] = [CAMERA[i - 1], CAMERA[i]], x = io(p(t, a[0], b[0]));
  const s = base * mix(a[3], b[3], x);
  const cx = clamp(mix(a[1], b[1], x), FRAME.w / 2 / s, VW - FRAME.w / 2 / s);
  const cy = clamp(mix(a[2], b[2], x), FRAME.h / 2 / s, VH - FRAME.h / 2 / s);
  return { s, x: FRAME.w / 2 - cx * s, y: FRAME.h / 2 - cy * s };
}

const doc = {};
let words = [];
async function load() {
  await Promise.all(SCREENS.map((n, i) => new Promise((ok) => {
    const f = document.createElement('iframe');
    f.id = n; f.style.zIndex = i; f.src = `${'screens'}/${TALL ? 'phone' : 'dark'}-${n}.html`;
    f.onload = () => {
      const d = (doc[n] = f.contentDocument);
      d.querySelectorAll('[data-st]').forEach((e) => { e.scrollTop = +e.dataset.st; });
      d.querySelectorAll('select[data-val]').forEach((e) => { e.value = e.dataset.val; });
      // The app's shimmer is an animation, which a snapshot stops; without it this text is transparent.
      d.head.append(Object.assign(d.createElement('style'), { textContent: '[class*=_toolPartPending_] *{background:none!important;color:#f6f6f6!important;-webkit-text-fill-color:currentColor!important}' }));
      const status = $('[class*=_runStatus_] span', d);
      if (status && /^Using /.test(status.textContent)) status.textContent = 'Working';
      if (status && /penny[01]/.test(n)) status.textContent = '\u00a0';
      ok();
    };
    cam.append(f);
  })));
  glow.style.zIndex = 99;
  document.fonts.add(await new FontFace('GT Walsheim Pro', 'url(font400.woff2)', { weight: '400' }).load());
  document.fonts.add(await new FontFace('GT Walsheim Pro', 'url(font700.woff2)', { weight: '700' }).load());
  // Penny's answer appears word by word, as it streams.
  const d = doc.penny6, walk = d.createTreeWalker($('[class*=_markdownMessage_]', d), 4), nodes = [];
  while (walk.nextNode()) nodes.push(walk.currentNode);
  nodes.forEach((n) => {
    if (!n.data.trim()) return;
    const parts = n.data.split(/(?<=\s)/).map((w) => Object.assign(d.createElement('span'), { textContent: w }));
    n.replaceWith(...parts); words.push(...parts);
  });
  // The refund is confirmed later in the film, so it has no category yet here.
  const cat = (r) => $('[class*=_txnRow_]', r).children[4];
  const refund = (d) => [...d.querySelectorAll('[class*=_virtualList_] > div')].find((r) => r.textContent.includes('Northwind') && r.textContent.includes('+₹2,499'));
  if (refund(doc.txn1) && refund(doc.txn0)) cat(refund(doc.txn1)).innerHTML = cat(refund(doc.txn0)).innerHTML;
  if (TALL) ['txn0', 'txn1'].forEach((n) => { // the narrow table clips names that have room to show
    doc[n].head.append(Object.assign(doc[n].createElement('style'), { textContent: '[class*=_txnRow_] > div:nth-child(4) *{font-size:14px!important;overflow:visible!important;text-overflow:clip!important}[class*=_txnRow_] > div:nth-child(4),[class*=_txnRow_] > div:nth-child(5),[class*=_txnRow_] > div:nth-child(5) *{overflow:visible!important;max-width:none!important;white-space:nowrap}' }));
  });
  const box = (n, q, text) => {
    const r = [...doc[n].querySelectorAll(q)].find((e) => !text || e.textContent.includes(text)).getBoundingClientRect();
    return { x: r.x, y: r.y, w: r.width, h: r.height };
  };
  AT = {
    row: box('txn1', '[class*=_txnWrapper_]', 'Corner Bistro'), launcher: box('dash', '[class*=_launcher_]'), panel: box('penny6', '[class*=_agentPanel_]'),
    button: box('owed0', 'button', 'This is it'), card: box('owed1', 'section[aria-label^=Northwind]'), alert: box('plan', '[class*=_alert_]'),
  };
  CAMERA = shots();
  const at = (b, dx = 0.62, dy = 0.6) => [b.x + b.w * dx, b.y + b.h * dy];
  const [l, k] = [at(AT.launcher), at(AT.button)];
  CURSOR = [
    { show: [12.6, 14.2], path: [[12.6, l[0] - 330, l[1] - 230], [13.3, ...l]], click: 13.4 },
    { show: [24.9, 27.2], path: [[24.9, k[0] + 240, k[1] + 110], [25.8, ...k]], click: 26.1 },
  ];
  chart = [...doc.plan.querySelectorAll('.recharts-area')][0];
}
let chart, CURSOR;

const STEPS = [['Check', 'It’s a payment', 6.2], ['Extract', '₹842 to Corner Bistro', 7.2], ['Verify', 'Matches the email', 7.8], ['Look up', 'Dining Out, like last time', 8.4], ['Create', 'Added to Everyday Bank', 9.0]];
$('#mail ul').innerHTML = STEPS.map(([n, r]) => `<li><svg width="26" height="26" viewBox="0 0 26 26"><circle cx="13" cy="13" r="11" fill="none" stroke="#ffffff30" stroke-width="2"/><circle class="arc" cx="13" cy="13" r="11" fill="none" stroke="#add2eb" stroke-width="2.4" stroke-dasharray="20 60"/><g class="done"><circle cx="13" cy="13" r="12" fill="#34c98e"/><path d="m8 13.4 3.4 3.4L18.2 10" fill="none" stroke="#0d1a26" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></g></svg><b>${n}</b><em>${r}</em></li>`).join('');

function email(t, c) {
  const inp = out(p(t, 5.2, 6.0)), gone = io(p(t, 9.5, 10.15));
  const home = TALL ? { x: W / 2 - 310, y: 640 } : { x: 1190, y: 420 };
  const to = { x: FRAME.x + c.x + 0.45 * VW * c.s - 310, y: FRAME.y + c.y + (AT.row.y + 30) * c.s - 270 };
  mail.style.opacity = inp * (1 - p(t, 9.8, 10.15));
  mail.style.visibility = t > 5.1 && t < 10.3 ? 'visible' : 'hidden';
  mail.style.transform = `translate(${mix(home.x, to.x, gone) + (TALL ? 0 : (1 - inp) * 160)}px,${mix(home.y, to.y, gone) + (TALL ? (1 - inp) * 200 : 0)}px) scale(${mix(1, 0.35, gone)}, ${mix(1, 0.12, gone)})`;
  mail.querySelectorAll('mark').forEach((m, i) => { m.style.backgroundSize = `${io(p(t, 6.4 + i * 0.22, 6.8 + i * 0.22)) * 100}% 100%`; });
  mail.querySelectorAll('li').forEach((li, i) => {
    const at = STEPS[i][2], start = i ? STEPS[i - 1][2] : 5.8, ok = out(p(t, at, at + 0.3));
    $('.arc', li).style.cssText = `transform-origin:13px 13px;transform:rotate(${t * 420}deg);opacity:${t > start && t < at ? 1 : 0}`;
    $('.done', li).style.cssText = `transform-origin:13px 13px;transform:scale(${ok});opacity:${ok > 0 ? 1 : 0}`;
    $('em', li).style.cssText = `opacity:${ok};transform:translateX(${(1 - ok) * 14}px)`;
    $('b', li).style.color = t > start ? '#f6f6f6' : '#7f8a93';
  });
}

const CAPTIONS = [
  [4.5, 11.9, 'A bank email lands.', 'Cipher files it.'],
  [12.4, 23.0, 'Ask Penny.', 'It checks, then answers.'],
  [23.5, 28.6, 'Waiting on a refund?', 'It’s followed until it arrives.'],
  [29.1, 34.0, 'Running short on the 30th?', 'You’ll know by the 23rd.'],
];
let shown;
function captions(t) {
  const c = CAPTIONS.find(([a, b]) => t >= a && t <= b);
  caption.style.visibility = c ? 'visible' : 'hidden';
  if (!c) return;
  if (shown !== c) {
    shown = c;
    const set = (s, cls) => s.split(' ').map((w) => `<span class="${cls}">${w} </span>`).join('');
    caption.innerHTML = set(c[2], 'a') + (TALL ? '<br>' : '') + set(c[3], 'b');
  }
  let at = c[0];
  [...caption.querySelectorAll('span')].forEach((s, i, all) => {
    if (i && s.className !== all[i - 1].className) at += 0.45;
    const x = out(p(t, at + i * 0.05, at + i * 0.05 + 0.55)), gone = p(t, c[1] - 0.35, c[1]);
    s.style.opacity = x * (1 - gone);
    s.style.transform = `translateY(${(1 - x) * 22}px)`;
  });
}

// Cursor stops in app pixels: [time it arrives, x, y]; it shows between the given times.
function pointer(t, c) {
  const k = CURSOR.find((k) => t >= k.show[0] && t <= k.show[1]);
  const cur = $('#cursor'), ring = $('#ring');
  cur.style.opacity = ring.style.opacity = 0;
  if (!k) return;
  const [a, b] = k.path, x = io(p(t, a[0], b[0]));
  const X = FRAME.x + c.x + mix(a[1], b[1], x) * c.s, Y = FRAME.y + c.y + mix(a[2], b[2], x) * c.s;
  const press = 1 - 0.16 * Math.sin(Math.PI * p(t, k.click - 0.1, k.click + 0.15));
  cur.style.opacity = p(t, k.show[0], k.show[0] + 0.25) * (1 - p(t, k.show[1] - 0.3, k.show[1]));
  cur.style.transform = `translate(${X - 8}px,${Y - 4}px) scale(${press})`;
  const r = p(t, k.click, k.click + 0.5);
  ring.style.opacity = r > 0 && r < 1 ? 1 - r : 0;
  ring.style.transform = `translate(${X}px,${Y}px) scale(${mix(0.2, 1.2, out(r))})`;
}

const QUESTION = 'Can I afford a weekend trip this month?';
function screens(t) {
  let top = 0;
  SCREENS.forEach((n, i) => { if (i && t >= CUT[n]) top = i; });
  SCREENS.forEach((n, i) => {
    const f = document.getElementById(n), fade = FADE[SCREENS[top]] || 0, x = fade ? p(t, CUT[SCREENS[top]], CUT[SCREENS[top]] + fade) : 1;
    // One screen leaves before the next arrives, so their text barely overlaps.
    const seen = i === top ? (fade ? p(x, 0.4, 1) : 1) : i === top - 1 ? 1 - p(x, 0, 0.5) : 0;
    f.style.visibility = seen > 0 ? 'visible' : 'hidden';
    f.style.opacity = seen;
  });
  const on = SCREENS[top];
  if (on === 'txn1') {
    const x = io(p(t, 9.9, 10.5));
    doc.txn1.querySelectorAll('[class*=_virtualList_] > div').forEach((r) => {
      const y = (r.dataset.y ??= /translateY\((-?[\d.]+)px\)/.exec(r.style.transform)?.[1] ?? 0);
      const isNew = +y === 64;
      r.style.transform = `translateY(${+y - (+y > 64 ? (1 - x) * 60 : 0)}px)`;
      if (isNew) r.style.opacity = p(t, 10.05, 10.4);
    });
  }
  if (on === 'penny0') $('[class*=_agentPanel_]', doc.penny0).style.cssText = `transform:translateX(${(1 - out(p(t, 13.5, 14.0))) * 80}px);opacity:${p(t, 13.5, 13.7)}`;
  if (on === 'penny1') $('textarea', doc.penny1).value = QUESTION.slice(0, Math.round(p(t, 14.7, 16.2) * QUESTION.length));
  if (on === 'penny2') { const s = $('[class*=_loadingSpinner_]', doc.penny2); if (s) s.style.transform = `rotate(${t * 450}deg)`; }
  if (on === 'penny6') {
    const n = p(t, 19.3, 21.4) * words.length;
    words.forEach((w, i) => { w.style.display = i < n ? '' : 'none'; w.style.opacity = clamp(n - i, 0, 3) / 3; });
    doc.penny6.querySelectorAll('[class*=_markdownMessage_] p').forEach((e) => { e.style.display = [...e.querySelectorAll('span')].some((s) => s.style.display !== 'none') ? '' : 'none'; });
    const log = $('[class*=_messages_]', doc.penny6); log.scrollTop = log.scrollHeight;
    const copy = $('[class*=_copyMessageButton_]', doc.penny6); copy.style.visibility = t > 21.6 ? '' : 'hidden';
    $('[class*=_runStatus_] span', doc.penny6).textContent = t > 21.6 ? 'Finished' : 'Writing answer';
  }
  if (on === 'plan' && chart) chart.style.clipPath = `inset(-20px ${(1 - io(p(t, 29.3, 31.1))) * 100}% -20px 0)`;
  // What just changed, or matters, gets a soft outline.
  const [box, a, b] = t < 13 ? [AT.row, 10.4, 11.9] : t < 28.4 ? [AT.card, 26.6, 28.4] : [AT.alert, 32.0, 40];
  Object.assign(glow.style, { left: box.x + 'px', top: box.y + 'px', width: box.w + 'px', height: box.h + 'px', opacity: Math.min(p(t, a, a + 0.35), 1 - p(t, b - 0.4, b)) });
}

window.render = (t) => {
  world(t);
  const up = out(p(t, 3.5, 5.0)), sink = inn(p(t, 34.0, 35.1));
  const y = (1 - up) * H * 1.05 + sink * H * 1.05;
  frame.style.visibility = t > 3.4 && t < 35.2 ? 'visible' : 'hidden';
  frame.style.transform = y > 0.05 ? `perspective(2600px) translateY(${y}px) rotateX(${(1 - up) * 16 + sink * 10}deg)` : 'none';
  const c = camera(t);
  cam.style.transform = `translate(${c.x}px,${c.y}px) scale(${c.s})`;
  screens(t); email(t, c); captions(t); pointer(t, c);
};
window.ready = load().then(() => { window.render(0); return { W, H, DURATION }; });
if (new URLSearchParams(location.search).has('play')) window.ready.then(() => { const s = performance.now(); const f = () => { window.render(((performance.now() - s) / 1000) % DURATION); requestAnimationFrame(f); }; f(); });
