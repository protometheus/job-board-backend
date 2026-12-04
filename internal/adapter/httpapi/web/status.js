'use strict';

// Status page for the Job Boards API. Polls /api/status (same origin) and
// shows signs of life: a heartbeat on every successful check, a live uptime
// counter, response time, and each board's latest fetch.
// All rendering uses textContent / createElement; nothing is parsed as HTML.

(() => {
  const POLL_MS = 10_000;
  const $ = (id) => document.getElementById(id);
  const heartbeat = $('heartbeat');
  const pill = $('status-pill');
  const summary = $('status-summary');
  const details = $('details');

  const STATES = {
    ok: ['OK', 'All systems working'],
    degraded: ['Degraded', 'Working, but some job boards are failing'],
    down: ['Down', 'Database unavailable: searches may fail'],
    unreachable: ['Down', 'Service not reachable'],
  };

  let last = null; // { status, receivedAt }
  let timer = null;

  function el(tag, props = {}, children = []) {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(props)) {
      if (key === 'text') node.textContent = value;
      else node.setAttribute(key, value);
    }
    node.append(...children);
    return node;
  }

  function isHttpsUrl(url) {
    try {
      return new URL(url).protocol === 'https:';
    } catch {
      return false;
    }
  }

  function duration(seconds) {
    const s = Math.max(0, Math.floor(seconds));
    const d = Math.floor(s / 86400);
    const h = Math.floor((s % 86400) / 3600);
    const m = Math.floor((s % 3600) / 60);
    if (d) return `${d}d ${h}h ${m}m`;
    if (h) return `${h}h ${m}m ${s % 60}s`;
    if (m) return `${m}m ${s % 60}s`;
    return `${s}s`;
  }

  function ago(iso) {
    if (!iso) return 'never';
    const seconds = (Date.now() - new Date(iso).getTime()) / 1000;
    if (seconds < 5) return 'just now';
    return `${duration(seconds).split(' ').slice(0, 2).join(' ')} ago`;
  }

  function setState(key, text) {
    const [label, defaultText] = STATES[key];
    pill.textContent = label;
    pill.className = `status-pill ${key === 'unreachable' ? 'down' : key}`;
    summary.textContent = text || defaultText;
  }

  function beat() {
    // Restart the CSS animation so every successful check visibly pulses.
    heartbeat.classList.remove('beat');
    void heartbeat.offsetWidth;
    heartbeat.classList.add('beat');
  }

  function renderBoards(boards) {
    $('board-rows').replaceChildren(
      ...boards.map((b) => {
        const name = isHttpsUrl(b.homepage)
          ? el('a', { href: b.homepage, target: '_blank', rel: 'noopener', text: b.name })
          : document.createTextNode(b.name);
        return el('tr', {}, [
          el('td', {}, [name]),
          el('td', {}, [el('span', { class: `state-dot ${b.state}`, 'aria-hidden': 'true' }), document.createTextNode(` ${b.state}`)]),
          el('td', { text: b.state === 'idle' ? '—' : ago(b.lastFetchAt) }),
          el('td', { text: b.lastSuccessAt ? String(b.lastJobCount) : '—' }),
          el('td', { text: b.fetches ? `${b.fetches}${b.failures ? ` (${b.failures} failed)` : ''}` : '0' }),
          el('td', { class: 'error-cell', text: b.lastError || '' }),
        ]);
      })
    );
  }

  function render() {
    if (!last) return;
    const s = last.status;
    const sinceReceived = (Date.now() - last.receivedAt) / 1000;
    $('uptime').textContent = duration(s.uptimeSeconds + sinceReceived); // ticks between checks
    $('started').textContent = `since ${new Date(s.startedAt).toLocaleString()}`;
    $('checked').textContent = `Last checked ${ago(new Date(last.receivedAt).toISOString())}`;
    $('searches').textContent = String(s.searches.total);
    $('searches-sub').textContent = s.searches.total
      ? `${s.searches.cached} from cache · last ${ago(s.searches.lastAt)}`
      : 'none since start';
    $('boards-healthy').textContent = `${s.summary.healthy} / ${s.boards.length}`;
    $('boards-sub').textContent =
      [s.summary.failing && `${s.summary.failing} failing`, s.summary.idle && `${s.summary.idle} idle`].filter(Boolean).join(' · ') ||
      'all fetched successfully';
    $('storage').textContent = s.storage.ok ? 'OK' : 'Unavailable';
    $('storage-sub').textContent = s.storage.ok
      ? `${s.storage.cacheEntries} cache ${s.storage.cacheEntries === 1 ? 'entry' : 'entries'} · ` +
        `${s.storage.historyPostings} posting${s.storage.historyPostings === 1 ? '' : 's'} remembered`
      : '';
    renderBoards(s.boards);
  }

  async function check() {
    clearTimeout(timer);
    const started = performance.now();
    try {
      const res = await fetch('/api/status', { cache: 'no-store' });
      const body = await res.json().catch(() => ({}));
      const ms = Math.round(performance.now() - started);
      if (!body.status || !body.boards) throw new Error(body.error || `HTTP ${res.status}`);

      last = { status: body, receivedAt: Date.now() };
      setState(body.status);
      $('latency').textContent = `· responded in ${ms} ms`;
      $('version').textContent = body.version ? `· ${body.version}` : '';
      details.hidden = false;
      render();
      beat();
    } catch (err) {
      last = null;
      setState('unreachable', `Service not reachable: ${err.message}`);
      $('checked').textContent = `Last checked ${new Date().toLocaleTimeString()}`;
      $('latency').textContent = '';
      details.hidden = true;
      heartbeat.classList.remove('beat');
      console.error(err);
    } finally {
      timer = setTimeout(check, POLL_MS);
    }
  }

  $('check-now').addEventListener('click', check);
  setInterval(render, 1000); // keep uptime and "ago" times ticking between checks
  check();
})();
