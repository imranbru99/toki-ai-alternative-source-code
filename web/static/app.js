(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  document.addEventListener('submit', e => { const b = e.submitter; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) e.preventDefault(); });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-copy]').forEach(b => b.onclick = async e => {
    e.preventDefault();
    try { await navigator.clipboard.writeText(b.dataset.copy); } catch { const t = document.createElement('textarea'); t.value = b.dataset.copy; document.body.append(t); t.select(); document.execCommand('copy'); t.remove(); }
    const w = b.textContent; b.textContent = 'Copied'; setTimeout(() => b.textContent = w, 1500);
  });
  // strangers see times in their own time zone
  const zone = $('select[data-zone=""]');
  if (zone) { const z = Intl.DateTimeFormat().resolvedOptions().timeZone; if (z && z !== zone.value) { const u = new URL(location); u.searchParams.set('zone', z); location.replace(u); } }
  const lines = $('#lines'), text = $('#text');
  if (lines) { if ($('.me')) scrollTo(0, document.body.scrollHeight); if (matchMedia('(hover:hover)').matches) text.focus({ preventScroll: true }); }
  // another tab, a guest or the bot changed the calendar
  let leaving = false, busy = false;
  document.addEventListener('submit', e => { if (!e.defaultPrevented) leaving = true; }); addEventListener('pagehide', () => leaving = true); addEventListener('pageshow', () => leaving = false);
  const grid = $('#grid');
  if (window.live && (lines || grid || $('.mon'))) live.addEventListener('calendar', () => setTimeout(() => {
    if (leaving) return;
    if (!busy && !(text && text.value)) return location.reload();
    if ($('.fresh')) return;
    const t = document.createElement('a'); t.className = 'toast fresh'; t.href = location.pathname + location.search; t.textContent = 'Your calendar has changed. Show it'; document.body.append(t);
  }, 400));
  if (!grid) return;

  const two = n => String(n).padStart(2, '0'), clock = m => two(Math.floor(m / 60)) + ':' + two(m % 60), snap = m => Math.round(m / 15) * 15, cols = $$('.gc', grid), form = $('#drag'), say = $('#say');
  const key = 'top:' + grid.dataset.n, first = Math.min(...$$('.ev', grid).map(e => parseFloat(e.style.top)), 33);
  grid.scrollTop = sessionStorage[key] ?? Math.max(0, first / 100 * 1200 - 40);
  grid.addEventListener('scroll', () => sessionStorage[key] = grid.scrollTop, { passive: true });
  const minute = (col, y) => { const r = col.getBoundingClientRect(); return (y - r.top) / r.height * 1440; };
  const under = x => cols.findIndex(c => { const r = c.getBoundingClientRect(); return x >= r.left && x < r.right; });
  const read = ev => { const [d, t] = ev.dataset.start.split('T'), [h, m] = t.split(':'); return { col: cols.findIndex(c => c.dataset.date === d), at: h * 60 + +m, len: +ev.dataset.minutes }; };
  const show = (ev, n) => {
    if (ev.parentNode !== cols[n.col]) { const f = document.activeElement === ev; cols[n.col].append(ev); if (f) ev.focus(); }
    ev.classList.add('move'); ev.style.left = '0'; ev.style.width = '100%'; ev.style.top = n.at / 14.4 + '%'; ev.style.height = Math.max(24, Math.min(n.len, 1440 - n.at)) / 14.4 + '%';
    $('.t', ev).textContent = clock(n.at) + '–' + clock((n.at + n.len) % 1440);
  };
  const keep = ev => ({ parent: ev.parentNode, next: ev.nextSibling, style: ev.getAttribute('style'), t: $('.t', ev).textContent });
  const back = (ev, k) => { k.parent.insertBefore(ev, k.next); ev.setAttribute('style', k.style); $('.t', ev).textContent = k.t; ev.classList.remove('move'); busy = false; };
  const send = (ev, n) => {
    form.elements.id.value = ev.dataset.id; form.elements.at.value = ev.dataset.key; form.elements.to.value = cols[n.col].dataset.date + 'T' + clock(n.at); form.elements.minutes.value = n.len; leaving = true; form.submit();
  };
  const same = (a, b) => a.col === b.col && a.at === b.at && a.len === b.len;

  let drag = null, quiet = false;
  const begin = () => { drag.on = true; busy = true; drag.old = keep(drag.ev); if (drag.touch && navigator.vibrate) navigator.vibrate(15); show(drag.ev, drag.now); };
  const end = ok => {
    const d = drag; drag = null; if (!d) return; clearTimeout(d.timer);
    if (d.make) { d.box?.remove(); if (ok && d.box) { leaving = true; location.href = '/app/entries/add?at=' + cols[d.col].dataset.date + 'T' + clock(d.a) + '&minutes=' + (d.b - d.a); } return; }
    if (!d.on) return;
    quiet = true; setTimeout(() => quiet = false, 50);
    if (ok && !same(d.from, d.now)) send(d.ev, d.now); else back(d.ev, d.old);
  };
  grid.addEventListener('pointerdown', e => {
    if (e.button || drag) return;
    const ev = e.target.closest('.ev'), touch = e.pointerType === 'touch';
    if (ev) {
      if (ev.classList.contains('fixed') || pend) return;
      const from = read(ev); if (from.col < 0) return;
      drag = { ev, touch, from, now: { ...from }, x: e.clientX, y: e.clientY, size: e.target.classList.contains('rz'), grip: minute(cols[from.col], e.clientY) - from.at, id: e.pointerId };
      if (touch) drag.timer = setTimeout(begin, 380);
    } else if (!touch && e.target.closest('.gc')) {
      const col = cols.indexOf(e.target.closest('.gc')); drag = { make: true, col, y: e.clientY, start: Math.floor(minute(cols[col], e.clientY) / 15) * 15, id: e.pointerId }; e.preventDefault();
    }
  });
  addEventListener('pointermove', e => {
    const d = drag; if (!d || e.pointerId !== d.id) return;
    if (d.make) {
      if (!d.box && Math.abs(e.clientY - d.y) < 6) return;
      if (!d.box) { d.box = document.createElement('div'); d.box.className = 'ghost1'; cols[d.col].append(d.box); }
      const m = Math.max(0, Math.min(1440, snap(minute(cols[d.col], e.clientY)))); d.a = Math.min(d.start, m); d.b = Math.max(d.start + 15, m);
      d.box.style.top = d.a / 14.4 + '%'; d.box.style.height = (d.b - d.a) / 14.4 + '%'; d.box.textContent = clock(d.a) + '–' + clock(d.b % 1440); return;
    }
    if (!d.on) { if (Math.hypot(e.clientX - d.x, e.clientY - d.y) < 5) return; if (d.touch) { clearTimeout(d.timer); drag = null; return; } begin(); }
    const m = minute(cols[d.now.col], e.clientY);
    if (d.size) d.now.len = Math.max(15, Math.min(1440 - d.from.at, snap(m) - d.from.at)); else { const c = under(e.clientX); if (c >= 0) d.now.col = c; d.now.at = Math.max(0, Math.min(1425, snap(m - d.grip))); }
    const r = grid.getBoundingClientRect(); if (e.clientY > r.bottom - 30) grid.scrollTop += 14; if (e.clientY < r.top + 80) grid.scrollTop -= 14;
    show(d.ev, d.now);
  });
  addEventListener('pointerup', e => { if (drag && e.pointerId === drag.id) end(true); }); addEventListener('pointercancel', e => { if (drag && e.pointerId === drag.id) end(false); });
  grid.addEventListener('touchmove', e => { if (drag && drag.on) e.preventDefault(); }, { passive: false });
  grid.addEventListener('contextmenu', e => { if (drag && drag.touch) e.preventDefault(); });
  grid.addEventListener('dragstart', e => e.preventDefault());
  grid.addEventListener('click', e => { if (quiet) { e.preventDefault(); e.stopPropagation(); } }, true);

  let pend = null;
  const stop = () => { if (!pend) return; const p = pend; pend = null; const f = document.activeElement === p.ev; back(p.ev, p.old); if (f) p.ev.focus(); say.textContent = 'Back to the old time.'; };
  grid.addEventListener('keydown', e => {
    const ev = e.target.closest('.ev'); if (e.key === 'Escape' && drag) return end(false); if (!ev) return;
    if (e.key === 'Escape') return stop();
    if (e.key === 'Enter' && pend) { e.preventDefault(); return same(pend.from, pend.now) ? stop() : send(ev, pend.now); }
    const step = { ArrowUp: [0, -15], ArrowDown: [0, 15], ArrowLeft: [-1, 0], ArrowRight: [1, 0] }[e.key];
    if (!step || e.ctrlKey || e.metaKey || e.altKey || ev.classList.contains('fixed')) return;
    e.preventDefault();
    if (!pend) { const from = read(ev); if (from.col < 0) return; pend = { ev, from, now: { ...from }, old: keep(ev) }; busy = true; }
    const n = pend.now;
    if (e.shiftKey) n.len = Math.max(15, Math.min(Math.max(1440 - n.at, n.len), n.len + step[1])); else { n.col = Math.max(0, Math.min(cols.length - 1, n.col + step[0])); n.at = Math.max(0, Math.min(1425, n.at + step[1])); }
    moving = true; show(ev, n); moving = false; ev.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    say.textContent = cols[n.col].dataset.date + ', ' + clock(n.at) + ' to ' + clock((n.at + n.len) % 1440) + '. Enter to continue, Escape to go back.';
  });
  let moving = false;
  grid.addEventListener('focusout', () => { if (pend && !moving) setTimeout(() => { if (pend && document.activeElement !== pend.ev && !leaving) stop(); }); });
})();
