'use strict';
// The Map view draws what map.json says. Every Map string goes in through textContent, never as HTML.
(function () {
  const POLL_MS = 4000;
  const $ = (id) => document.getElementById(id);
  const css = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

  const EDGES = [
    { id: 'calls', label: 'Calls', color: '--calls' },
    { id: 'depends', label: 'Depends on', color: '--depends' },
    { id: 'bundles', label: 'Bundles', color: '--bundles' },
    { id: 'wraps', label: 'Client library of', color: '--wraps' },
    { id: 'data', label: 'Data stores', color: '--data' },
    { id: 'topic', label: 'Topics', color: '--topic' },
    { id: 'external', label: 'External systems', color: '--external' },
  ];
  // External systems and data stores are many and noisy, so they start hidden; Topics start shown, since they are how
  // event-driven Units relate.
  const EDGES_ON = ['calls', 'depends', 'bundles', 'wraps', 'topic'];
  const state = {
    snap: null, etag: null, token: null, selected: null, impactOf: null, view: 'graph',
    edgeOn: Object.fromEntries(EDGES.map((e) => [e.id, EDGES_ON.includes(e.id)])),
    placed: new Set(), revealDepth: 1, followDir: 'both', expanded: new Set(), sort: { col: 'name', dir: 1 }, layoutKey: '',
  };
  let cy = null;

  const h = (tag, attrs, ...kids) => {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (k === 'class') el.className = v;
      else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else if (k === 'swatch') el.style.borderTopColor = v; // CSSOM, not a style attribute: the CSP forbids those
      else if (v !== false && v != null) el.setAttribute(k, v === true ? '' : v);
    }
    for (const k of kids.flat(Infinity)) if (k != null && k !== false) el.append(k);
    return el;
  };

  // ---- token and polling ----
  // The fragment holds the session token on first open and the view's state on a reload or a shared link.
  // The token goes to sessionStorage and is never written back; syncUrl rewrites the fragment with state only.
  const hashParams = new URLSearchParams(location.hash.slice(1));
  const fromHash = hashParams.get('token');
  hashParams.delete('token');
  if (fromHash) sessionStorage.setItem('atlas.token', fromHash);
  state.token = sessionStorage.getItem('atlas.token');
  history.replaceState(null, '', location.pathname);

  // ---- URL state ----
  // The fragment never reaches the server, a log or a Referer. Unit keys that the Map no longer has are dropped
  // when the first snapshot arrives; filter values wait for that snapshot too, since the selects fill from it.
  const list = (v) => (v ? v.split(',').filter(Boolean) : []);
  const pick = (v, allowed, fallback) => (allowed.includes(v) ? v : fallback);
  const urlFilters = { 'f-kind': hashParams.get('kind') || '', 'f-repo': hashParams.get('repo') || '', 'f-domain': hashParams.get('domain') || '', 'f-profile': hashParams.get('profile') || '', 'f-wsprofile': hashParams.get('wsprofile') || '' };
  state.view = pick(hashParams.get('view'), ['graph', 'index'], 'graph');
  state.placed = new Set(list(hashParams.get('placed')));
  state.expanded = new Set(list(hashParams.get('expanded')));
  state.selected = hashParams.get('selected') || null;
  state.impactOf = hashParams.get('impact') || null;
  state.followDir = pick(hashParams.get('dir'), ['users', 'providers', 'both'], 'both');
  state.revealDepth = pick(Number(hashParams.get('depth')), [1, 2, 3, 4, 5], 1);
  state.theme = pick(hashParams.get('theme'), ['light', 'dark'], '');
  if (hashParams.has('edges')) { const on = list(hashParams.get('edges')); for (const id of Object.keys(state.edgeOn)) state.edgeOn[id] = on.includes(id); }
  let urlApplied = false;

  function applyTheme() {
    if (state.theme) document.documentElement.setAttribute('data-theme', state.theme); else document.documentElement.removeAttribute('data-theme');
    $('theme').value = state.theme;
  }
  // applyUrlState runs once, on the first snapshot: it drops Units the Map does not have and sets the filter selects.
  function applyUrlState(s) {
    if (urlApplied) return; urlApplied = true;
    for (const set of [state.placed, state.expanded]) for (const k of [...set]) if (!s.byKey.has(k)) set.delete(k);
    if (state.selected && !s.byKey.has(state.selected)) state.selected = null;
    if (state.impactOf && !s.byKey.has(state.impactOf)) state.impactOf = null;
    for (const [id, v] of Object.entries(urlFilters)) { const sel = $(id); sel.value = v; if (sel.value !== v) sel.value = ''; }
  }
  function syncUrl() {
    if (!state.snap) return;
    const p = new URLSearchParams();
    if (state.view !== 'graph') p.set('view', state.view);
    if (state.placed.size) p.set('placed', [...state.placed].join(','));
    if (state.expanded.size) p.set('expanded', [...state.expanded].join(','));
    if (state.selected) p.set('selected', state.selected);
    if (state.impactOf) p.set('impact', state.impactOf);
    if (state.followDir !== 'both') p.set('dir', state.followDir);
    if (state.revealDepth !== 1) p.set('depth', String(state.revealDepth));
    if (state.theme) p.set('theme', state.theme);
    for (const [name, id] of [['kind', 'f-kind'], ['repo', 'f-repo'], ['domain', 'f-domain'], ['profile', 'f-profile'], ['wsprofile', 'f-wsprofile']]) if ($(id).value) p.set(name, $(id).value);
    const on = Object.keys(state.edgeOn).filter((id) => state.edgeOn[id]);
    if (on.join() !== Object.keys(state.edgeOn).filter((id) => EDGES_ON.includes(id)).join()) p.set('edges', on.join(','));
    const frag = p.toString();
    history.replaceState(null, '', location.pathname + (frag ? '#' + frag : ''));
  }

  function setStatus(text, bad) { const s = $('status'); s.textContent = text; s.classList.toggle('bad', !!bad); }

  async function poll() {
    try {
      const res = await fetch('/api/snapshot', { headers: { 'X-Atlas-Token': state.token || '', ...(state.etag ? { 'If-None-Match': state.etag } : {}) } });
      if (res.status === 304) return setStatus('Up to date · ' + new Date().toLocaleTimeString());
      if (res.status === 401) { sessionStorage.removeItem('atlas.token'); return setStatus('Session token rejected: reopen the URL atlas view printed.', true); }
      const body = await res.json();
      if (!res.ok) { state.snap = null; render(); return setStatus(body.error || 'Cannot read the Map', true); }
      state.etag = res.headers.get('ETag');
      state.snap = prepare(body);
      setStatus('Updated · ' + new Date().toLocaleTimeString());
      render();
    } catch (e) { setStatus('Cannot reach atlas view: is it still running?', true); }
  }

  // ---- data ----
  // prepare indexes the Map once per snapshot; the page derives everything else from it.
  function prepare(body) {
    const m = body.map || {};
    const units = (m.units || []).slice().sort((a, b) => a.displayName.localeCompare(b.displayName));
    const byKey = new Map(units.map((u) => [u.key, u]));
    // Users are indexed by how they use a Unit: through Depends on or Bundles (build-time), through Calls (runtime),
    // or as a Client library wrapping it.
    // Directed Publishes / Consumes entries index the consumers of each Topic and the Topics each Unit publishes;
    // an entry without a direction says nothing about who sends and who receives, so it is left out.
    const buildUsers = new Map(), callUsers = new Map(), wrappers = new Map(), topicConsumers = new Map(), topicsPublished = new Map();
    const addUser = (index, of, user) => { if (byKey.has(of)) (index.get(of) || index.set(of, new Set()).get(of)).add(user); };
    for (const u of units) {
      for (const d of u.dependsOn || []) addUser(buildUsers, d.to, u.key);
      for (const b of u.bundles || []) addUser(buildUsers, b.to, u.key);
      for (const c of u.calls || []) addUser(callUsers, c.to, u.key);
      for (const w of u.wraps || []) addUser(wrappers, w.to, u.key);
      for (const t of u.publishesConsumes || []) {
        if (t.direction === 'consumes') (topicConsumers.get(t.name) || topicConsumers.set(t.name, new Set()).get(t.name)).add(u.key);
        else if (t.direction === 'publishes') (topicsPublished.get(u.key) || topicsPublished.set(u.key, new Set()).get(u.key)).add(t.name);
      }
    }
    // impact maps each Unit a change in key reaches to { kind, direct }. It follows Depends on and Bundles users
    // transitively ('build'), then adds the direct Calls users and the consumers of the Topics it publishes (Publishes / Consumes) of every Unit reached,
    // one hop and no further ('runtime'). Publishers a Unit consumes from are never walked backwards.
    // Users are walked separately from providers. A Client library's users count as direct users of the Service unit
    // it wraps. A Unit reached both ways is listed as 'build'. The result is cached per snapshot.
    const impacts = new Map();
    const impact = (key) => {
      if (impacts.has(key)) return impacts.get(key);
      const out = new Map(), seen = new Set([key]), reached = [key];
      for (let i = 0; i < reached.length; i++) {
        for (const n of buildUsers.get(reached[i]) || []) {
          if (seen.has(n)) continue;
          seen.add(n); reached.push(n); out.set(n, { kind: 'build', direct: reached[i] === key });
        }
      }
      for (const k of reached) {
        const users = [...(callUsers.get(k) || [])];
        for (const t of topicsPublished.get(k) || []) users.push(...(topicConsumers.get(t) || []));
        for (const lib of wrappers.get(k) || []) users.push(lib, ...(buildUsers.get(lib) || []), ...(callUsers.get(lib) || []));
        for (const n of users) if (!seen.has(n)) { seen.add(n); out.set(n, { kind: 'runtime', direct: true }); }
      }
      impacts.set(key, out);
      return out;
    };
    const callers = new Map(units.map((u) => [u.key, []]));
    for (const u of units) for (const c of u.calls || []) if (callers.has(c.to)) callers.get(c.to).push(u.key);
    // providers[k] are the Units k uses and users[k] the Units that use k, through any Relationship. A Unit that
    // consumes a Topic (or Message type) uses each Unit that publishes it, as impact reads Publishes / Consumes.
    const providers = new Map(units.map((u) => [u.key, new Set()])), users = new Map(units.map((u) => [u.key, new Set()]));
    const link = (user, provider) => { if (user === provider) return; providers.get(user).add(provider); users.get(provider).add(user); };
    for (const u of units) {
      for (const r of [...(u.calls || []), ...(u.dependsOn || []), ...(u.bundles || []), ...(u.wraps || [])]) {
        if (byKey.has(r.to)) link(u.key, r.to);
      }
      for (const t of topicsPublished.get(u.key) || []) for (const c of topicConsumers.get(t) || []) link(c, u.key);
    }
    // follow returns the Units at most depth hops from key in one direction, key excluded.
    const follow = (key, depth, index) => {
      const seen = new Set([key]);
      let frontier = [key];
      for (let hop = 0; hop < depth && frontier.length; hop++) {
        const next = [];
        for (const k of frontier) for (const n of index.get(k) || []) if (!seen.has(n)) { seen.add(n); next.push(n); }
        frontier = next;
      }
      seen.delete(key);
      return seen;
    };
    // within returns the Units at most depth hops from key, key excluded: the Units that use it ('users'), the Units
    // it uses ('providers'), or both walked separately and joined ('both').
    const within = (key, depth, dir) => {
      const out = new Set();
      if (dir !== 'providers') for (const k of follow(key, depth, users)) out.add(k);
      if (dir !== 'users') for (const k of follow(key, depth, providers)) out.add(k);
      return out;
    };
    // profilesOf names the Workspace profiles that list each Repository.
    const profilesOf = new Map((m.repositories || []).map((r) => [r.name, r.profiles || []]));
    return { ws: body.workspace || {}, units, byKey, impact, callers, within, repos: m.repositories || [], profilesOf };
  }
  const profileState = (u) => (!u.profile ? 'missing' : u.profile.stale ? 'stale' : 'current');
  // A Unit's Domains are its own plus those of its Components, as INDEX.md lists them.
  const domainsOf = (u) => [...new Set([...(u.domains || []), ...(u.components || []).flatMap((c) => c.domains || [])])].sort();
  const warnCount = (u) => (u.conflicts || []).length + (u.unresolvedUses || []).length;

  const query = () => $('q').value.trim().toLowerCase();
  const matchesQuery = (u, q) => {
    const p = u.profile || {};
    return [u.key, u.displayName, ...domainsOf(u), p.purpose, ...(p.capabilities || []), ...(p.concepts || [])].join('\n').toLowerCase().includes(q);
  };
  // inWsProfile says whether a Workspace profile lists any Repository the Unit spans: its code's or a Deployment's.
  const inWsProfile = (u, name) => [u.repository, ...(u.deployments || []).map((d) => (d.source || {}).repository)]
    .some((r) => (state.snap.profilesOf.get(r) || []).includes(name));
  // passesFilters is the kind, repository, domain, Workspace profile and Unit profile selects; the search box is handled by the caller.
  function passesFilters(u) {
    if ($('f-kind').value && u.kind !== $('f-kind').value) return false;
    if ($('f-repo').value && u.repository !== $('f-repo').value) return false;
    if ($('f-domain').value && !domainsOf(u).includes($('f-domain').value)) return false;
    if ($('f-wsprofile').value && !inWsProfile(u, $('f-wsprofile').value)) return false;
    return !$('f-profile').value || profileState(u) === $('f-profile').value;
  }

  // The index lists the Units the search matches. The graph starts empty and draws only the Units the developer placed
  // (or, while an impact is shown, the Units it reaches), so a Workspace of hundreds of Units stays readable.
  function visible() {
    const s = state.snap; if (!s) return [];
    const graph = state.view === 'graph', q = query();
    const hit = state.impactOf ? new Set([state.impactOf, ...s.impact(state.impactOf).keys()]) : null;
    return s.units.filter((u) => {
      if (hit && !hit.has(u.key)) return false;
      if (graph && !hit && !state.placed.has(u.key)) return false;
      if (!passesFilters(u)) return false;
      return graph || !q || matchesQuery(u, q);
    });
  }

  const RESULTS_MAX = 20;
  const searchResults = () => {
    const s = state.snap, q = query();
    return s && q ? s.units.filter((u) => passesFilters(u) && matchesQuery(u, q)) : [];
  };
  // place puts a Unit on the graph with the Units one hop from it, both those it uses and those that use it, so its
  // first-level Relationships show at once; Units already placed stay as they are.
  function place(key) {
    state.placed.add(key); state.selected = key;
    for (const k of state.snap.within(key, 1, 'both')) state.placed.add(k);
    $('q').value = ''; state.layoutKey = ''; render();
  }
  // expand places the Units within depth hops of a placed Unit, following dir (users, providers or both); Units already placed stay as they are.
  function expand(key, depth, dir) {
    for (const k of state.snap.within(key, depth, dir)) state.placed.add(k);
    state.revealDepth = depth; state.followDir = dir; state.layoutKey = ''; render();
  }
  const REVEAL_DEPTHS = [1, 2, 3, 4, 5];
  const FOLLOW_DIRS = [['users', 'Users'], ['providers', 'Providers'], ['both', 'Both']];
  // revealControls is the depth and Follow choices and the Expand button; they apply to a placed Unit on the graph.
  // The Follow choice is read when Expand is clicked, so it applies to the next expansion only.
  function revealControls(u) {
    if (state.view !== 'graph' || !state.placed.has(u.key)) return null;
    const depth = h('select', { id: 'reveal-depth', 'aria-label': 'Reveal depth' }, REVEAL_DEPTHS.map((n) => h('option', { value: String(n) }, String(n))));
    depth.value = String(state.revealDepth);
    const dir = h('select', { id: 'follow-direction', 'aria-label': 'Follow' }, FOLLOW_DIRS.map(([v, label]) => h('option', { value: v }, label)));
    dir.value = state.followDir;
    return h('span', { class: 'reveal' }, h('label', { for: 'reveal-depth' }, 'Reveal depth '), depth,
      h('label', { for: 'follow-direction' }, ' Follow '), dir,
      h('button', { id: 'expand', class: 'btn', onclick: () => expand(u.key, Number(depth.value), dir.value) }, 'Expand'));
  }
  // renderPlacement draws the graph's search results and the list of placed Units.
  function renderPlacement(s) {
    const found = state.view === 'graph' ? searchResults() : [];
    const box = $('results');
    box.hidden = !found.length;
    box.replaceChildren(...found.slice(0, RESULTS_MAX).map((u) => h('li', {},
      h('button', { class: 'link', onclick: () => place(u.key) }, u.displayName),
      h('span', { class: 'chip ' + u.kind }, u.kind), h('span', { class: 'sub' }, ' ' + u.repository), state.placed.has(u.key) ? h('span', { class: 'chip inferred' }, 'placed') : null)));
    if (found.length > RESULTS_MAX) box.append(h('li', { class: 'sub' }, `${found.length - RESULTS_MAX} more: narrow the search`));
    const placed = s ? s.units.filter((u) => state.placed.has(u.key)) : [];
    $('placed-count').textContent = `${placed.length} of ${s ? s.units.length : 0} Units placed`;
    $('placed').replaceChildren(...placed.map((u) => h('span', { class: 'tag' }, u.displayName)));
  }

  function fillSelect(sel, first, values) {
    const cur = sel.value;
    sel.replaceChildren(h('option', { value: '' }, first), ...[...new Set(values)].sort().map((v) => h('option', { value: v }, v)));
    sel.value = values.includes(cur) ? cur : '';
  }

  // ---- render ----
  function render() {
    const s = state.snap;
    document.title = (s && s.ws.name ? s.ws.name + ' · ' : '') + 'Atlas';
    $('ws-name').textContent = s && s.ws.name ? s.ws.name : 'Atlas';
    $('ws-path').textContent = s ? s.ws.path || '' : '';
    $('ws-path').title = s ? s.ws.path || '' : '';
    if (s) {
      fillSelect($('f-kind'), 'Any kind', s.units.map((u) => u.kind));
      fillSelect($('f-repo'), 'Any repository', s.units.map((u) => u.repository));
      fillSelect($('f-domain'), 'Any domain', s.units.flatMap(domainsOf));
      fillSelect($('f-wsprofile'), 'Any Workspace profile', s.repos.flatMap((r) => r.profiles || []));
      applyUrlState(s);
    }
    applyTheme();
    const chip = $('impact-chip');
    chip.hidden = !state.impactOf;
    if (state.impactOf) chip.textContent = 'Impact of ' + (s.byKey.get(state.impactOf) || { displayName: state.impactOf }).displayName + ' ✕';
    $('graph-view').hidden = state.view !== 'graph';
    $('index-view').hidden = state.view !== 'index';
    $('tab-graph').setAttribute('aria-selected', state.view === 'graph');
    $('tab-index').setAttribute('aria-selected', state.view === 'index');
    const units = visible();
    const unplaced = state.view === 'graph' && s && s.units.length && !state.placed.size && !state.impactOf;
    const msg = !s ? 'No Map found. Run atlas scan, then reload.' : !s.units.length ? 'The Map has no Units.' : unplaced ? 'Search for a Unit to place it on the graph.' : !units.length ? 'No Unit matches these filters.' : '';
    $('empty').hidden = !msg; $('empty').textContent = msg;
    renderPlacement(s);
    if (state.view === 'graph') renderGraph(units); else renderIndex(units);
    renderDrawer();
    syncUrl();
  }

  // ---- graph ----
  function legend() {
    const box = $('legend');
    box.replaceChildren(...EDGES.map((e) => {
      const cb = h('input', { type: 'checkbox', onchange: () => { state.edgeOn[e.id] = cb.checked; render(); } });
      cb.checked = state.edgeOn[e.id];
      return h('label', {}, cb, h('i', { swatch: css(e.color) }), e.label);
    }), h('span', { class: 'note' }, 'Solid: Extracted · Dashed: Inferred · Orange border: conflicts or unresolved uses · Double-click a Unit to show its Components'));
  }

  // callInterfaces are the Interfaces the Map records for a Call: the provider Interfaces the caller's pinned contracts name,
  // and, for an Extracted Call, the provider's Interfaces whose baseHosts contain the host the Call was recognised by (its via).
  // A Call with none recorded has no Interface to list.
  function callInterfaces(u, call) {
    const provided = (state.snap.byKey.get(call.to) || {}).interfaces || [];
    const names = [...new Set((u.pinnedContracts || []).filter((p) => p.to === call.to && p.interface).map((p) => p.interface))];
    const out = names.map((name) => ({ kind: (provided.find((i) => i.name === name) || {}).kind || '', name, direction: '' }));
    if (call.provenance === 'Extracted') {
      for (const i of provided) {
        if ((i.baseHosts || []).includes(call.via) && !out.some((o) => o.name === i.name)) out.push({ kind: i.kind || '', name: i.name, direction: '' });
      }
    }
    return out;
  }
  // topicInterface is the Interface a Publishes / Consumes entry joined on: its Message type, or the Topic where none is named.
  // Only an entry whose join key names something other than the Topic was joined on a Message type.
  const topicInterface = (t) => ({ kind: t.joinKey && t.joinKey !== 'topic' ? 'Message type' : 'Topic', name: t.name, direction: t.direction || '', configuration: t.configuration || '' });
  // CONFIG_NOTES say how configuration stands toward a Publishes / Consumes entry found in source; a mismatch is a warning, never a removal.
  const CONFIG_NOTES = { confirmed: 'confirmed by configuration', mismatch: 'mismatch: configuration does not list it' };
  const configChip = (c) => (CONFIG_NOTES[c] ? h('span', { class: 'chip config ' + c + (c === 'mismatch' ? ' warn' : '') }, CONFIG_NOTES[c]) : null);

  // ---- edge tooltip ----
  const EDGE_TITLES = { topic: 'Publishes / Consumes' };
  const edgeTitle = (type) => EDGE_TITLES[type] || (EDGES.find((e) => e.id === type) || { label: type }).label;
  function hideEdgeTip() { $('edge-tip').hidden = true; }
  // showEdgeTip lists the Interfaces behind an edge, each with its direction when the Map records one; an edge with none shows its label only.
  function showEdgeTip(edge, at) {
    const tip = $('edge-tip'), ifaces = edge.data('ifaces') || [];
    tip.replaceChildren(h('strong', { class: 'tip-title' }, edgeTitle(edge.data('type'))),
      ifaces.length ? h('ul', {}, ifaces.map((i) => h('li', { 'data-kind': i.kind, 'data-name': i.name, 'data-direction': i.direction, 'data-configuration': i.configuration || '' },
        i.direction ? h('span', { class: 'chip ' + (i.direction === 'publishes' ? 'depends' : 'calls') }, i.direction) : null,
        (i.kind ? i.kind + ': ' : '') + i.name, configChip(i.configuration)))) : null);
    tip.style.left = Math.round(at.x + 14) + 'px';
    tip.style.top = Math.round(at.y + 14) + 'px';
    tip.hidden = false;
  }

  function elements(units) {
    const els = [], on = state.edgeOn, keys = new Set(units.map((u) => u.key)), extra = new Set();
    // ifaces are the Interfaces the Map records behind the edge, for its hover tooltip.
    const edge = (src, dst, type, label, prov, id, ifaces) => els.push({ data: { id: `${type}:${src}>${dst}:${id || label || ''}`, source: src, target: dst, type, label: label || '', inferred: prov === 'Inferred', ifaces: ifaces || [] } });
    const node = (id, label, cls, parent) => { if (!extra.has(id)) { extra.add(id); els.push({ data: { id, label, parent }, classes: cls }); } };
    for (const r of new Set(units.map((u) => u.repository))) els.push({ data: { id: 'r:' + r, label: r }, classes: 'repo' });
    for (const u of units) {
      els.push({ data: { id: 'u:' + u.key, label: u.displayName, parent: 'r:' + u.repository, unit: u.key }, classes: ['unit', u.kind, warnCount(u) ? 'warn' : '', profileState(u) !== 'current' ? 'noprofile' : ''].join(' ') });
      if (state.expanded.has(u.key)) for (const c of u.components || []) els.push({ data: { id: 'c:' + c.key, label: c.displayName, parent: 'u:' + u.key, unit: u.key }, classes: 'component' });
    }
    for (const u of units) {
      const from = 'u:' + u.key;
      if (on.calls) for (const c of u.calls || []) keys.has(c.to) && edge(from, 'u:' + c.to, 'calls', c.via, c.provenance, '', callInterfaces(u, c));
      if (on.depends) for (const d of u.dependsOn || []) keys.has(d.to) && edge(from, 'u:' + d.to, 'depends', d.pin, 'Extracted');
      if (on.bundles) for (const b of u.bundles || []) keys.has(b.to) && edge(from, 'u:' + b.to, 'bundles', '', b.provenance || 'Extracted');
      if (on.wraps) for (const w of u.wraps || []) keys.has(w.to) && edge(from, 'u:' + w.to, 'wraps', '', w.provenance);
      if (on.data) for (const d of u.dataStores || []) { node('s:' + d.name, d.name, 'store'); edge(from, 's:' + d.name, 'data', '', d.provenance); }
      if (on.topic) for (const t of u.publishesConsumes || []) { node('t:' + t.name, t.name, 'topic'); edge(from, 't:' + t.name, 'topic', '', t.provenance, t.direction || '', [topicInterface(t)]); }
      if (on.external) for (const x of u.externalSystems || []) { node('x:' + x.name, x.name, 'external'); edge(from, 'x:' + x.name, 'external', '', x.provenance); }
    }
    return els;
  }

  function style() {
    const edgeRules = EDGES.map((e) => ({ selector: `edge[type = "${e.id}"]`, style: { 'line-color': css(e.color), 'target-arrow-color': css(e.color) } }));
    return [
      { selector: 'node', style: { label: 'data(label)', color: css('--ink'), 'font-size': 11, 'text-valign': 'center', 'text-halign': 'center', 'text-wrap': 'wrap', 'text-max-width': 240, 'text-overflow-wrap': 'anywhere', 'background-color': css('--panel'), 'border-width': 1.5, 'border-color': css('--line') } },
      { selector: ':parent', style: { 'text-valign': 'top', 'text-halign': 'center', 'font-weight': 600, 'padding': 16, 'background-opacity': 0.5 } },
      { selector: '.repo', style: { 'background-color': css('--repo'), 'border-style': 'solid', 'border-color': css('--line'), 'font-size': 12, 'text-margin-y': -10, 'min-width': 260, color: css('--muted'), shape: 'round-rectangle' } },
      { selector: '.unit', style: { shape: 'round-rectangle', width: 'label', height: 'label', padding: 20, 'border-width': 2 } },
      { selector: '.unit.Service', style: { 'border-color': css('--service') } },
      { selector: '.unit.Library', style: { 'border-color': css('--library') } },
      { selector: '.unit.Tool', style: { 'border-color': css('--tool') } },
      { selector: '.unit.App', style: { 'border-color': css('--app') } },
      { selector: '.unit.warn', style: { 'border-color': css('--warn'), 'border-width': 3 } },
      { selector: '.unit.noprofile', style: { 'border-style': 'dashed' } },
      { selector: '.component', style: { shape: 'round-rectangle', 'font-size': 10, width: 'label', height: 22, padding: 8, 'background-color': css('--bg') } },
      { selector: '.store', style: { shape: 'barrel', 'border-color': css('--data'), width: 'label', height: 28, padding: 8 } },
      { selector: '.topic', style: { shape: 'diamond', 'border-color': css('--topic'), width: 'label', height: 34, padding: 14 } },
      { selector: '.external', style: { shape: 'ellipse', 'border-color': css('--external'), width: 'label', height: 28, padding: 10 } },
      { selector: 'edge', style: { width: 2, 'curve-style': 'bezier', 'target-arrow-shape': 'triangle', 'arrow-scale': 1, label: 'data(label)', 'font-size': 9, color: css('--muted'), 'text-background-color': css('--bg'), 'text-background-opacity': 0.9, 'text-background-padding': 2, 'text-wrap': 'wrap', 'text-max-width': 180, 'text-overflow-wrap': 'anywhere' } },
      ...edgeRules,
      { selector: 'edge[?inferred]', style: { 'line-style': 'dashed', 'line-dash-pattern': [6, 4] } },
      { selector: '.sel', style: { 'overlay-color': css('--focus'), 'overlay-opacity': 0.18, 'overlay-padding': 6 } },
    ];
  }

  function renderGraph(units) {
    legend();
    $('cy').setAttribute('data-units', String(units.length)); // the Units drawn, for tests that must not read the canvas
    if (!cy) {
      cytoscape.use(cytoscapeFcose);
      cy = cytoscape({ container: $('cy'), elements: [], minZoom: 0.15, maxZoom: 3, wheelSensitivity: 0.25 });
      new ResizeObserver(() => {
        if (state.view !== 'graph') return;
        cy.resize();
        cy.fit(undefined, 64);
        if (cy.zoom() > 1.25) { cy.zoom(1.25); cy.center(); }
      }).observe($('cy'));
      cy.on('tap', 'node', (ev) => { const u = ev.target.data('unit'); if (u) { state.selected = u; renderDrawer(); markSelected(); } });
      cy.on('dbltap', 'node.unit', (ev) => { const k = ev.target.data('unit'); state.expanded.has(k) ? state.expanded.delete(k) : state.expanded.add(k); render(); });
      cy.on('mouseover', 'edge', (ev) => showEdgeTip(ev.target, ev.renderedPosition));
      cy.on('mousemove', 'edge', (ev) => showEdgeTip(ev.target, ev.renderedPosition));
      cy.on('mouseout', 'edge', hideEdgeTip);
      cy.on('tap', (ev) => { if (ev.target === cy) { state.selected = null; renderDrawer(); markSelected(); } });
      window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => { state.layoutKey = ''; render(); });
    }
    const els = elements(units);
    // Positions are recomputed only when the drawn structure changes, so a poll that finds nothing new leaves the layout alone.
    const key = JSON.stringify(els.map((e) => e.data.id));
    cy.style(style());
    if (key !== state.layoutKey) {
      state.layoutKey = key;
      hideEdgeTip();
      cy.elements().remove();
      cy.add(els);
      const layout = cy.layout({ name: 'fcose', animate: false, randomize: true, quality: 'default', nodeSeparation: 90, idealEdgeLength: 150, nodeRepulsion: 9000, packComponents: true, padding: 40 });
      // Edges inside compound nodes are not drawn until a node is re-placed after the first paint (found by trial with Cytoscape 3.35 and fCoSE 2.2), so re-place them two frames after the layout stops.
      layout.one('layoutstop', () => requestAnimationFrame(() => requestAnimationFrame(() => { cy.nodes(':childless').forEach((n) => n.position(n.position())); cy.fit(undefined, 40); if (cy.zoom() > 1.25) { cy.zoom(1.25); cy.center(); } })));
      layout.run();
    }
    markSelected();
  }
  function markSelected() { if (!cy) return; cy.elements().removeClass('sel'); if (state.selected) cy.nodes().filter((n) => n.data('unit') === state.selected && n.hasClass('unit')).addClass('sel'); }

  // ---- index ----
  const COLS = [
    ['name', 'Unit', (u) => u.displayName.toLowerCase()], ['kind', 'Kind', (u) => u.kind], ['repo', 'Repository', (u) => u.repository],
    ['domains', 'Domains', (u) => domainsOf(u).join(', ')], ['profile', 'Profile', profileState],
    ['comp', 'Components', (u) => (u.components || []).length], ['calls', 'Calls', (u) => (u.calls || []).length], ['warn', 'Warnings', warnCount],
  ];
  function renderIndex(units) {
    const col = COLS.find((c) => c[0] === state.sort.col) || COLS[0];
    const rows = units.slice().sort((a, b) => (col[2](a) > col[2](b) ? 1 : col[2](a) < col[2](b) ? -1 : 0) * state.sort.dir);
    $('units').tHead.replaceChildren(h('tr', {}, COLS.map(([id, label]) => h('th', { scope: 'col', 'aria-sort': state.sort.col === id ? (state.sort.dir > 0 ? 'ascending' : 'descending') : 'none', tabindex: 0, onclick: () => sortBy(id), onkeydown: (e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), sortBy(id)) }, label))));
    $('units').tBodies[0].replaceChildren(...rows.map((u) => h('tr', { class: u.key === state.selected ? 'sel' : '', tabindex: 0, onclick: () => select(u.key), onkeydown: (e) => e.key === 'Enter' && select(u.key) },
      h('td', {}, u.displayName), h('td', {}, h('span', { class: 'chip ' + u.kind }, u.kind)), h('td', {}, u.repository), h('td', {}, domainsOf(u).join(', ')),
      h('td', {}, profileState(u)), h('td', { class: 'num' }, String((u.components || []).length)), h('td', { class: 'num' }, String((u.calls || []).length)),
      h('td', { class: 'num' }, warnCount(u) ? h('span', { class: 'chip warn' }, String(warnCount(u))) : '0'))));
  }
  function sortBy(id) { state.sort = { col: id, dir: state.sort.col === id ? -state.sort.dir : 1 }; render(); }

  // ---- drawer ----
  function select(key) { state.selected = key; render(); }
  const unitLink = (key) => { const u = state.snap.byKey.get(key); return u ? h('button', { class: 'link', onclick: () => select(key) }, u.displayName) : h('span', {}, key); };
  const prov = (p) => (p === 'Inferred' ? h('span', { class: 'chip inferred' }, 'Inferred') : null);
  const section = (title, items, empty) => (items.length || empty ? [h('h3', {}, title), items.length ? h('ul', {}, items.map((i) => h('li', {}, i))) : h('p', { class: 'sub' }, empty)] : []);

  // A small, text-only Markdown subset. Raw HTML and link destinations stay inert.
  function inlineText(text) {
    return String(text).split(/(\*\*[^*]+\*\*|`[^`]+`)/g).filter(Boolean).map((part) =>
      part.startsWith('**') && part.endsWith('**') ? h('strong', {}, part.slice(2, -2)) :
      part.startsWith('`') && part.endsWith('`') ? h('code', {}, part.slice(1, -1)) : part);
  }
  function richText(text) {
    const box = h('div', { class: 'prose' });
    let list = null, paragraph = [];
    const flush = () => { if (paragraph.length) box.append(h('p', {}, inlineText(paragraph.join(' ')))); paragraph = []; };
    for (const line of String(text).split('\n')) {
      const item = line.match(/^\s*(?:[-*+] |\d+\. )(.*)$/);
      const heading = line.match(/^#{1,6}\s+(.*)$/);
      if (item) {
        flush();
        const tag = /^\s*\d/.test(line) ? 'ol' : 'ul';
        if (!list || list.tagName.toLowerCase() !== tag) { list = h(tag, {}); box.append(list); }
        list.append(h('li', {}, inlineText(item[1])));
      } else {
        list = null;
        if (heading) { flush(); box.append(h('h4', {}, inlineText(heading[1]))); }
        else if (!line.trim()) flush();
        else paragraph.push(line.trim());
      }
    }
    flush();
    return box;
  }

  // Entry points sit under their Interface; those with none (CLI commands) go in a Commands group. Long groups start collapsed.
  const GROUP_OPEN_MAX = 8;
  const isWeb = (url) => /^https?:\/\//i.test(url || '');
  // Anchors only for http(s): a crafted URL such as javascript: never becomes a link.
  const webLink = (url, child) => (isWeb(url) ? h('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, child) : child);
  function entryRow(e) {
    return h('li', { class: 'ep' }, webLink(e.url, h('code', {}, e.name)));
  }
  // A Requirement links to its tracker item; the pull request hint follows as plain text.
  const requirementRow = (r) => h('li', { class: 'req' }, [webLink(r.url, h('code', {}, r.id)), r.hint ? ` · ${r.hint}` : null].filter(Boolean));
  function entryPointGroups(u) {
    const groups = new Map();
    for (const e of u.entryPoints || []) {
      const i = e.interface, key = i ? `${i.kind}\u0000${i.name}` : 'commands';
      if (!groups.has(key)) groups.set(key, { kind: i ? i.kind : '', name: i ? i.name : 'Commands', rows: [] });
      groups.get(key).rows.push(e);
    }
    if (!groups.size) return [];
    return [h('h3', {}, 'Entry points'), ...[...groups.values()].map((g) =>
      h('details', { class: 'eps', open: g.rows.length <= GROUP_OPEN_MAX },
        h('summary', {}, g.kind ? h('span', { class: 'chip' }, g.kind) : null, h('span', { class: 'ep-name' }, g.name), h('span', { class: 'ep-count' }, String(g.rows.length))),
        h('ul', {}, g.rows.map(entryRow))))];
  }

  // libraryGroups groups External libraries by Maven group (the name before the colon); names without a colon stay ungrouped.
  function libraryGroups(libs) {
    const groups = new Map(), ungrouped = [];
    const pinned = (name, l) => name + (l.pin ? ' @ ' + l.pin : '');
    for (const l of libs) {
      const i = l.name.indexOf(':');
      if (i <= 0) { ungrouped.push(h('li', {}, pinned(l.name, l))); continue; }
      const g = l.name.slice(0, i);
      if (!groups.has(g)) groups.set(g, []);
      groups.get(g).push(h('li', {}, pinned(l.name.slice(i + 1), l)));
    }
    return [...[...groups].map(([g, rows]) =>
      h('details', { class: 'lib-group' }, h('summary', {}, h('span', { class: 'lib-group-name' }, g), h('span', { class: 'ep-count' }, String(rows.length))), h('ul', {}, rows))),
      ...(ungrouped.length ? [h('div', { class: 'lib-ungrouped' }, h('h3', {}, 'Ungrouped'), h('ul', {}, ungrouped))] : [])];
  }

  // impactSections lists what a change reaches in two groups, so a rebuild risk reads apart from a runtime risk.
  function impactSections(affects) {
    const row = (kind) => ([k, e]) => h('li', { 'data-impact': kind, 'data-direct': String(e.direct) }, unitLink(k), e.direct ? '' : h('span', { class: 'chip inferred' }, 'indirect'), h('span', { class: 'chip ' + (kind === 'build' ? 'depends' : 'calls') }, kind === 'build' ? 'build-time' : 'runtime'));
    const group = (kind, title, empty) => {
      const rows = affects.filter(([, e]) => e.kind === kind);
      return [h('section', {}, h('h3', {}, title), rows.length ? h('ul', {}, rows.map(row(kind))) : h('p', { class: 'sub' }, empty))];
    };
    return [...group('build', 'Impact: rebuild risk (Depends on, Bundles)', 'No Unit builds on this one.'), ...group('runtime', 'Impact: runtime risk (Calls, Publishes / Consumes, one hop)', 'No Unit calls this one or consumes what it publishes, nor anything it reaches.')];
  }

  function renderDrawer() {
    const d = $('drawer'), s = state.snap, u = s && s.byKey.get(state.selected);
    const changed = d.hidden === !!u;
    d.hidden = !u;
    if (changed && cy) requestAnimationFrame(() => { cy.resize(); cy.fit(undefined, 64); if (cy.zoom() > 1.25) { cy.zoom(1.25); cy.center(); } });
    if (!u) return;
    const p = u.profile;
    const affects = [...s.impact(u.key)], calledBy = s.callers.get(u.key) || [];
    d.replaceChildren(...[
      h('h2', {}, u.displayName, h('span', { class: 'chip ' + u.kind }, u.kind)),
      h('div', { class: 'sub' }, u.key), u.key === u.repository ? null : h('div', { class: 'sub' }, u.repository + (u.path ? ' / ' + u.path : '')),
      h('div', { class: 'actions' },
        revealControls(u),
        h('button', { class: 'btn', onclick: () => { state.impactOf = state.impactOf === u.key ? null : u.key; state.layoutKey = ''; render(); } }, state.impactOf === u.key ? 'Clear impact' : 'Show impact'),
        (u.components || []).length ? h('button', { class: 'btn', onclick: () => { state.expanded.has(u.key) ? state.expanded.delete(u.key) : state.expanded.add(u.key); render(); } }, state.expanded.has(u.key) ? 'Hide Components' : 'Show Components') : null,
        h('button', { class: 'btn', onclick: () => { state.selected = null; render(); } }, 'Close')),
      (u.conflicts || []).length || (u.unresolvedUses || []).length ? h('details', { class: 'warnbox' },
        h('summary', {}, `${warnCount(u)} Map warnings · Review evidence`),
        (u.conflicts || []).map((c) => h('div', {}, `${c.field} is disputed, showing ${c.chosen}: ` + (c.claims || []).map((k) => `${k.value} per ${k.extractor}`).join(', '))),
        (u.unresolvedUses || []).length ? h('div', {}, 'Unresolved uses: ' + u.unresolvedUses.map((x) => x.name).join(', ')) : null) : null,
      h('h3', {}, 'Unit profile'),
      p ? h('div', { class: 'profile' }, richText(p.purpose || ''),
        p.stale ? h('p', {}, h('span', { class: 'chip warn' }, 'Stale: its Extracted facts changed')) : null,
        ...section('Capabilities', (p.capabilities || []).map((text) => h('div', { class: 'prose' }, richText(text)))),
        (p.concepts || []).length ? h('section', {}, h('h3', {}, 'Concepts'), h('div', { class: 'tags' }, p.concepts.map((text) => h('span', { class: 'tag' }, text)))) : null,
        (p.stack || []).length ? h('section', {}, h('h3', {}, 'Stack'), h('div', { class: 'tags' }, p.stack.map((text) => h('span', { class: 'tag mono' }, text)))) : null,
        p.owningTeam ? h('p', {}, 'Owning team: ' + p.owningTeam) : null,
        h('p', { class: 'sub provenance' }, 'Written by: ' + (p.provenance || 'unknown')))
        : h('p', { class: 'sub' }, 'No Unit profile yet. Run /atlas-enrich.'),
      ...section('Calls', (u.calls || []).map((c) => [unitLink(c.to), ` via ${c.via}`, prov(c.provenance)])),
      ...section('Called by', calledBy.map(unitLink)),
      ...section('Depends on', (u.dependsOn || []).map((x) => [unitLink(x.to), x.pin ? ` @ ${x.pin}` : ''])),
      ...section('Bundles', (u.bundles || []).map((x) => unitLink(x.to))),
      ...section('Client library of', (u.wraps || []).map((x) => [unitLink(x.to), prov(x.provenance)])),
      ...section('Wrapped by', (u.wrappedBy || []).map(unitLink)),
      ...impactSections(affects),
      ...section('Components', (u.components || []).map((c) => [c.displayName, h('span', { class: 'sub' }, '  ' + c.path)])),
      ...section('Interfaces', (u.interfaces || []).map((i) => [`${i.kind}: ${i.name}`, prov(i.provenance)])),
      ...entryPointGroups(u),
      ...section('Deployments', (u.deployments || []).map((x) => x.tool || JSON.stringify(x))),
      ...section('Data stores', (u.dataStores || []).map((x) => [x.name, prov(x.provenance)])),
      ...section('Shares a data store', (u.sharesDataStore || []).map((x) => [x.name + ' with ', ...(x.with || []).map((k) => [unitLink(k), ' '])])),
      ...section('Topics', (u.publishesConsumes || []).map((x) => h('span', { 'data-topic': x.name }, x.name, prov(x.provenance), configChip(x.configuration)))),
      ...section('External systems', (u.externalSystems || []).map((x) => [x.name, h('span', { class: 'sub' }, '  ' + (x.via || []).join(', ')), prov(x.provenance)])),
      (u.externalLibraries || []).length ? h('details', {}, h('summary', {}, `${u.externalLibraries.length} external libraries`), ...libraryGroups(u.externalLibraries)) : null,
      (u.requirements || []).length ? h('details', {}, h('summary', {}, `${u.requirements.length} Requirements`), h('ul', {}, u.requirements.map(requirementRow))) : null].filter(Boolean));
  }

  // ---- wiring ----
  $('tab-graph').addEventListener('click', () => { state.view = 'graph'; state.layoutKey = ''; render(); });
  $('tab-index').addEventListener('click', () => { state.view = 'index'; render(); });
  $('q').addEventListener('keydown', (e) => { const first = e.key === 'Enter' && state.view === 'graph' ? searchResults()[0] : null; if (first) place(first.key); });
  for (const id of ['q', 'f-kind', 'f-repo', 'f-domain', 'f-profile', 'f-wsprofile']) $(id).addEventListener('input', () => { state.layoutKey = ''; render(); });
  $('theme').addEventListener('input', () => { state.theme = $('theme').value; state.layoutKey = ''; render(); });
  $('impact-chip').addEventListener('click', () => { state.impactOf = null; state.layoutKey = ''; render(); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && state.selected) { state.selected = null; render(); } });

  $('fit-graph').addEventListener('click', () => { if (cy) { cy.resize(); cy.fit(undefined, 64); } });
  poll();
  setInterval(poll, POLL_MS);
})();
