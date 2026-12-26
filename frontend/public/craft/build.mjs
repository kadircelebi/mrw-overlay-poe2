// "Effect on the build" on the item card: what the crafted item would change
// in the player's build, slot by slot. The window around this page works it
// out (CraftApp.svelte, Path of Building) and hands back finished texts in the
// app's language. Once opened it stays open and follows the craft, so every
// step shows what it did for the build. Without a build it is not there.

/** What has to be worked out next: nothing while closed, paused, or when the
 * item is the one last asked for. */
export const wanted = ({ open, has, paused, text, asked }) => Boolean(open && has && !paused && text && text !== asked);

const make = (tag, text, className) => {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
};

/**
 * host: the element on the card. ask(text): the comparison, a promise.
 * item(): the item's text; throws with the reason when there is none to work
 * out. paused(): true while the item changes by itself (a running simulation).
 */
export function buildPanel({ host, ask, item, paused, wait = 200 }) {
  let status = { has: false, rev: 0, labels: {} }, open = false;
  let asked = '', running = false, timer = 0, result = null, error = '';
  const details = new Set();

  function text() {
    try { return { value: item() }; } catch (e) { return { reason: e.message }; }
  }

  function chips(slot) {
    const box = make('span', undefined, 'bi-chips');
    for (const chip of slot.chips) { const c = make('span', chip.text, `bi-chip ${chip.good ? 'good' : 'bad'}`); c.lang = 'en'; box.append(c); }
    if (!slot.chips.length) box.append(make('span', slot.none, 'bi-chip flat'));
    return box;
  }

  function rows(list) {
    const box = make('div', undefined, 'bi-rows');
    for (const row of list) {
      const line = make('div', undefined, 'bi-row'), name = make('span', row.name, 'bi-name');
      name.lang = 'en';
      line.append(name, make('span', row.values, 'bi-ba'), make('span', row.diff, `bi-diff ${row.good ? 'good' : 'bad'}`));
      box.append(line);
    }
    return box;
  }

  function slotRow(slot) {
    const box = make('div', undefined, 'bi-slot'), head = make('div', undefined, 'bi-slot-head'), label = make('span', slot.label, 'bi-label');
    label.lang = 'en';
    head.append(label, chips(slot));
    const more = slot.rows.length || slot.minion.length;
    if (more) {
      const button = make('button', status.labels.details, 'bi-link');
      button.type = 'button'; button.setAttribute('aria-expanded', String(details.has(slot.label)));
      button.onclick = () => { if (!details.delete(slot.label)) details.add(slot.label); draw(); };
      head.append(button);
    }
    const replacing = make('small', slot.replacing, 'bi-replacing');
    replacing.title = slot.replacing;
    box.append(head, replacing);
    if (more && details.has(slot.label)) {
      if (slot.rows.length) box.append(rows(slot.rows));
      if (slot.minion.length) box.append(make('p', status.labels.minion, 'bi-note'), rows(slot.minion));
    }
    return box;
  }

  function draw() {
    host.hidden = !status.has;
    if (!status.has) { host.replaceChildren(); return; }
    const now = open ? text() : {};
    const stale = open && (running || wanted({ open, has: status.has, paused: false, text: now.value, asked }));
    const toggle = make('button', stale && !result && !now.reason ? status.labels.computing : status.labels.impact, 'bi-toggle');
    toggle.type = 'button'; toggle.setAttribute('aria-expanded', String(open));
    toggle.onclick = () => { open = !open; if (error) { asked = ''; error = ''; } refresh(); };
    host.replaceChildren(toggle);
    if (!open) return;
    const panel = make('div', undefined, `bi-panel${stale ? ' stale' : ''}`);
    panel.setAttribute('aria-busy', String(Boolean(stale)));
    if (now.reason || error) panel.append(make('p', now.reason || error, 'bi-warn'));
    else if (result) {
      panel.append(...result.slots.map(slotRow), ...result.notes.map(n => make('p', n.text, n.warn ? 'bi-warn' : 'bi-note')));
    }
    if (panel.childNodes.length) host.append(panel);
  }

  async function run() {
    timer = 0;
    if (running) return;
    const now = text().value;
    if (!wanted({ open, has: status.has, paused: paused(), text: now, asked })) return;
    asked = now; running = true; draw();
    const rev = status.rev;
    try { const answer = await ask(now); if (rev === status.rev) { result = answer; error = ''; } }
    catch (e) { if (rev === status.rev) { result = null; error = e.message; } }
    running = false;
    refresh(); // the item may have changed meanwhile
  }

  /** Called whenever the item card is drawn. */
  function refresh() {
    draw();
    if (!running && !timer && wanted({ open, has: status.has, paused: paused(), text: text().value, asked })) timer = setTimeout(run, result ? wait : 0);
  }

  return {
    refresh,
    /** The app's word on the build: whether there is one, its revision and the texts. */
    status(next) {
      if (next.rev !== status.rev || next.has !== status.has) { asked = ''; result = null; error = ''; }
      // The notes and values come in the app's language: another one asks again.
      else if (JSON.stringify(next.labels) !== JSON.stringify(status.labels)) asked = '';
      status = { has: Boolean(next.has), rev: next.rev, labels: next.labels || {} };
      refresh();
    },
  };
}
