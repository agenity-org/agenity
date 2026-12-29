<!--
  Dashboardws — root of the WORKSPACES ("ws") dashboard.

  LAYOUT PHILOSOPHY · OS VIRTUAL DESKTOPS
  ───────────────────────────────────────
  A WORKSPACE is a named, saved, fully-composed desktop — its own recursive
  split-tree of panes. The operator creates / names / reorders / deletes /
  duplicates workspaces and switches between them like Windows / Ubuntu
  virtual desktops. Each workspace can hold ANY mix of the 7 pane types
  (terminal / kanban / events / transcript / inspector / mesh / tasks), so
  workspaces SUBSUME the dock / grid / chat ideas as user-made arrangements.

  · STRIP — the header strip (WsStrip) shows the workspaces; '+' adds one,
    double-click / right-click renames, drag reorders. Numeric badges hint
    the Ctrl+N shortcut.
  · SWITCH — Ctrl+1..9 jump to workspace N; Ctrl+` and Ctrl+Tab cycle
    next/prev (reused muscle memory); clicking the strip also switches.
  · PERSIST — the full workspace list + active id + per-workspace focus/max
    are saved per-user to localStorage (survives reloads), seeded with 3
    editable/deletable defaults (Terminals / Board / Conversation) on first
    run.

  ONE GENERIC SPLIT-TREE — there are NO fixed roster/inspector regions. The
  whole body is a single recursive tree of GENERIC panes; agents are reached
  through a `sessions` pane (replacing the old roster). Every pane — including
  the former side regions — is uniformly drag-resizable, collapsible,
  maximizable AND content-changeable through its own content picker.

  · Pane content types: Sessions / Inspector / Terminal / Kanban / Events /
    Transcript / Mesh / Tasks / MCP Log. Click a pane to focus it; its picker
    switches what it shows.
  · Real data + live xterm — sessions/teams/memberships/events @2.5s +
    EventSource + WidgetTerminal; agentIdentity colors/icons everywhere; both
    --calm-* themes; user / sign-out menu (themed).
  · Right-click an AGENT (in a Sessions pane) → "Agent settings" (reuses v08
    AgentSettings). Right-click a TEAM → "Team settings" (reuses v08
    TeamSettings). Right-click a pane header → split/collapse/maximize/close.
  · ESC closes popups/menus/modals/overlays in priority order.
  · Settings (WsSettings) is config-only, reached from the 👤 user menu (no
    gear in the header). Font size lives there, under Appearance.

  Self-contained under components/ws/. Reuses calm/* + v08 components read-only.
  Owns its own --calm-* tokens (two full palettes) so it never collides.
-->
<script>
  import { onMount, tick, untrack } from 'svelte';
  import '@xterm/xterm/css/xterm.css';
  import WsPane from './WsPane.svelte';
  import WsStrip from './WsStrip.svelte';
  import PhoneTabs from './PhoneTabs.svelte';
  import WsTopLine from './WsTopLine.svelte';
  import WsPlan from './WsPlan.svelte';
  import WsAloud from './WsAloud.svelte';
  import Begin from '../setup/Begin.svelte';
  import { stepOfAddress } from '../../lib/setup.js';
  import WsSettings from './WsSettings.svelte';
  import WsProjects from './WsProjects.svelte';
  import AgentSettings from '../v08/AgentSettings.svelte';
  import TeamSettings from '../v08/TeamSettings.svelte';
  import AddAgent from './AddAgent.svelte';
  import { registerRoster, agentIdentity } from '../../lib/agentIdentity.js';
  import * as T from './layoutWs.js';
  import AskFirst from './AskFirst.svelte';
  import { lifecycle, question, callAgent, doing, done, keyboardTo, isStopped } from '../../lib/lifecycle.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { choose, itself, loadChats, openChat, unread, watchChats } from '../../lib/chats.svelte.js';

  let version = $state(''); // of the daemon

  // ---- fetch wrapper (idempotent; shared with every chepherd route) ----
  if (typeof window !== 'undefined' && !window.__chepherdFetchPatched) {
    window.__chepherdFetchPatched = true;
    const _origFetch = window.fetch.bind(window);
    window.fetch = (input, init) => {
      const url = typeof input === 'string' ? input : (input?.url || '');
      const api = url.startsWith('/api/') || url.startsWith('/api-v');
      if (api || url === '/healthz') {
        let tok = '';
        try { tok = localStorage.getItem('chepherd-token') || ''; } catch {}
        init = init || {};
        init.headers = new Headers(init.headers || (typeof input !== 'string' ? input.headers : undefined));
        // A sign-in gate in front answers this with 401. What does not ask for JSON it may
        // send on to a page on another host, and then the call fails without a reason.
        init.headers.set('Accept', 'application/json');
        // By this the daemon knows its own page where the browser does not say it, as an older
        // Safari behind such a gate. A page from somewhere else gets no permission to send it.
        init.headers.set('X-Agenity-Page', '1');
        if (api && tok && !init.headers.has('Authorization')) init.headers.set('Authorization', 'Bearer ' + tok);
      }
      return _origFetch(input, init);
    };
  }

  const API = '/api/v1';

  // ---- data state ----
  let sessions = $state([]);
  let teams = $state([]);
  let memberships = $state([]);
  let events = $state([]);
  let peers = $state([]);
  let tasks = $state([]);
  let selectedAgent = $state('');
  let mruFocus = $state([]);

  // ---- workspaces (the desktops) ----
  // Each: { id, name, layout }. Seeded on first run, persisted to localStorage.
  let workspaces = $state([]);
  let activeId = $state('');
  let wsFocus = $state({});   // workspaceId -> focusedLeafId
  let wsMax = $state({});     // workspaceId -> maximizedLeafId
  // Per-workspace MRU of TERMINAL leaf ids the operator has focused, newest
  // first. Used so that clicking an agent in a Sessions pane rebinds the
  // last terminal the operator actually touched — NOT an arbitrary/first one.
  // (Clicking a Sessions row moves focus to the Sessions leaf on mousedown,
  // so focusedLeafId is no longer the terminal by the time we rebind.)
  let wsTermMru = $state({}); // workspaceId -> [terminalLeafId, …]
  let persistReady = $state(false);

  let activeWs = $derived(workspaces.find((w) => w.id === activeId) || null);
  let focusedLeafId = $derived(activeWs ? (wsFocus[activeWs.id] || '') : '');
  let maximizedLeafId = $derived(activeWs ? (wsMax[activeWs.id] || '') : '');

  // ---- chrome / overlays ----
  let theme = $state('dark');
  let fontSize = $state(14);
  let showSettings = $state(''); // the section with which they open, '' when they are closed
  let showProjects = $state(false);
  let showStart = $state(false); // the conversation with a new lead, over the panes
  let addTo = $state('');              // the team that gets one more agent, '' = none
  // Whether the daemon takes a token. It says so itself on /healthz, null until then.
  // A 401 would not tell: a sign-in gate in front of a daemon without one sends it too.
  let takesToken = $state(null);
  let waits = $state('');      // why the page has not begun yet
  let needLogin = $state(false);
  let refused = $state('');    // what to do when a gate in front refuses, in the middle
  let rebuilds = $state(0);    // of the panes, after that
  let notice = $state('');
  let userMenuOpen = $state(false);
  let overflowOpen = $state(false);

  // ---- saved views (server-side, durable named snapshots) ----
  // The `workspaces` array above is the live working set (auto-persisted to
  // localStorage). A SAVED VIEW is a named snapshot of that array PUT to the
  // server (GET/PUT /api/v1/workspaces[/{name}]) so it survives a browser
  // clear + is reachable cross-device. Loading a view replaces the working
  // set + re-persists it to localStorage.
  let viewsMenuOpen = $state(false);   // the "Views" dropdown
  let savedViews = $state([]);         // [name, …] from GET /api/v1/workspaces
  let viewsBusy = $state(false);       // a save/load is in flight
  let savingView = $state(false);      // the inline "name this view" input is showing
  let saveViewName = $state('');       // bound to that input
  // Name of the saved view the operator marked as the STARTUP default (#3).
  // When set, it's loaded over the hardcoded seeds on mount.
  let defaultViewName = $state('');

  // ---- agent / team editors (reused v08, opened from context menus) ----
  let editAgent = $state(null);        // session object | null
  let editTeam = $state(null);         // team object | null
  let editTeamDelete = $state(false);  // its window opens on the question "delete?"

  // ---- responsive ----
  let narrow = $state(false);
  let tight = $state(false);
  let phoneFit = $state('');           // on a phone: the height above its keyboard
  let phoneChose = $state({});         // workspaceId -> true once a tab was tapped there

  // ---- rename + context menus ----
  let renamingId = $state('');
  let renameVal = $state('');
  let ctxMenu = $state(null);          // { x, y, items:[{label, danger?, onpick}] } | null

  function flash(msg) { notice = msg; setTimeout(() => { if (notice === msg) notice = ''; }, Math.max(2600, msg.length * 60)); }

  // ---------------- theme + font ----------------
  function applyTheme(t) {
    theme = t === 'light' ? 'light' : 'dark';
    try { document.documentElement.dataset.theme = theme; } catch {}
    try { localStorage.setItem('chepherd-theme', theme); } catch {}
  }
  function toggleTheme() { applyTheme(theme === 'dark' ? 'light' : 'dark'); }
  function applyFont(delta) {
    fontSize = Math.max(9, Math.min(22, fontSize + delta));
    try {
      document.documentElement.style.setProperty('--ws-font', fontSize + 'px');
      localStorage.setItem('chepherd-font', String(fontSize));
    } catch {}
  }

  // ---------------- data ----------------
  function getToken() { try { return localStorage.getItem('chepherd-token') || ''; } catch { return ''; } }
  function keepToken(t) { try { if (t) localStorage.setItem('chepherd-token', t); else localStorage.removeItem('chepherd-token'); } catch {} }
  const signedIn = () => takesToken === false || !!getToken();
  const SIGN_IN_AGAIN = 'You have to sign in again. Load this page again.';
  const NO_ACCESS = 'You have no access any more. Load this page again; if that does not help, ask whoever gave you access.';
  function pushMRU(name) { if (!name) return; mruFocus = [name, ...mruFocus.filter((n) => n !== name)].slice(0, 12); }

  // Two questions in a row without an answer: then what the page shows is no longer known.
  // A gate in front that refuses did answer.
  let misses = $state(0);
  let answered = 0; // when the last answer came; a question from before says nothing any more
  let silent = $derived(misses > 1 && !refused);
  let shown = $derived(silent ? sessions.map((s) => ({ ...s, unknown: true })) : sessions);
  // There are no agents: at once when the first answer says so, and later only when it lasts.
  // One that is started again can be off the list for some seconds.
  let none = $state(false);
  let noneSince = null;

  async function refresh() {
    const tok = getToken();
    const began = Date.now();
    const stop = new AbortController();
    const timer = setTimeout(() => stop.abort(), 15000);
    try {
      // The daemon itself sends nobody on here. A gate does it to renew the sign-in, and then
      // the answer comes in the end, or to its sign-in page, and that is a refusal.
      const read = async (path) => {
        const r = await fetch(API + path, { redirect: 'manual', signal: stop.signal });
        if (r.type === 'opaqueredirect') return fetch(API + path).then((on) => (on.ok ? on.json() : Promise.reject())).catch(() => Promise.reject({ status: 401 }));
        return r.status === 401 || r.status === 403 || r.status >= 502 ? Promise.reject(r) : r.json(); // 502 and up: a gate in front of nothing
      };
      const [s, t, m, ev] = await Promise.all([read('/sessions'), read('/teams'), read('/memberships'), read('/events?limit=80')]);
      misses = 0; answered = Date.now();
      if (refused) { // The gate lets in again. What it had cut off has given up, so it begins anew.
        refused = '';
        rebuilds += 1;
        startEventStream();
      }
      // A successful poll means the daemon + token are healthy again, so let a
      // previously-capped SSE reconnect (transient-outage self-heal). The
      // backoff + the needLogin/token guard in startEventStream prevent this
      // from reintroducing a tight reconnect loop.
      evRetries = 0;
      const renamed = T.newNames(sessions, s.sessions);
      const first = noneSince === null;
      sessions = s.sessions || [];
      if (sessions.length) noneSince = 0;
      else if (!noneSince) noneSince = first ? 1 : Date.now();
      none = noneSince > 0 && Date.now() - noneSince > 15000;
      if (renamed.size) {
        workspaces = workspaces.map((w) => ({ ...w, layout: T.followNames(w.layout, renamed) }));
        selectedAgent = renamed.get(selectedAgent) || selectedAgent;
      }
      registerRoster(
        [...sessions]
          .sort(T.byAge)
          .map((x) => x.name)
      );
      teams = t.teams || [];
      memberships = m.memberships || [];
      events = ev.events || [];

      if (selectedAgent && !sessions.find((x) => x.name === selectedAgent)) {
        const fb = mruFocus.find((n) => n !== selectedAgent && sessions.find((x) => x.name === n && !x.exited));
        selectedAgent = fb || '';
      }
      if (!selectedAgent && sessions.length) {
        // Only the focus. The panes get their agents from fillEmptyPanes, and one
        // that a person filled keeps its agent.
        selectedAgent = T.paneAgents(sessions)[0] || sessions.find((x) => !x.exited)?.name || '';
      }
    } catch (e) {
      // Only this poll decides that somebody has to sign in: the daemon also answers 401 for
      // a refused git token. And a 401 for a token that is replaced by now says nothing.
      if (![401, 403].includes(e?.status)) { if (began > answered) misses += 1; return; }
      misses = 0;
      if (tok !== getToken()) return;
      if (takesToken && e.status === 401) { stopLiveLoop(); needLogin = true; return; }
      refused = e.status === 401 ? SIGN_IN_AGAIN : NO_ACCESS;
      stopEventStream();
    } finally { clearTimeout(timer); }
  }

  // Lightweight pollers for mesh + tasks panes (only fetched while present).
  let hasMeshPane = $derived(workspaces.some((w) => T.leaves(w.layout).some((l) => l.widget === 'mesh')));
  let hasTasksPane = $derived(workspaces.some((w) => T.leaves(w.layout).some((l) => l.widget === 'tasks')));
  async function loadMesh() { try { const r = await fetch(`${API}/peers`); if (r.ok) { const j = await r.json(); peers = j.peers || []; } } catch {} }
  async function loadTasks() { try { const r = await fetch(`${API}/tasks`); if (r.ok) { const j = await r.json(); tasks = j.tasks || []; } } catch {} }

  let evStream = null;
  let evRetries = 0;
  let evRetryTimer = null;   // queued bounded-retry setTimeout id (so we can cancel it)
  // The person asked Agenity for somebody else: the page in front of them that shows its chat
  // opens theirs. A live conversation goes on with them, whatever is in front of the person.
  async function connects(e) {
    let to = '';
    try { to = JSON.parse(e.data).meta?.agent; } catch {}
    if (!to || !itself()) return;
    const here = itself().name, speaks = aloud.live && aloud.agent === here;
    const shows = T.hasPane(activeWs, 'chat') && document.visibilityState === 'visible' && (openChat() || here) === here;
    if (!speaks && !shows) return;
    if (speaks) aloud.goesTo(to);
    if (shows) { await loadChats(); choose(to); }
  }
  function startEventStream() {
    // No-op while signed out: a queued retry must NOT revive the stream after
    // sign-out/unmount (its `if (evStream) return` guard is null then, so it
    // would re-open and reflood). needLogin / no-token short-circuits that.
    if (needLogin || refused || !signedIn()) return;
    if (evStream) return;
    const tok = getToken();
    const q = tok ? '?token=' + encodeURIComponent(tok) : '';
    try {
      evStream = new EventSource(`${API}/events/stream${q}`);
      evStream.onopen = () => { evRetries = 0; loadChats(); }; // what came while it was not there
      evStream.addEventListener('chats', loadChats);
      evStream.addEventListener('connect', connects);
      evStream.onmessage = (e) => { // each stream begins with the last events again
        try { const ev = JSON.parse(e.data); if (!events.some((x) => x.id === ev.id)) events = [...events, ev].slice(-200); } catch {}
      };
      // BOUNDED backoff: the 2.5s poll already refreshes events, so a
      // misbehaving/expired-token SSE endpoint must NOT infinite-reconnect —
      // that floods the console + hammers the daemon. Cap at 4 tries, then
      // fall back to polling only. The retry timer id is stored so
      // stopLiveLoop() can clearTimeout it (else a queued retry fires after
      // sign-out and re-opens the stream, reviving the flood the cap kills).
      evStream.onerror = () => {
        evStream?.close(); evStream = null;
        if (evRetries < 4) { evRetries += 1; evRetryTimer = setTimeout(startEventStream, Math.min(30000, 3000 * evRetries)); }
      };
    } catch {}
  }

  // ---- live loop (single idempotent owner of polling + EventSource) ----
  // Called from BOTH onMount's token-present branch AND doLogin success, so a
  // first-run token login starts the roster/status/live-count polling without a
  // hard reload. Idempotent: re-entry while already running is a no-op.
  let pollIv = null;
  let endChats = () => {};
  function startLiveLoop() {
    if (pollIv) return;           // already running — don't double-start
    refresh();
    startEventStream();
    endChats = watchChats();
    pollIv = setInterval(refresh, 2500);
  }
  function stopLiveLoop() {
    if (pollIv) { clearInterval(pollIv); pollIv = null; }
    endChats();
    stopEventStream();
  }
  function stopEventStream() {
    if (evRetryTimer) { clearTimeout(evRetryTimer); evRetryTimer = null; }   // kill any queued SSE retry
    try { evStream?.close(); } catch {}
    evStream = null;
  }

  // ---------------- active-workspace layout helpers ----------------
  function curLayout() { return activeWs?.layout || null; }
  function setCurLayout(next) {
    if (!activeWs) return;
    workspaces = workspaces.map((w) => (w.id === activeWs.id ? { ...w, layout: next } : w));
  }
  function setFocusedLeaf(id) {
    if (!activeWs) return;
    wsFocus = { ...wsFocus, [activeWs.id]: id };
    // If a TERMINAL leaf just got focus, remember it as most-recent for this
    // workspace so a later Sessions-row click rebinds THIS terminal.
    const leaf = T.findLeaf(activeWs.layout, id);
    if (leaf?.widget === 'terminal') { pushTermMru(activeWs.id, id); pushMRU(leaf.config?.agent); }
  }
  function setMaxLeaf(id) { if (activeWs) wsMax = { ...wsMax, [activeWs.id]: id }; }

  function pushTermMru(wsId, leafId) {
    if (!wsId || !leafId) return;
    const prev = wsTermMru[wsId] || [];
    wsTermMru = { ...wsTermMru, [wsId]: [leafId, ...prev.filter((x) => x !== leafId)].slice(0, 12) };
  }
  // Resolve the terminal leaf a Sessions-click should rebind, in priority:
  //   1. the currently-focused leaf IF it is itself a terminal;
  //   2. else the most-recently-focused terminal leaf that still exists;
  //   3. else the first terminal in the tree.
  // Returns '' when the workspace has no terminal pane at all.
  function mruTerminalLeafId(layout, focusedId) {
    const focused = T.findLeaf(layout, focusedId);
    if (focused && focused.widget === 'terminal') return focused.id;
    const mru = activeWs ? (wsTermMru[activeWs.id] || []) : [];
    for (const id of mru) {
      const l = T.findLeaf(layout, id);
      if (l && l.widget === 'terminal') return l.id;
    }
    return firstTerminalLeafId(layout);
  }

  function firstTerminalLeafId(layout) { const tl = T.leaves(layout).find((l) => l.widget === 'terminal'); return tl ? tl.id : ''; }
  function ensureFocusedLeaf(layout) { const all = T.leaves(layout); if (!all.find((l) => l.id === focusedLeafId)) setFocusedLeaf(all[0]?.id || ''); }

  // ---- DYNAMIC count-driven terminal region in the Work view (#4) ----
  // The Work seed's centre column is an AUTO-managed region (its parent split
  // carries autoRegion==='work', see layoutWs). The dashboard reactively
  // rebuilds that region into a balanced grid of up-to-4 live, non-shepherd
  // agent terminals — ONE pane per live agent, capped at 4 VISIBLE — as the
  // roster changes:  0 agents → 1 empty "no agent yet" pane; 1→1; 2→2; 3→3;
  // 4→4. With >4 agents the grid still shows 4 panes but a compact SELECTOR
  // (rendered over the canvas, see AUTO-SELECTOR below) lets the operator
  // choose WHICH 4 occupy the panes, so no agent is ever unreachable; the
  // default selection is the first 4 by spawn order. Each pane is auto-bound
  // to a distinct agent. The instant the operator manually edits the Work
  // layout (split / close / rebind / change a pane's widget) we set the
  // per-workspace `workManual` flag and stop touching the region, so we never
  // clobber their arrangement. The Sessions (left) and Details (right) rails
  // are OUTSIDE the region and are never auto-managed.
  //
  // Team scoping: the roster is every live non-shepherd agent. In the common
  // single-team deployment that IS "the team's agents"; multi-team operators
  // keep cross-team visibility (filtering to one team here would HIDE peers
  // and regress that case). The selector reaches all of them regardless.

  // MAX_TERMINAL_PANES — the hard cap on simultaneously-visible auto terminals.
  // 1→full pane, 2→split, 3→one-over-pair, 4→2×2 (see layoutWs.gridOf). Beyond
  // this the auto-selector swaps agents through the same 4 panes.
  const MAX_TERMINAL_PANES = 4;

  // The ≤4 agent names that should currently occupy a workspace's auto-region
  // panes, derived from the full roster and the operator's per-workspace
  // visible selection (wsVisibleAgents). Pure: prunes selections whose agent
  // has gone away, preserves the surviving selection order, then BACKFILLS from
  // the front of the roster (spawn order) up to the cap. With ≤4 agents this is
  // just the whole roster (no selector shown). With >4 it is the chosen subset,
  // defaulting to the first 4 on first run.
  function visibleAgentsFor(wsId, roster) {
    if (roster.length <= MAX_TERMINAL_PANES) return roster.slice();
    const chosen = (wsVisibleAgents[wsId] || []).filter((n) => roster.includes(n));
    const out = chosen.slice(0, MAX_TERMINAL_PANES);
    for (const n of roster) {
      if (out.length >= MAX_TERMINAL_PANES) break;
      if (!out.includes(n)) out.push(n);   // backfill first-by-spawn-order
    }
    return out;
  }

  // Per-workspace selection of which agents occupy the ≤4 auto panes when the
  // roster exceeds MAX_TERMINAL_PANES. Empty / unset → default (first N by
  // spawn order, via visibleAgentsFor's backfill). { workspaceId -> [name,…] }.
  let wsVisibleAgents = $state({});

  // The ordered list of agent names currently bound in a region subtree (its
  // terminal leaves, left-to-right / top-to-bottom). Used to detect whether the
  // region already matches the desired roster so we only rebuild on a real
  // change (avoids churning node ids — and the operator's focus — every poll).
  function regionAgentNames(node) {
    return T.leaves(node).filter((l) => l.widget === 'terminal').map((l) => l.config?.agent || '');
  }

  // Mark a workspace's Work region as operator-managed: stop auto-filling it.
  // Idempotent. Called from every explicit layout-editing handler below.
  function markWorkManual(wsId) {
    if (!wsId) return;
    const w = workspaces.find((x) => x.id === wsId);
    if (!w || w.workManual) return;
    if (!T.findAutoRegionSplit(w.layout)) return;   // nothing auto-managed here
    workspaces = workspaces.map((x) => (x.id === wsId ? { ...x, workManual: true } : x));
  }

  // Reactively reconcile every auto-region with the live roster. Builds the
  // balanced grid for max(1, count≤4) agents and grafts it into the region's
  // `a` child — but ONLY when the bound set actually differs, and never on a
  // workspace the operator has taken manual control of.
  function syncAutoTerminalRegions() {
    if (!persistReady) return;
    const roster = workRoster;                      // full live roster (uncapped)
    for (const w of workspaces) {
      if (w.workManual) continue;                   // operator owns this layout
      const region = T.findAutoRegionSplit(w.layout);
      if (!region) continue;                        // not a Work-style desktop
      const have = regionAgentNames(region.a);
      const want = visibleAgentsFor(w.id, roster);  // ≤4 chosen/default agents
      // Already in sync (same count + same bindings, in order)? Skip — don't
      // churn ids/focus. The empty case: have===[''] (one unbound terminal),
      // want===[] → rebuild to one empty pane only if not already a lone empty.
      const wantBound = want;                       // bound terminals we want
      const haveBound = have.filter(Boolean);       // currently-bound terminals
      const sameCount = (want.length ? want.length : 1) === have.length;
      const sameBindings = wantBound.length === haveBound.length
        && wantBound.every((n, i) => n === haveBound[i]);
      if (sameCount && sameBindings) continue;
      const grid = T.gridOf(want.map((n) => ({ agent: n })));   // [] → one empty pane
      const nextLayout = T.setAutoRegionChild(w.layout, grid);
      workspaces = workspaces.map((x) => (x.id === w.id ? { ...x, layout: nextLayout } : x));
      // Keep focus valid: if the focused leaf vanished in the rebuild, move
      // focus to the first terminal of the fresh grid.
      // The same agent keeps it, if a pane still shows him.
      const focused = wsFocus[w.id];
      if (!focused || !T.findLeaf(nextLayout, focused)) {
        const firstTermId = terminalOf(nextLayout, T.findLeaf(w.layout, focused)?.config?.agent) || firstTerminalLeafId(nextLayout);
        if (firstTermId) { wsFocus = { ...wsFocus, [w.id]: firstTermId }; pushTermMru(w.id, firstTermId); }
      }
    }
  }

  // Everywhere else a terminal pane that shows nobody gets the first agent there
  // is, and keeps it.
  function fillEmptyPanes() {
    const [first] = workRoster;
    if (!first || !activeWs) return;
    let layout = activeWs.layout;
    for (const l of T.leaves(layout)) {
      if (l.widget === 'terminal' && !l.config?.agent) layout = T.setLeafConfig(layout, l.id, { agent: first });
    }
    if (layout !== activeWs.layout) setCurLayout(layout);
  }

  // ---- AUTO-SELECTOR (roster > 4) ----------------------------------------
  // When the active workspace is an AUTO-managed terminal desktop (not taken
  // manual) AND the live roster exceeds MAX_TERMINAL_PANES, we render a compact
  // selector strip over the canvas (see the BODY markup) so EVERY agent stays
  // reachable through the ≤4 panes. The selector is purely a view over the
  // auto-region — it does NOT mark the workspace manual.

  // Full live roster (reactive). Drives the grid sync, the empty panes and the
  // selector. NOT capped: visibleAgentsFor caps it for each workspace, so the
  // selector can reach every agent.
  let workRoster = $derived(T.paneAgents(sessions));
  // True when the active desktop auto-manages terminals and we have overflow.
  let showAgentSelector = $derived(
    !!activeWs && !activeWs.workManual
    && !!T.findAutoRegionSplit(activeWs.layout)
    && workRoster.length > MAX_TERMINAL_PANES
  );
  // The ≤4 currently-visible agents on the active desktop (for chip highlight).
  let visibleAgents = $derived(activeWs ? visibleAgentsFor(activeWs.id, workRoster) : []);

  // terminalOf is the pane that shows this agent already, or ''.
  function terminalOf(layout, name) {
    return (name && T.leaves(layout).find((l) => l.widget === 'terminal' && l.config?.agent === name)?.id) || '';
  }

  // showInstead gives the agent the pane of the one used longest ago. The other
  // panes stay as they are, and the desktop goes on filling itself.
  function showInstead(name) {
    const wsId = activeWs.id;
    const cur = visibleAgentsFor(wsId, workRoster);
    const used = (n) => { const i = mruFocus.indexOf(n); return i < 0 ? Infinity : i; };
    const old = cur.reduce((a, b) => (used(b) > used(a) ? b : a));
    const pane = terminalOf(activeWs.layout, old);
    if (!pane) return false;
    wsVisibleAgents = { ...wsVisibleAgents, [wsId]: cur.map((n) => (n === old ? name : n)) };
    setCurLayout(T.setLeafConfig(activeWs.layout, pane, { agent: name }));
    showPane(pane);
    flash(`${name} is shown in place of ${old}`);
    return true;
  }
  function showPane(id) {
    setFocusedLeaf(id);
    if (maximizedLeafId) setMaxLeaf(id);   // one pane fills the desktop: now this one
  }

  function selectAgent(name) {
    selectedAgent = name;
    // The Chat and the page of a project have no terminals. The desktop that has some shows the agent.
    if (activeWs && !T.hasPane(activeWs, 'terminal')) {
      const work = workspaces.find((w) => terminalOf(w.layout, name)) || workspaces.find((w) => T.hasPane(w, 'terminal'));
      if (work) { selectWorkspace(work.id); tick().then(() => selectAgent(name)); return; }
    }
    const pane = activeWs && terminalOf(activeWs.layout, name);
    const swapped = !pane && showAgentSelector && workRoster.includes(name) && showInstead(name);
    pushMRU(name);
    if (pane) showPane(pane);
    if (pane || swapped) return;
    // A stopped agent has nothing to show in a pane, and takes none from one that works.
    if (isStopped(sessions.find((s) => s.name === name))) { flash(`${name} is stopped. Choose Start in its menu to go on.`); return; }
    // Clicking a Sessions row to (re)bind a terminal is a manual override of
    // the auto-managed region → stop auto-filling this Work view (#4).
    markWorkManual(activeWs?.id);
    bindFocusedTerminal(name, true);
  }

  // Clicking an agent (in a Sessions pane) binds it to a terminal:
  //   1. if the focused pane IS a terminal → rebind THAT exact leaf;
  //   2. else the most-recently-focused terminal leaf (MRU) → rebind it;
  //   3. else the first terminal in the tree → rebind it;
  //   4. else split a NEW terminal off the focused pane (never clobber a
  //      Sessions / inspector / kanban pane by converting it).
  // Note: a Sessions-row click moves focus to the Sessions leaf on mousedown,
  // so by the time we land here focusedLeafId is the Sessions pane, NOT the
  // terminal the operator last touched — hence the MRU lookup in (2). Without
  // it we'd fall through to firstTerminalLeafId and rebind an arbitrary
  // terminal (the reported multi-terminal mis-bind bug).
  function bindFocusedTerminal(name, flashIt) {
    if (!activeWs) return;
    let layout = activeWs.layout;
    ensureFocusedLeaf(layout);
    const fid = wsFocus[activeWs.id] || T.leaves(layout)[0]?.id || '';

    let targetId = mruTerminalLeafId(layout, fid);
    if (targetId) {
      layout = T.setLeafConfig(layout, targetId, { agent: name });
      wsFocus = { ...wsFocus, [activeWs.id]: targetId };
      pushTermMru(activeWs.id, targetId);
      if (flashIt) flash(`Focus → ${name}`);
    } else {
      // No terminal anywhere — split a new one off the focused pane so the
      // Sessions list (or whatever is focused) is preserved.
      const base = fid || T.leaves(layout)[0]?.id;
      if (base) {
        const { tree, newId } = T.splitLeaf(layout, base, 'h', 'terminal', { agent: name });
        layout = tree;
        wsFocus = { ...wsFocus, [activeWs.id]: newId };
        pushTermMru(activeWs.id, newId);
      } else {
        layout = T.leaf('terminal', { agent: name });
        const onlyId = T.leaves(layout)[0].id;
        wsFocus = { ...wsFocus, [activeWs.id]: onlyId };
        pushTermMru(activeWs.id, onlyId);
      }
      if (flashIt) flash(`Opened ${name}`);
    }
    workspaces = workspaces.map((w) => (w.id === activeWs.id ? { ...w, layout } : w));
  }

  function openAgentInNewPane(name) {
    if (!activeWs) return;
    markWorkManual(activeWs.id);   // explicit new pane = manual layout (#4)
    let layout = activeWs.layout;
    const base = wsFocus[activeWs.id] || T.leaves(layout)[0]?.id;
    if (!base) {
      layout = T.leaf('terminal', { agent: name });
      wsFocus = { ...wsFocus, [activeWs.id]: T.leaves(layout)[0].id };
    } else {
      const { tree, newId } = T.splitLeaf(layout, base, 'h', 'terminal', { agent: name });
      layout = tree;
      wsFocus = { ...wsFocus, [activeWs.id]: newId };
    }
    workspaces = workspaces.map((w) => (w.id === activeWs.id ? { ...w, layout } : w));
    selectedAgent = name; pushMRU(name);
    flash(`Opened ${name} in a new pane`);
  }

  // pane operations (active workspace)
  function onFocusLeaf(id) {
    setFocusedLeaf(id);
    const leaf = T.findLeaf(curLayout(), id);
    if (leaf?.widget === 'terminal' && leaf.config?.agent) { selectedAgent = leaf.config.agent; pushMRU(selectedAgent); }
  }
  function onSetRatio(splitId, ratio) { setCurLayout(T.setSplitRatio(curLayout(), splitId, ratio)); }
  function onSetFixed(splitId, px) { setCurLayout(T.setSplitFixedPx(curLayout(), splitId, px)); }
  function onSplit(leafId, dir) {
    markWorkManual(activeWs?.id);   // manual split → stop auto-managing (#4)
    const cur = T.findLeaf(curLayout(), leafId);
    const cfg = cur?.widget === 'terminal' ? { agent: cur.config?.agent || selectedAgent } : {};
    const { tree, newId } = T.splitLeaf(curLayout(), leafId, dir, 'terminal', cfg);
    setCurLayout(tree); setFocusedLeaf(newId);
  }
  function onCloseLeaf(leafId) {
    if (T.countLeaves(curLayout()) <= 1) { flash('At least one pane stays open'); return; }
    markWorkManual(activeWs?.id);   // manual close → stop auto-managing (#4)
    if (maximizedLeafId === leafId) setMaxLeaf('');
    const next = T.removeLeaf(curLayout(), leafId);
    setCurLayout(next);
    if (!T.findLeaf(next, focusedLeafId)) setFocusedLeaf(T.leaves(next)[0]?.id || '');
  }
  function onSetAgent(leafId, name) {
    markWorkManual(activeWs?.id);   // manual rebind → stop auto-managing (#4)
    setCurLayout(T.setLeafConfig(curLayout(), leafId, { agent: name }));
    setFocusedLeaf(leafId); selectedAgent = name; pushMRU(name);
  }
  function onSetWidget(leafId, widget) {
    markWorkManual(activeWs?.id);   // manual widget change → stop auto-managing (#4)
    const cfg = widget === 'terminal' ? { agent: selectedAgent } : {};
    setCurLayout(T.setLeafWidget(curLayout(), leafId, widget, cfg));
    setFocusedLeaf(leafId);
  }
  function onMaximizeLeaf(leafId) {
    const wasMax = maximizedLeafId === leafId;
    setMaxLeaf(wasMax ? '' : leafId);
    if (!wasMax) setFocusedLeaf(leafId);
  }
  function onCollapseLeaf(leafId) {
    const layout = curLayout();
    const p = T.parentOf(layout, leafId);
    if (!p) { flash('Single pane — nothing to collapse'); return; }
    const small = T.collapsedSide(p.split);
    const isCollapsed = small === p.side;
    setCurLayout(T.collapseLeaf(layout, leafId, !isCollapsed));
  }

  let focusedSession = $derived(shown.find((s) => s.name === selectedAgent) || null);

  // ---------------- workspace operations ----------------
  function selectWorkspace(id) { activeId = id; }
  function selectWorkspaceByIndex(i) { if (i >= 0 && i < workspaces.length) activeId = workspaces[i].id; }
  function cycleWorkspace(delta) {
    if (workspaces.length < 2) return;
    const idx = workspaces.findIndex((w) => w.id === activeId);
    const next = (idx + delta + workspaces.length) % workspaces.length;
    activeId = workspaces[next].id;
  }
  function addWorkspace() {
    const w = { id: T.nextId('ws'), name: `Workspace ${workspaces.length + 1}`, layout: T.defaultLayout() };
    workspaces = [...workspaces, w];
    wsFocus = { ...wsFocus, [w.id]: T.leaves(w.layout)[0]?.id || '' };
    activeId = w.id;
    flash(`Added “${w.name}”`);
  }
  function duplicateWorkspace(id) {
    const src = workspaces.find((w) => w.id === id);
    if (!src) return;
    const layout = T.cloneTreeFreshIds(src.layout); // deep clone with FRESH node ids
    const w = { id: T.nextId('ws'), name: `${src.name} copy`, layout };
    const idx = workspaces.findIndex((x) => x.id === id);
    workspaces = [...workspaces.slice(0, idx + 1), w, ...workspaces.slice(idx + 1)];
    wsFocus = { ...wsFocus, [w.id]: T.leaves(w.layout)[0]?.id || '' };
    activeId = w.id;
    flash(`Duplicated “${src.name}”`);
  }
  function deleteWorkspace(id) {
    if (workspaces.length <= 1) { flash('Keep at least one workspace'); return; }
    const idx = workspaces.findIndex((w) => w.id === id);
    workspaces = workspaces.filter((w) => w.id !== id);
    const { [id]: _f, ...rf } = wsFocus; wsFocus = rf;
    const { [id]: _m, ...rm } = wsMax; wsMax = rm;
    if (activeId === id) activeId = (workspaces[idx] || workspaces[idx - 1] || workspaces[0]).id;
  }
  function moveWorkspace(id, delta) {
    const idx = workspaces.findIndex((w) => w.id === id);
    const to = idx + delta;
    if (idx < 0 || to < 0 || to >= workspaces.length) return;
    const arr = [...workspaces];
    const [it] = arr.splice(idx, 1);
    arr.splice(to, 0, it);
    workspaces = arr;
  }
  function reorderWorkspace(from, to) {
    if (from < 0 || to < 0 || from >= workspaces.length || to >= workspaces.length) return;
    const arr = [...workspaces];
    const [it] = arr.splice(from, 1);
    arr.splice(to, 0, it);
    workspaces = arr;
  }
  function startRename(id) {
    const w = workspaces.find((x) => x.id === id);
    if (!w) return;
    renamingId = id; renameVal = w.name;
  }
  function commitRename() {
    if (!renamingId) return;
    const v = renameVal.trim() || (workspaces.find((w) => w.id === renamingId)?.name || 'Workspace');
    workspaces = workspaces.map((w) => (w.id === renamingId ? { ...w, name: v } : w));
    renamingId = ''; renameVal = '';
  }
  function cancelRename() { renamingId = ''; renameVal = ''; }

  // ---------------- saved views (server-side, durable) ----------------
  // Snapshot the live `workspaces` array (the full set) so the server stores
  // exactly what loadWorkspaces consumes — same {id,name,layout} shape.
  function viewSnapshot() {
    return workspaces.map((w) => ({ id: w.id, name: w.name, layout: w.layout, ...(w.workManual ? { workManual: true } : {}) }));
  }
  async function loadSavedViewNames() {
    try {
      const r = await fetch(`${API}/workspaces`);
      if (!r.ok) { savedViews = []; return; }
      const j = await r.json();
      savedViews = Array.isArray(j.workspaces) ? j.workspaces : [];
    } catch { savedViews = []; }
  }
  function beginSaveView() {
    // Default the name to the active workspace's, so a one-tap save is sane.
    saveViewName = (activeWs?.name || `View ${savedViews.length + 1}`);
    savingView = true;
  }
  function cancelSaveView() { savingView = false; saveViewName = ''; }
  async function commitSaveView() {
    const name = (saveViewName || '').trim();
    if (!name) { flash('Name the view first'); return; }
    viewsBusy = true;
    try {
      const r = await fetch(`${API}/workspaces/${encodeURIComponent(name)}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(viewSnapshot()),
      });
      if (!r.ok) { flash(`Save failed (${r.status})`); return; }
      flash(`Saved view “${name}”`);
      savingView = false; saveViewName = '';
      await loadSavedViewNames();
    } catch (e) {
      flash('Save failed');
    } finally {
      viewsBusy = false;
    }
  }
  async function loadSavedView(name) {
    viewsBusy = true;
    try {
      const r = await fetch(`${API}/workspaces/${encodeURIComponent(name)}`);
      if (!r.ok) { flash(`Load failed (${r.status})`); return; }
      const blob = await r.json();
      const next = T.sanitizeWorkspaceList(blob);
      if (!next || !next.length) { flash('View is empty / unreadable'); return; }
      // Replace the working set, reseed per-workspace focus, persist locally.
      workspaces = next;
      const focusSeed = {};
      for (const w of workspaces) focusSeed[w.id] = T.leaves(w.layout)[0]?.id || '';
      wsFocus = focusSeed;
      wsMax = {};
      activeId = workspaces[0].id;
      T.saveWorkspaces(viewSnapshot());
      T.saveActiveId(activeId);
      viewsMenuOpen = false;
      flash(`Loaded view “${name}”`);
    } catch (e) {
      flash('Load failed');
    } finally {
      viewsBusy = false;
    }
  }
  // Load the starred default view as the startup working set (#3). Async +
  // best-effort: needs a token, so it silently no-ops while signed out (the
  // seeds remain). Doesn't flash on failure — startup should be quiet.
  async function applyDefaultViewOnStartup(name) {
    if (!signedIn()) return;
    try {
      const r = await fetch(`${API}/workspaces/${encodeURIComponent(name)}`);
      if (!r.ok) return;
      const blob = await r.json();
      const next = T.sanitizeWorkspaceList(blob);
      if (!next || !next.length) return;
      workspaces = next;
      const focusSeed = {};
      for (const w of workspaces) focusSeed[w.id] = T.leaves(w.layout)[0]?.id || '';
      wsFocus = focusSeed;
      wsMax = {};
      activeId = workspaces[0].id;
      T.saveWorkspaces(viewSnapshot());
      T.saveActiveId(activeId);
    } catch {}
  }

  // For a GENUINELY-NEW user (no v6 local store) with no starred local default,
  // adopt the operator's server-saved "Default" view as the initial working set
  // instead of the hardcoded canonical seed. The pre-v6 "Default" blob carries
  // no autoRegion marker, so each workspace is mapped through retrofitAutoRegion
  // to re-enable count-driven terminal grids (the Terminal tab becomes the
  // managed grid; mixed tabs like Work keep their single bound terminal).
  //
  // SAFETY — never clobbers an existing arrangement:
  //   * caller only invokes this when T.loadWorkspaces() returned null/empty
  //     (no v6 store ⇒ genuinely new), and
  //   * we re-check at apply time that no v6 store appeared meanwhile, and
  //   * we only replace the interim SEED — if the operator already edited the
  //     interim seed (workManual on any ws, or a v6 store now exists) we bail.
  // On fetch failure / 404 / invalid blob the interim canonical seed stays.
  async function applyServerDefaultForNewUser() {
    if (!signedIn()) return;
    try {
      const r = await fetch(`${API}/workspaces/Default`);
      if (!r.ok) return;                      // 404 / error → keep canonical seed
      const blob = await r.json();
      const sanitized = T.sanitizeWorkspaceList(blob);
      if (!sanitized || !sanitized.length) return;   // invalid → keep seed
      // Re-confirm still a new user: a v6 store appearing (or the operator
      // having taken manual control of the interim seed) means do NOT overwrite.
      if (T.loadWorkspaces()) return;
      if (workspaces.some((w) => w.workManual)) return;
      const next = T.withNewTabs(sanitized.map((w) => ({ ...w, layout: T.retrofitAutoRegion(w.layout) })), true);
      workspaces = next;
      const focusSeed = {};
      for (const w of workspaces) focusSeed[w.id] = T.leaves(w.layout)[0]?.id || '';
      wsFocus = focusSeed;
      wsMax = {};
      activeId = workspaces[0].id;
      T.saveWorkspaces(viewSnapshot());       // persist so it sticks (now a v6 store)
      T.saveActiveId(activeId);
    } catch {}
  }

  function toggleViewsMenu(e) {
    e.stopPropagation();
    closeAllMenus();
    viewsMenuOpen = !viewsMenuOpen;
    if (viewsMenuOpen) { savingView = false; saveViewName = ''; loadSavedViewNames(); }
  }
  // Mark (or unmark) a saved view as the STARTUP default (#3). Persisted so a
  // reload honours it over the hardcoded seeds. Toggling the current default
  // off reverts startup to the seeds.
  function setDefaultView(name) {
    defaultViewName = (defaultViewName === name) ? '' : name;
    T.saveDefaultViewName(defaultViewName);
    flash(defaultViewName ? `“${name}” is now your default view` : 'Default view cleared');
  }

  // ---------------- agent / team editors (reuse v08 modals) ----------------
  function openAgentSettings(name) {
    const s = sessions.find((x) => x.name === name);
    if (!s) { flash(`No session “${name}”`); return; }
    closeAllMenus();
    editTeam = null;
    editAgent = s;
  }
  // addAgentTo opens the sheet for one more agent in a team.
  function addAgentTo(teamName) {
    closeAllMenus();
    editTeam = null;
    addTo = teamName;
  }
  function openTeamSettings(teamName, askDelete = false) {
    const t = teams.find((x) => (x.name || x) === teamName) || { name: teamName, topology: 'hub' };
    closeAllMenus();
    editAgent = null;
    editTeamDelete = askDelete;
    editTeam = t;
  }
  let editTeamMembers = $derived(
    editTeam ? memberships.filter((m) => (m.team || m.team_name) === editTeam.name) : []
  );

  // ---------------- login ----------------
  let loginInput = $state('');
  let loginError = $state('');
  // Reads what comes in time. The address of the page can hold the token, so no call sends it along.
  async function readWithin(limit, path, headers) {
    const stop = new AbortController();
    const timer = setTimeout(() => stop.abort(), limit);
    try {
      const r = await fetch(path, { headers, signal: stop.signal, referrerPolicy: 'no-referrer' });
      if (!r.ok) throw r;
      return await r.json();
    } finally { clearTimeout(timer); }
  }
  // Asks the daemon how it checks who asks. It fails also when something in front answers in
  // its place: a gate with 401, the others without a profile.
  async function askAuth(limit) {
    const h = await readWithin(limit, '/healthz');
    const { auth } = h.profile;
    version = (h.version || '').replace(/^(?=\d)/, 'v');
    return auth;
  }
  // Keeps a token when the daemon takes it. Otherwise it returns what is wrong.
  async function keepIfTaken(limit, t) {
    let headers;
    try { headers = new Headers({ Authorization: 'Bearer ' + t }); } catch { return 'token rejected'; } // no header can hold it
    try { await readWithin(limit, `${API}/sessions`, headers); } catch (e) {
      if (e?.status === 401) return 'token rejected';
      throw e;
    }
    keepToken(t);
    return getToken() === t ? '' : 'This browser keeps no data for this page, so you cannot sign in.';
  }
  async function doLogin() {
    const t = loginInput.trim();
    if (!t) { loginError = 'paste the sign-in token'; return; }
    try {
      takesToken = (await askAuth(30_000)) !== 'none'; // it can run in the other mode by now
      loginError = takesToken ? await keepIfTaken(30_000, t) : '';
    } catch (e) { loginError = e?.status === 401 ? SIGN_IN_AGAIN : 'Agenity does not answer. Try again.'; return; }
    if (loginError || !takesToken) keepToken('');
    if (loginError) return;
    needLogin = false; loginInput = '';
    startLiveLoop();
    // First-run login with a starred default view but no local layout yet:
    // apply it now that we have a token (#3). With no starred default and still
    // no v6 store (genuinely-new user), adopt the operator's server "Default"
    // view (retrofitted) over the interim canonical seed installed at mount.
    if (!T.loadWorkspaces()) {
      if (defaultViewName) applyDefaultViewOnStartup(defaultViewName);
      else applyServerDefaultForNewUser();
    }
  }
  function signOut() {
    userMenuOpen = false;
    keepToken('');
    stopLiveLoop();
    needLogin = true;
  }

  // ---------------- context menus (#6) ----------------
  function openWsMenu(w, x, y) {
    closeAllMenus();
    const idx = workspaces.findIndex((x2) => x2.id === w.id);
    ctxMenu = {
      x, y,
      items: [
        { label: 'Rename', onpick: () => startRename(w.id) },
        { label: 'Duplicate', onpick: () => duplicateWorkspace(w.id) },
        { label: 'Move left', disabled: idx <= 0, onpick: () => moveWorkspace(w.id, -1) },
        { label: 'Move right', disabled: idx >= workspaces.length - 1, onpick: () => moveWorkspace(w.id, 1) },
        { label: 'Delete', danger: true, disabled: workspaces.length <= 1, onpick: () => deleteWorkspace(w.id) },
      ],
    };
  }
  function openPaneMenu(leafId, x, y) {
    closeAllMenus();
    setFocusedLeaf(leafId);
    const isMax = maximizedLeafId === leafId;
    const canCollapse = !!T.parentOf(curLayout(), leafId);
    const canClose = T.countLeaves(curLayout()) > 1;
    ctxMenu = {
      x, y,
      items: [
        { label: 'Split right', onpick: () => onSplit(leafId, 'h') },
        { label: 'Split down', onpick: () => onSplit(leafId, 'v') },
        { label: canCollapse ? 'Collapse / expand' : 'Collapse (needs a split)', disabled: !canCollapse, onpick: () => onCollapseLeaf(leafId) },
        { label: isMax ? 'Restore pane' : 'Maximize pane', onpick: () => onMaximizeLeaf(leafId) },
        { label: 'Close pane', danger: true, disabled: !canClose, onpick: () => onCloseLeaf(leafId) },
      ],
    };
  }
  // Right-click an AGENT row (in any Sessions pane): what can be done with the agent,
  // the same as in its Details (lib/lifecycle.js), and its settings.
  let asking = $state(null);    // { title, text, yes, danger?, onyes }: a question that stands open

  async function agentLifecycle(name, kind) {
    if (kind !== 'stop' && kind !== 'delete') keyboardTo(name);
    notice = doing(kind, name);
    flash((await callAgent(name, kind)) || done(kind, name));
    refresh();
  }

  function openAgentMenu(name, x, y) {
    closeAllMenus();
    const s = sessions.find((x2) => x2.name === name);
    const pick = (kind) => {
      const q = question(kind, s);
      if (q) asking = { ...q, onyes: () => { asking = null; agentLifecycle(name, kind); } };
      else agentLifecycle(name, kind);
    };
    ctxMenu = {
      x, y,
      items: [
        ...lifecycle(s).map((it) => ({ ...it, onpick: () => pick(it.kind) })),
        { label: 'Agent settings', onpick: () => openAgentSettings(name) },
        ...(s?.team ? [{ label: 'Team settings', onpick: () => openTeamSettings(s.team) }] : []),
      ],
    };
  }
  // Right-click a TEAM label (in any Sessions pane) → Team settings (#11).
  function openTeamMenu(teamName, x, y) {
    closeAllMenus();
    ctxMenu = {
      x, y,
      items: [
        { label: 'Add an agent', onpick: () => addAgentTo(teamName) },
        { label: 'Team settings', onpick: () => openTeamSettings(teamName) },
        ...(teamName !== 'default' && teams.some((t) => (t.name || t) === teamName)
          ? [{ label: 'Delete team', danger: true, onpick: () => openTeamSettings(teamName, true) }] : []),
      ],
    };
  }
  function pickCtx(item) {
    if (item.disabled) return;
    ctxMenu = null;
    item.onpick();
  }
  function closeAllMenus() { userMenuOpen = false; overflowOpen = false; viewsMenuOpen = false; ctxMenu = null; }

  // ---------------- keyboard (#switch + #6) ----------------
  function onKey(e) {
    // Workspace switching shortcuts (Ctrl, not when typing in an input).
    const typing = e.target && /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName || '') || e.target?.isContentEditable;
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !typing) {
      if (e.key >= '1' && e.key <= '9') { e.preventDefault(); selectWorkspaceByIndex(Number(e.key) - 1); return; }
      if (e.key === '`') { e.preventDefault(); cycleWorkspace(1); return; }
      if (e.key === 'Tab') { e.preventDefault(); cycleWorkspace(e.shiftKey ? -1 : 1); return; }
    }
    // #5 — Ctrl+Alt+Arrow moves focus to the SPATIAL neighbour pane in that
    // direction within the active workspace. Distinct keychord from the
    // Ctrl+1..9 / Ctrl+` workspace switching above (those exclude Alt).
    if ((e.ctrlKey || e.metaKey) && e.altKey && !typing) {
      const dir = { ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down' }[e.key];
      if (dir) { e.preventDefault(); focusNeighborPane(dir); return; }
    }
    if (e.key !== 'Escape') return;
    // ESC priority order: menus → modals → rename → maximize.
    if (ctxMenu) { ctxMenu = null; return; }
    if (editAgent) { editAgent = null; return; }
    if (editTeam) { editTeam = null; return; }
    if (addTo) { onAdded(); return; }
    if (showStart) { showStart = false; return; }
    if (showSettings) { showSettings = ''; return; }
    if (savingView) { cancelSaveView(); return; }
    if (userMenuOpen || overflowOpen || viewsMenuOpen) { closeAllMenus(); return; }
    if (renamingId) { cancelRename(); return; }
    if (maximizedLeafId) { setMaxLeaf(''); return; }
  }
  // #5 — spatial pane navigation. Move focus to the nearest pane whose centre
  // lies in the requested direction from the currently-focused pane, using the
  // RENDERED bounding rects of the .leaf[data-leaf-id] elements in the active
  // workspace's canvas. Picks the candidate that's (a) on the correct side and
  // (b) closest in primary axis, then closest in the perpendicular axis — the
  // standard spatial-navigation tie-break. No-op when there's no neighbour.
  function focusNeighborPane(dir) {
    if (!activeWs) return;
    let nodes = [];
    try {
      const root = document.querySelector('.stage-grid');
      if (!root) return;
      nodes = Array.from(root.querySelectorAll('.leaf[data-leaf-id]'));
    } catch { return; }
    if (nodes.length < 2) return;

    const validIds = new Set(T.leaves(activeWs.layout).map((l) => l.id));
    const rects = nodes
      .map((el) => ({ id: el.getAttribute('data-leaf-id'), r: el.getBoundingClientRect() }))
      .filter((x) => x.id && validIds.has(x.id) && x.r.width > 0 && x.r.height > 0);
    if (rects.length < 2) return;

    const curId = focusedLeafId || rects[0].id;
    const cur = rects.find((x) => x.id === curId) || rects[0];
    const cr = cur.r;

    // Edge-based spatial selection (robust to panes of differing extents, e.g.
    // a full-height Sessions rail beside half-height terminals): a candidate is
    // "in direction" when its leading edge is strictly beyond the current
    // pane's edge in that axis. Score = gap along the travel axis (primary) +
    // perpendicular SEPARATION (0 when the rects overlap on the perp axis, so
    // aligned neighbours always beat diagonal ones) lightly weighted.
    const sep = (aMin, aMax, bMin, bMax) => (bMin > aMax ? bMin - aMax : (aMin > bMax ? aMin - bMax : 0));
    let best = null, bestScore = Infinity;
    for (const cand of rects) {
      if (cand.id === cur.id) continue;
      const k = cand.r;
      let primary, perp, onSide;
      if (dir === 'left')       { onSide = k.right <= cr.left + 1;  primary = cr.left - k.right;  perp = sep(cr.top, cr.bottom, k.top, k.bottom); }
      else if (dir === 'right') { onSide = k.left >= cr.right - 1;  primary = k.left - cr.right;  perp = sep(cr.top, cr.bottom, k.top, k.bottom); }
      else if (dir === 'up')    { onSide = k.bottom <= cr.top + 1;  primary = cr.top - k.bottom;  perp = sep(cr.left, cr.right, k.left, k.right); }
      else                      { onSide = k.top >= cr.bottom - 1;  primary = k.top - cr.bottom;  perp = sep(cr.left, cr.right, k.left, k.right); }
      if (!onSide) continue;
      const score = Math.max(0, primary) + perp * 1.5;
      if (score < bestScore) { bestScore = score; best = cand; }
    }
    if (best) {
      setFocusedLeaf(best.id);
      const leaf = T.findLeaf(activeWs.layout, best.id);
      if (leaf?.widget === 'terminal' && leaf.config?.agent) { selectedAgent = leaf.config.agent; pushMRU(selectedAgent); }
      try { document.querySelector(`.stage-grid .leaf[data-leaf-id="${CSS.escape(best.id)}"]`)?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' }); } catch {}
    }
  }

  // Any click reaching the window closes the open popups. The toggle buttons +
  // the items inside the menus all stopPropagation, so a click that bubbles
  // this far is necessarily OUTSIDE them → dismiss the context menu AND the
  // user / overflow menus (ESC is handled separately in onKey).
  function onGlobalClick() {
    if (ctxMenu) ctxMenu = null;
    if (userMenuOpen) userMenuOpen = false;
    if (overflowOpen) overflowOpen = false;
    // Don't auto-close the Views menu while its inline save-name input is
    // active (clicks inside it stopPropagation, but a focus/blur shouldn't
    // wipe a half-typed name); only the menu's own controls close it.
    if (viewsMenuOpen && !savingView) viewsMenuOpen = false;
  }

  // ---------------- responsive ----------------
  function applyResponsive() {
    try {
      const w = window.innerWidth;
      narrow = w < 980;
      tight = w < 720;
    } catch {}
    fitPhone();
  }

  // The keyboard of a phone lies over the page. The page then takes the part
  // that is left above it, so that the line one types in stays in sight.
  // Not while the person has zoomed in: there the visible part is the zoom.
  function fitPhone() {
    const v = window.visualViewport;
    phoneFit = tight && v && v.scale < 1.05 && v.height < window.innerHeight - 40
      ? `top:${Math.round(v.offsetTop)}px;height:${Math.round(v.height)}px;bottom:auto` : '';
    if (window.innerWidth !== wide) { wide = window.innerWidth; tallest = 0; } // turned around
    if (v) tallest = Math.max(tallest, v.height);
    low = tight && !!v && v.scale < 1.05 && v.height < tallest * 0.75;
  }
  // What lies over the page scrolls by itself: there the field comes back into sight.
  $effect(() => {
    if (phoneFit || low) tick().then(() => { const field = document.activeElement; if (field?.matches('.wizard-overlay :is(input, textarea)')) field.scrollIntoView({ block: 'center' }); });
  });
  let wide = 0, tallest = 0; // the page without the keyboard
  // While one writes with the keyboard of a phone, what is left of the screen belongs to the
  // agent: the workspaces and the head of the pane come back when the keyboard goes.
  let low = $state(false);
  let inBar = $state(false); // one writes inside of what would go
  const seesField = () => { inBar = !!document.activeElement?.closest('.topbar, .leaf-head'); };

  // The one pane a phone shows. A desktop with a talk opens on the talk.
  let phoneLeaf = $derived.by(() => {
    if (!tight || !activeWs) return null;
    const all = T.leaves(activeWs.layout);
    return (!phoneChose[activeWs.id] && all.find((l) => l.widget === 'chat' || l.widget === 'transcript'))
      || all.find((l) => l.id === focusedLeafId) || all[0] || null;
  });
  // Without agents the panes for them are empty: then the page says how to begin.
  // Agenity itself is there to speak with also then.
  let nobody = $derived(none && !!activeWs && !(itself() && T.leaves(activeWs.layout).every((l) => l.widget === 'chat'))
    && T.leaves(activeWs.layout).some((l) => ['chat', 'terminal', 'transcript', 'changes'].includes(l.widget)));
  // A reload in the middle of the setup goes on there, also over the agents that there are.
  $effect(() => { if (sessions.length && !nobody && stepOfAddress()) showStart = true; });
  function phonePane(id) {
    phoneChose = { ...phoneChose, [activeWs.id]: true };
    showPane(id);
  }

  // ---------------- persistence ----------------
  // Persist whenever the workspaces array or active id changes (after the
  // initial load completes, so we never clobber stored data on first paint).
  $effect(() => {
    if (!persistReady) return;
    // Persist the manual flag too so an operator-owned Work layout stays
    // operator-owned (no auto-fill resurrection) across reloads (#4).
    const snap = workspaces.map((w) => ({ id: w.id, name: w.name, layout: w.layout, ...(w.workManual ? { workManual: true } : {}) }));
    T.saveWorkspaces(snap);
  });
  $effect(() => {
    if (!persistReady) return;
    T.saveActiveId(activeId);
  });

  // Keep the Work view's terminal region in sync with the live roster (#4).
  // Reacts to the roster (count AND identities) and to new workspaces, so it
  // grows 1→2→3→4 panes as a team spins up and rebinds when agents change —
  // until the operator takes manual control (workManual). This is the only
  // effect that gives a pane its agent: with a second one, each could undo what
  // the other wrote, without end (#770).
  $effect(() => {
    if (!persistReady) return;
    syncAutoTerminalRegions();
    fillEmptyPanes();
  });

  // Poll mesh/tasks only while a pane of that type exists.
  $effect(() => {
    if (!persistReady || needLogin) return;
    if (!hasMeshPane && !hasTasksPane) return;
    if (hasMeshPane) loadMesh();
    if (hasTasksPane) loadTasks();
    const iv = setInterval(() => { if (hasMeshPane) loadMesh(); if (hasTasksPane) loadTasks(); }, 4000);
    return () => clearInterval(iv);
  });

  // ---------------- mount ----------------
  onMount(() => {
    let t = '';
    try { t = localStorage.getItem('chepherd-theme') || ''; } catch {}
    if (t !== 'light' && t !== 'dark') {
      try { t = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark'; } catch { t = 'dark'; }
    }
    applyTheme(t);

    let f = 14;
    try { f = +(localStorage.getItem('chepherd-font') || 14) || 14; } catch {}
    fontSize = Math.max(9, Math.min(22, f));
    try { document.documentElement.style.setProperty('--ws-font', fontSize + 'px'); } catch {}

    let left = false;
    let again;
    let limit = 5000;
    async function ask() {
      let takes;
      let wrong = '';
      try {
        takes = (await askAuth(limit)) !== 'none';
        const t = new URL(location.href).searchParams.get('token');
        if (takes && t) wrong = await keepIfTaken(limit, t);
      } catch (e) {
        if (left) return;
        waits = e?.status === 401 ? SIGN_IN_AGAIN : 'Agenity does not answer. This page keeps asking. If you have to sign in first, load it again.';
        limit = Math.min(20_000, limit * 2); // a busy one needs longer
        again = setTimeout(ask, 2500);
        return;
      }
      if (!left) begin(takes, wrong);
    }
    ask();

    return () => {
      left = true;
      clearTimeout(again);
      window.removeEventListener('resize', applyResponsive);
      window.visualViewport?.removeEventListener('resize', fitPhone);
      window.visualViewport?.removeEventListener('scroll', fitPhone);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('click', onGlobalClick);
      stopLiveLoop();
    };
  });

  // Runs once, when the daemon has said whether it takes a token. Nothing else is asked
  // of it before that. `wrong` is what is wrong with the token of the address.
  function begin(takes, wrong) {
    takesToken = takes;
    // Where none is taken none is kept, also not an old one: what is stored goes into the
    // addresses of the streams and terminals.
    if (!takesToken) keepToken('');
    const url = new URL(location.href);
    if (url.searchParams.has('token')) { url.searchParams.delete('token'); history.replaceState(null, '', url.toString()); }
    // From a sign-in at a Git server that began in the settings (lib/git.js).
    if (url.searchParams.get('settings') === 'accounts') { showSettings = 'accounts'; url.searchParams.delete('settings'); history.replaceState(null, '', url.toString()); }

    // Load persisted workspaces, else seed the 3 defaults.
    const loaded = T.loadWorkspaces();
    workspaces = T.withNewTabs(loaded && loaded.length ? loaded : T.seedWorkspaces());
    // The first time that there is a Chat the page opens on it.
    const savedActive = loaded?.some((w) => T.hasPane(w, 'chat')) || !T.hasPane(workspaces[0], 'chat') ? T.loadActiveId() : '';
    activeId = (savedActive && workspaces.find((w) => w.id === savedActive)) ? savedActive : workspaces[0].id;
    // An address can name the one to open: /app/#work, /app/#team-room. It counts once.
    const named = location.hash && workspaces.find((w) => '#' + w.name.toLowerCase().replace(/\s+/g, '-') === location.hash.toLowerCase());
    if (named) { activeId = named.id; history.replaceState(history.state, '', location.pathname + location.search); }
    // Seed per-workspace focus to the first leaf of each.
    const focusSeed = {};
    for (const w of workspaces) focusSeed[w.id] = T.leaves(w.layout)[0]?.id || '';
    wsFocus = focusSeed;
    persistReady = true;

    // Honour a saved STARTUP DEFAULT VIEW over the hardcoded seeds (#3): when
    // the operator has starred a saved view, load it (server-side) as the
    // initial working set. Only do this when there was NO customised local
    // layout to migrate (loaded == null) so we never clobber unsaved edits.
    // FALLBACK for a genuinely-new user with NO local starred default: adopt
    // the operator's server-saved "Default" view (retrofitted for the dynamic
    // grid) over the hardcoded canonical seed. The seed installed above is the
    // interim — applyServerDefaultForNewUser replaces it async on success and
    // is a no-op (keeping the seed) on 404 / failure / invalid blob.
    defaultViewName = T.loadDefaultViewName();
    if (defaultViewName && !(loaded && loaded.length)) {
      applyDefaultViewOnStartup(defaultViewName);
    } else if (!defaultViewName && !(loaded && loaded.length)) {
      applyServerDefaultForNewUser();
    }

    applyResponsive();
    window.addEventListener('resize', applyResponsive);
    window.visualViewport?.addEventListener('resize', fitPhone);
    window.visualViewport?.addEventListener('scroll', fitPhone);
    window.addEventListener('keydown', onKey);
    window.addEventListener('click', onGlobalClick);

    // Start polling + EventSource, or show the login screen; doLogin() starts the
    // live loop on success.
    if (signedIn()) startLiveLoop();
    else { needLogin = true; loginError = wrong; }
  }

  // name: the agent that was started. A phone shows it at once, a desktop has its pane.
  function onAdded(name = '') { addTo = ''; if (tight) firstNew = name; refresh(); }
  // The conversation with the lead goes on in the Chat.
  async function onLeadStarted(name, team) {
    await refresh();
    showStart = false;
    try { localStorage.setItem('ws-talk-team', team); } catch {} // the Team room opens on it too
    window.dispatchEvent(new CustomEvent('agenity-talk-team', { detail: team }));
    choose(name);
    const chat = workspaces.find((w) => T.hasPane(w, 'chat'));
    if (chat) {
      selectWorkspace(chat.id);
      const { [chat.id]: _, ...rest } = phoneChose; // a phone shows the conversation first again
      phoneChose = rest;
    } else if (tight) firstNew = name;
  }
  let firstNew = $state('');
  $effect(() => {
    const pane = firstNew && activeWs && terminalOf(activeWs.layout, firstNew);
    if (pane) untrack(() => { firstNew = ''; phonePane(pane); });
  });
</script>

<div class="ws-root" data-calm-theme={theme} class:narrow class:tight class:writing={low && !inBar} style={phoneFit} onfocusin={seesField}>
  {#if takesToken === null}
    <div class="boot">
      <span class="boot-mark">Agenity</span>
      {#if waits}<p role="status">{waits}</p><button class="again" onclick={() => location.reload()}>Load again</button>{/if}
    </div>
  {:else if needLogin}
    <div class="login">
      <div class="login-card">
        <div class="login-mark">Agenity</div>
        <h1>Welcome back</h1>
        <p>Paste the sign-in token. It is in the file <code>auth.printed</code>; Agenity says at each start where that is.</p>
        <textarea bind:value={loginInput} rows="3" placeholder="eyJhbGc…" spellcheck="false" autocomplete="off"></textarea>
        {#if loginError}<div class="login-err">{loginError}</div>{/if}
        <button class="login-btn" onclick={doLogin}>Enter</button>
      </div>
    </div>
  {:else}
    <!-- ===================== TOP BAR ===================== -->
    <header class="topbar">
      <div class="top-left">
        <span class="brand"><span class="brand-dot"></span>Agenity{#if version}<span class="brand-ver" title={version}>{version}</span>{/if}</span>
      </div>

      <div class="top-center">
        <WsStrip
          {workspaces}
          news={unread() ? Object.fromEntries(workspaces.filter((w) => T.hasPane(w, 'chat')).map((w) => [w.id, unread()])) : {}}
          {activeId}
          {renamingId}
          bind:renameVal
          onselect={selectWorkspace}
          onadd={addWorkspace}
          onstartrename={startRename}
          oncommitrename={commitRename}
          oncancelrename={cancelRename}
          onreorder={reorderWorkspace}
          onctxmenu={openWsMenu}
          onclose={deleteWorkspace}
        />
      </div>

      <div class="top-right">
        <!-- #5 no A−/A+ in header (font lives in Settings → Appearance).
             #9 no gear in header (Settings reached from 👤 menu).
             #12 no +Pane in header (panes added by splitting + per-pane picker). -->
        {#if tight}
          <div class="overflow-wrap">
            <button class="icon-btn" onclick={(e) => { e.stopPropagation(); overflowOpen = !overflowOpen; if (overflowOpen) { savingView = false; saveViewName = ''; loadSavedViewNames(); } }} title="More" aria-label="More controls">⋯</button>
            {#if overflowOpen}
              <div class="user-menu" role="menu" onclick={(e) => { if (savingView) e.stopPropagation(); }} onkeydown={() => {}} tabindex="-1">
                <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); overflowOpen = false; showStart = true; }}>✦ New work</button>
                <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); toggleTheme(); }}>{theme === 'dark' ? '☀ Light theme' : '☾ Dark theme'}</button>
                <div class="um-sep"></div>
                <div class="um-head">Views</div>
                {#if savingView}
                  <div class="view-save-row">
                    <input
                      class="view-save-input"
                      type="text"
                      placeholder="View name…"
                      bind:value={saveViewName}
                      onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); commitSaveView(); } else if (e.key === 'Escape') { e.preventDefault(); cancelSaveView(); } }}
                      aria-label="View name"
                    />
                    <button class="view-save-go" disabled={viewsBusy} onclick={(e) => { e.stopPropagation(); commitSaveView(); }} title="Save view">Save</button>
                  </div>
                {:else}
                  <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); loadSavedViewNames(); beginSaveView(); }}>＋ Save view…</button>
                {/if}
                {#if savedViews.length === 0}
                  <div class="views-empty">{viewsBusy ? 'Loading…' : 'No saved views'}</div>
                {:else}
                  {#each savedViews as v (v)}
                    <button class="um-item" role="menuitem" disabled={viewsBusy} onclick={(e) => { e.stopPropagation(); overflowOpen = false; loadSavedView(v); }} title={`Load “${v}”`}>▸ {v}</button>
                  {/each}
                {/if}
                <div class="um-sep"></div>
                {#if takesToken}<div class="um-head">Signed in</div>{/if}
                <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); overflowOpen = false; showProjects = true; }}>⚭ Projects</button>
                <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); overflowOpen = false; showSettings = 'appearance'; }}>⚙ Settings</button>
                {#if takesToken}<button class="um-item danger" role="menuitem" onclick={(e) => { e.stopPropagation(); signOut(); }}>⎋ Sign out</button>{/if}
              </div>
            {/if}
          </div>
        {:else}
          <button class="pill-btn accent" onclick={() => (showStart = true)} title="Tell a lead what you want to get done">✦ New work</button>
          <div class="views-wrap">
            <button class="pill-btn" onclick={toggleViewsMenu} title="Save / load named views (durable, cross-device)" aria-haspopup="menu" aria-expanded={viewsMenuOpen}>▦ Views</button>
            {#if viewsMenuOpen}
              <div class="user-menu views-menu" role="menu" tabindex="-1" onclick={(e) => e.stopPropagation()} onkeydown={() => {}}>
                <div class="um-head">Save current</div>
                {#if savingView}
                  <div class="view-save-row">
                    <input
                      class="view-save-input"
                      type="text"
                      placeholder="View name…"
                      bind:value={saveViewName}
                      onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); commitSaveView(); } else if (e.key === 'Escape') { e.preventDefault(); cancelSaveView(); } }}
                      aria-label="View name"
                    />
                    <button class="view-save-go" disabled={viewsBusy} onclick={commitSaveView} title="Save view">Save</button>
                  </div>
                {:else}
                  <button class="um-item" role="menuitem" onclick={beginSaveView}>＋ Save view…</button>
                {/if}
                <div class="um-sep"></div>
                <div class="um-head">Saved views</div>
                {#if savedViews.length === 0}
                  <div class="views-empty">{viewsBusy ? 'Loading…' : 'No saved views yet'}</div>
                {:else}
                  {#each savedViews as v (v)}
                    <div class="view-row">
                      <button class="um-item view-load" role="menuitem" disabled={viewsBusy} onclick={() => loadSavedView(v)} title={`Load “${v}”`}>▸ {v}</button>
                      <button
                        class="view-star {defaultViewName === v ? 'is-default' : ''}"
                        title={defaultViewName === v ? 'Default startup view (click to clear)' : 'Set as default startup view'}
                        aria-label={defaultViewName === v ? `Clear default view ${v}` : `Set ${v} as default view`}
                        aria-pressed={defaultViewName === v}
                        onclick={(e) => { e.stopPropagation(); setDefaultView(v); }}
                      >{defaultViewName === v ? '★' : '☆'}</button>
                    </div>
                  {/each}
                {/if}
              </div>
            {/if}
          </div>
          <button class="icon-btn" onclick={toggleTheme} title="Toggle light / dark" aria-label="Toggle theme">{theme === 'dark' ? '☀' : '☾'}</button>
          <div class="divider-y"></div>
          <div class="user-wrap">
            <button class="icon-btn" onclick={(e) => { e.stopPropagation(); userMenuOpen = !userMenuOpen; }} title="Account" aria-label="Account menu" aria-haspopup="menu" aria-expanded={userMenuOpen}>👤</button>
            {#if userMenuOpen}
              <div class="user-menu" role="menu">
                {#if takesToken}<div class="um-head">Signed in</div>{/if}
                <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); userMenuOpen = false; showProjects = true; }}>⚭ Projects</button>
                <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); userMenuOpen = false; showSettings = 'appearance'; }}>⚙ Settings</button>
                {#if takesToken}<button class="um-item danger" role="menuitem" onclick={(e) => { e.stopPropagation(); signOut(); }}>⎋ Sign out</button>{/if}
              </div>
            {/if}
          </div>
        {/if}
      </div>
    </header>
    <WsTopLine {silent} {sessions} onchanged={refresh} />
    <WsPlan {sessions} onchanged={refresh} />
    <WsProjects {sessions} {teams} bind:open={showProjects} onstarted={onLeadStarted} />

    <!-- ===================== BODY — ONE GENERIC SPLIT-TREE ===================== -->
    <!-- No fixed roster/inspector regions. The whole desktop is a single
         recursive tree of generic, resizable, content-changeable panes. -->
    <main class="center">
      <div class="canvas-body">
        {#if nobody}
          {#if !showStart}<Begin {sessions} onstarted={onLeadStarted} />{/if}
        {:else if phoneLeaf}
          {#if phoneLeaf.widget !== 'chat' || T.leaves(activeWs.layout).length > 1}<PhoneTabs layout={activeWs.layout} activeLeafId={phoneLeaf.id} roster={workRoster} onpane={phonePane} onagent={selectAgent} />{/if}
        {:else if showAgentSelector}
          <!-- More agents than panes: a click shows one that has none. -->
          <div class="agent-selector" role="toolbar" aria-label="Choose which agents fill the terminal panes" data-testid="ws-agent-selector">
            <span class="as-lede">{visibleAgents.length} of {workRoster.length} agents have a pane. Click a name to see it.</span>
            <div class="as-chips">
              {#each workRoster as name (name)}
                {@const on = visibleAgents.includes(name)}
                {@const id = agentIdentity(name)}
                <button
                  class="as-chip {on ? 'on' : ''}"
                  aria-pressed={on}
                  data-testid="ws-agent-chip"
                  data-agent={name}
                  data-on={on}
                  title={on ? name : `${name} has no pane now. Click to show it.`}
                  onclick={() => selectAgent(name)}
                >
                  <span class="as-dot" style={`background:${id.color}`}></span>
                  <span class="as-name">{name}</span>
                </button>
              {/each}
            </div>
          </div>
        {/if}
        {#if activeWs && !nobody}
          {#key activeWs.id + '/' + rebuilds + '/' + (phoneLeaf?.id || '')}
            <div class="stage-grid">
              <WsPane
                node={phoneLeaf ? phoneLeaf : maximizedLeafId && T.findLeaf(activeWs.layout, maximizedLeafId) ? T.findLeaf(activeWs.layout, maximizedLeafId) : activeWs.layout}
                sessions={shown} {teams} {memberships} {events} {peers} {tasks} {focusedSession} {selectedAgent} {refused}
                {focusedLeafId} {maximizedLeafId}
                onfocusleaf={onFocusLeaf}
                onsetratio={onSetRatio}
                onsetfixed={onSetFixed}
                onsplit={onSplit}
                onclose={onCloseLeaf}
                onsetagent={onSetAgent}
                onsetwidget={onSetWidget}
                onmaximize={onMaximizeLeaf}
                oncollapse={onCollapseLeaf}
                onleafctxmenu={openPaneMenu}
                onpickagent={selectAgent}
                onopenagentnew={openAgentInNewPane}
                onagentctxmenu={openAgentMenu}
                onteamctxmenu={openTeamMenu}
                canClose={T.countLeaves(activeWs.layout) > 1}
              />
            </div>
          {/key}
        {/if}
      </div>
    </main>
    <WsAloud onsettings={() => (showSettings = 'voice')} />

    <!-- ===================== CONTEXT MENU ===================== -->
    {#if ctxMenu}
      <div class="ctx-menu" role="menu" style={`left:min(${ctxMenu.x}px, calc(100vw - 13rem)); top:min(${ctxMenu.y}px, calc(100vh - ${ctxMenu.items.length * 2.4 + 1}rem))`}>
        {#each ctxMenu.items as it}
          <button class="ctx-item {it.danger ? 'danger' : ''}" role="menuitem" disabled={it.disabled} onclick={(e) => { e.stopPropagation(); pickCtx(it); }}>{it.label}</button>
        {/each}
      </div>
    {/if}

    {#if asking}<AskFirst {...asking} onno={() => (asking = null)} />{/if}

    {#if refused || notice}
      <div class="toast" role="status">
        <span>{refused || notice}</span>
        <!-- A page on the home screen of a phone has no button of the browser to load it again. -->
        {#if refused}<button class="again" onclick={() => location.reload()}>Load again</button>{/if}
      </div>
    {/if}

    {#if showSettings}
      <WsSettings {theme} {fontSize} {events} {sessions} {teams} {focusedSession} ontheme={applyTheme} onfont={applyFont} begin={showSettings} onclose={() => (showSettings = '')} />
    {/if}

    {#if showStart}
      <div class="wizard-overlay" role="dialog" aria-label="New work" style={phoneFit}>
        <Begin {sessions} onstarted={onLeadStarted} onclose={() => (showStart = false)} />
      </div>
    {/if}
    {#if addTo}
      <div class="wizard-overlay" role="dialog" aria-label="Add an agent" style={phoneFit}><AddAgent team={addTo} {sessions} onclose={onAdded} /></div>
    {/if}

    <!-- #11 reuse v08 editors, opened from agent/team right-click menus -->
    {#if editAgent}
      <AgentSettings agent={editAgent} {teams} onClose={() => { editAgent = null; refresh(); }} />
    {/if}
    {#if editTeam}
      <TeamSettings team={editTeam} members={editTeamMembers} askDelete={editTeamDelete} onAddAgent={addAgentTo} onClose={() => (editTeam = null)} onChanged={refresh} />
    {/if}
  {/if}
</div>

<style>
  /* ===================== THEME TOKENS (two full palettes) ===================== */
  .ws-root[data-calm-theme="dark"] {
    --calm-bg: #0c0e12; --calm-surface: #14171d; --calm-surface-2: #181c23;
    --calm-chip: #1d222b; --calm-chip-hover: #242a34; --calm-input: #0f1217;
    --calm-border: #242a33; --calm-border-strong: #333b47;
    --calm-fg: #eef1f5; --calm-fg-muted: #a7b0bd; --calm-fg-faint: #6b7480;
    --calm-accent: #6ea8fe; --calm-accent-2: #5ce0c6; --calm-ok: #5cd6a0;
    --calm-warn: #f0c060; --calm-danger: #ff7a7a;
    /* the same four as text: at least 4.5 to 1 on the grounds of the theme */
    --calm-accent-2-text: #5ce0c6; --calm-ok-text: #5cd6a0;
    --calm-warn-text: #f0c060; --calm-danger-text: #ff7a7a;
    /* the names of the agents (lib/agentIdentity.js), as text too */
    --id-orange: #e69f00; --id-sky: #56b4e9; --id-green: #2fbf8f; --id-yellow: #f0e442;
    --id-blue: #4f9dd9; --id-vermillion: #e8694a; --id-purple: #cc79a7; --id-grey: #9a9a9a;
    --calm-shadow-sm: 0 1px 2px rgba(0,0,0,0.35);
    --calm-shadow-focus: 0 0 0 1px color-mix(in srgb, var(--calm-accent) 30%, transparent), 0 8px 28px rgba(0,0,0,0.45);
    --calm-shadow-lg: 0 20px 60px rgba(0,0,0,0.55);
    color-scheme: dark;
  }
  .ws-root[data-calm-theme="light"] {
    --calm-bg: #eef1f6; --calm-surface: #ffffff; --calm-surface-2: #f5f7fb;
    --calm-chip: #eef1f6; --calm-chip-hover: #e3e8f0; --calm-input: #ffffff;
    --calm-border: #e2e7ef; --calm-border-strong: #cdd5e1;
    --calm-fg: #1b2330; --calm-fg-muted: #51607a; --calm-fg-faint: #8a97aa;
    --calm-accent: #3b7bff; --calm-accent-2: #14a08a; --calm-ok: #1f9d6b;
    --calm-warn: #b67d18; --calm-danger: #d23d3d;
    --calm-accent-2-text: #0c6e5f; --calm-ok-text: #146c49;
    --calm-warn-text: #7d5408; --calm-danger-text: #b42828;
    --id-orange: #8a5600; --id-sky: #0a6896; --id-green: #0a6b4c; --id-yellow: #6a5f00;
    --id-blue: #1d5ba6; --id-vermillion: #a8380f; --id-purple: #8f3a6b; --id-grey: #565656;
    --calm-shadow-sm: 0 1px 2px rgba(20,30,50,0.06);
    --calm-shadow-focus: 0 0 0 1px color-mix(in srgb, var(--calm-accent) 28%, transparent), 0 10px 30px rgba(30,50,90,0.12);
    --calm-shadow-lg: 0 24px 64px rgba(30,50,90,0.18);
    color-scheme: light;
  }

  /* bridge tokens for reused v08 widgets */
  .ws-root {
    --bg: var(--calm-bg); --bg-elev: var(--calm-surface); --bg-elevated: var(--calm-surface); --bg-input: var(--calm-input);
    --fg: var(--calm-fg); --fg-muted: var(--calm-fg-muted); --fg-faint: var(--calm-fg-faint); --muted: var(--calm-fg-muted);
    --border: var(--calm-border); --border-strong: var(--calm-border-strong);
    --accent: var(--calm-accent); --accent-2: var(--calm-accent-2); --danger: var(--calm-danger); --success: var(--calm-ok);
    --select-bg: color-mix(in srgb, var(--calm-accent) 16%, transparent); --select-border: var(--calm-accent);
    --scrollbar-track: transparent; --scrollbar-thumb: var(--calm-border-strong); --scrollbar-thumb-hover: var(--calm-fg-faint);

    --ws-side-w: clamp(220px, 22vw, 300px);

    position: fixed; inset: 0;
    display: flex; flex-direction: column;
    background: var(--calm-bg); color: var(--calm-fg);
    font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif;
    -webkit-font-smoothing: antialiased; overflow: hidden;
  }

  /* ===================== TOP BAR ===================== */
  .topbar { display: flex; align-items: center; gap: 0.6rem; padding: 0.4rem 0.6rem; background: var(--calm-surface); border-bottom: 1px solid var(--calm-border); flex: 0 0 auto; z-index: 30; }
  .top-left { display: flex; align-items: center; gap: 0.5rem; flex: 0 0 auto; }
  .top-center { flex: 1; min-width: 0; display: flex; }
  .top-right { display: flex; align-items: center; gap: 0.25rem; flex: 0 0 auto; }

  .brand { display: inline-flex; align-items: baseline; gap: 0.35rem; font-weight: 800; font-size: 1rem; letter-spacing: -0.01em; }
  .brand-dot { width: 9px; height: 9px; border-radius: 50%; align-self: center; background: linear-gradient(135deg, var(--calm-accent), var(--calm-accent-2)); box-shadow: 0 0 0 3px color-mix(in srgb, var(--calm-accent) 20%, transparent); }
  .brand-ver { font-size: 0.62rem; font-weight: 600; color: var(--calm-fg-muted); background: var(--calm-chip); padding: 0.1rem 0.4rem; border-radius: 6px; max-width: 7rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  /* #10 — user / overflow menus fully tokened so they match light AND dark. */
  .user-menu, .ctx-menu { position: absolute; z-index: 80; min-width: 11rem; background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 8px; padding: 0.3rem; box-shadow: var(--calm-shadow-lg); display: flex; flex-direction: column; gap: 0.1rem; }
  .user-menu .um-item, .ctx-menu .ctx-item { display: flex; align-items: center; gap: 0.4rem; padding: 0.45rem 0.55rem; border-radius: 6px; background: transparent; border: 0; color: var(--calm-fg); font: inherit; font-size: 0.82rem; text-align: left; cursor: pointer; width: 100%; }
  .user-menu .um-item:hover, .ctx-menu .ctx-item:hover:not(:disabled) { background: var(--calm-chip-hover); }
  .user-menu .um-item.danger, .ctx-menu .ctx-item.danger { color: var(--calm-danger); }
  .user-menu .um-item.danger:hover { background: color-mix(in srgb, var(--calm-danger) 14%, transparent); }
  .um-sep { height: 1px; background: var(--calm-border); margin: 0.25rem 0.2rem; }
  .ctx-menu .ctx-item:disabled { opacity: 0.4; cursor: not-allowed; }

  .icon-btn { width: 30px; height: 30px; display: inline-flex; align-items: center; justify-content: center; background: transparent; border: 1px solid transparent; color: var(--calm-fg-muted); border-radius: 6px; cursor: pointer; font-size: 0.88rem; font-weight: 600; transition: background 0.14s ease, color 0.14s ease; }
  .icon-btn:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .icon-btn.on { color: var(--calm-accent); background: color-mix(in srgb, var(--calm-accent) 14%, transparent); }
  .pill-btn { display: inline-flex; align-items: center; gap: 0.35rem; padding: 0.3rem 0.7rem; background: var(--calm-chip); border: 1px solid var(--calm-border); color: var(--calm-fg); border-radius: 8px; font-size: 0.78rem; font-weight: 600; cursor: pointer; white-space: nowrap; }
  .pill-btn:hover { background: var(--calm-chip-hover); }
  .pill-btn.accent { background: linear-gradient(135deg, var(--calm-accent), color-mix(in srgb, var(--calm-accent-2) 60%, var(--calm-accent))); color: #06121f; border-color: transparent; }
  .pill-btn.accent:hover { filter: brightness(1.06); }
  .divider-y { width: 1px; height: 20px; background: var(--calm-border); margin: 0 0.15rem; }

  .user-wrap, .overflow-wrap, .views-wrap { position: relative; }
  .user-menu { top: calc(100% + 8px); right: 0; }
  .views-menu { min-width: 14rem; max-height: 60vh; overflow-y: auto; }
  .views-empty { padding: 0.5rem 0.55rem; color: var(--calm-fg-faint); font-size: 0.78rem; }
  .view-save-row { display: flex; align-items: center; gap: 0.35rem; padding: 0.25rem 0.3rem 0.4rem; }
  .view-save-input { flex: 1; min-width: 0; padding: 0.35rem 0.5rem; background: var(--calm-input); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 6px; font: inherit; font-size: 0.8rem; }
  .view-save-input:focus { outline: none; border-color: var(--calm-accent); }
  .view-save-go { flex: 0 0 auto; padding: 0.35rem 0.6rem; background: var(--calm-accent); color: #06121f; border: 0; border-radius: 6px; font-size: 0.78rem; font-weight: 700; cursor: pointer; }
  .view-save-go:hover:not(:disabled) { filter: brightness(1.06); }
  .view-save-go:disabled { opacity: 0.5; cursor: progress; }
  /* Saved-view row: load button + a star to mark the startup default (#3). */
  .view-row { display: flex; align-items: center; gap: 0.1rem; }
  .view-row .view-load { flex: 1; min-width: 0; }
  .view-star { flex: 0 0 auto; width: 28px; height: 28px; display: inline-flex; align-items: center; justify-content: center; background: transparent; border: 0; border-radius: 6px; color: var(--calm-fg-faint); cursor: pointer; font-size: 0.95rem; line-height: 1; }
  .view-star:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .view-star.is-default { color: var(--calm-accent); }
  .user-menu .um-item:disabled { opacity: 0.5; cursor: progress; }
  .um-head { font-size: 0.62rem; text-transform: uppercase; letter-spacing: 0.08em; color: var(--calm-fg-faint); font-weight: 700; padding: 0.35rem 0.55rem 0.25rem; }

  /* ===================== BODY — ONE GENERIC TREE ===================== */
  .center { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 0.45rem; }
  .canvas-body { flex: 1; min-height: 0; min-width: 0; overflow: hidden; position: relative; background: var(--calm-bg); display: flex; flex-direction: column; }
  .stage-grid { flex: 1; width: 100%; min-height: 0; min-width: 0; }

  /* AUTO-SELECTOR (roster > 4): a compact strip above the ≤4-pane grid that
     lets the operator swap which agents fill the panes. Every agent reachable. */
  .agent-selector { flex: 0 0 auto; display: flex; align-items: center; gap: 0.4rem; padding: 0.3rem 0.4rem 0.4rem; min-width: 0; }
  .as-lede { flex: 0 0 auto; font-size: 0.7rem; font-weight: 600; color: var(--calm-fg-faint); padding: 0.1rem 0.4rem; border: 1px solid var(--calm-border); border-radius: 999px; white-space: nowrap; }
  .as-chips { display: flex; align-items: center; gap: 0.3rem; overflow-x: auto; min-width: 0; padding-bottom: 0.1rem; }
  .as-chip { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 0.35rem; max-width: 14rem; padding: 0.2rem 0.55rem; font-size: 0.74rem; line-height: 1.2; color: var(--calm-fg-muted); background: var(--calm-chip); border: 1px solid var(--calm-border); border-radius: 999px; cursor: pointer; transition: background 0.14s ease, border-color 0.14s ease, color 0.14s ease; }
  .as-chip:hover { background: var(--calm-chip-hover); }
  .as-chip.on { color: var(--calm-fg); background: var(--calm-surface-2); border-color: var(--calm-border-strong); box-shadow: var(--calm-shadow-sm); }
  .as-dot { flex: 0 0 auto; width: 8px; height: 8px; border-radius: 50%; opacity: 0.45; }
  .as-chip.on .as-dot { opacity: 1; }
  .as-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  /* ===================== CONTEXT MENU ===================== */
  .ctx-menu { position: fixed; z-index: 1300; min-width: 12rem; }

  /* ===================== TOAST / BOOT / LOGIN / WIZARD ===================== */
  .toast { display: flex; align-items: center; gap: 0.75rem; position: fixed; bottom: 1.1rem; left: 50%; transform: translateX(-50%); width: max-content; max-width: calc(100vw - 2rem); background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 8px; padding: 0.45rem 1rem; font-size: 0.82rem; font-weight: 600; box-shadow: var(--calm-shadow-lg); z-index: 1400; }
  .again { flex: none; min-height: 2.25rem; padding: 0 0.8rem; border: 1px solid var(--calm-border-strong); border-radius: 6px; background: transparent; color: var(--calm-fg); font: inherit; cursor: pointer; }
  .again:hover { border-color: var(--calm-accent); }
  .boot { position: fixed; inset: 0; display: grid; place-content: center; justify-items: center; gap: 0.7rem; background: var(--calm-bg); }
  .boot p { color: var(--calm-fg-muted); font-size: 0.88rem; margin: 0; padding: 0 1rem; text-align: center; }
  .boot-mark { font-weight: 800; font-size: 1.3rem; color: var(--calm-accent); letter-spacing: -0.01em; opacity: 0.85; }
  .login { position: fixed; inset: 0; display: grid; place-items: center; background: var(--calm-bg); padding: 1rem; }
  .login-card { width: 100%; max-width: 30rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 10px; padding: 2rem; display: flex; flex-direction: column; gap: 0.7rem; box-shadow: var(--calm-shadow-lg); }
  .login-mark { font-weight: 800; font-size: 1.1rem; color: var(--calm-accent); }
  .login-card h1 { font-size: 1.5rem; margin: 0; }
  .login-card p { color: var(--calm-fg-muted); font-size: 0.88rem; margin: 0; }
  .login-card textarea { width: 100%; box-sizing: border-box; padding: 0.6rem 0.7rem; background: var(--calm-input); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 6px; font-family: ui-monospace, monospace; font-size: 0.82rem; resize: vertical; }
  .login-card textarea:focus { outline: none; border-color: var(--calm-accent); }
  .login-err { color: var(--calm-danger); font-size: 0.84rem; }
  .login-btn { padding: 0.6rem; border: 0; border-radius: 8px; cursor: pointer; background: linear-gradient(135deg, var(--calm-accent), var(--calm-accent-2)); color: #06121f; font-weight: 700; font-size: 0.92rem; }
  .login-btn:hover { filter: brightness(1.06); }
  .wizard-overlay { position: fixed; inset: 0; z-index: 1200; background: color-mix(in srgb, var(--calm-bg) 70%, transparent); backdrop-filter: blur(6px); display: flex; align-items: center; justify-content: center; padding: 2vh 2vw; container: wizard / size; }

  /* ===================== SCROLLBARS ===================== */
  .ws-root :global(*) { scrollbar-width: thin; scrollbar-color: var(--scrollbar-thumb) transparent; }
  .ws-root :global(*::-webkit-scrollbar) { width: 11px; height: 11px; }
  .ws-root :global(*::-webkit-scrollbar-track) { background: transparent; }
  .ws-root :global(*::-webkit-scrollbar-thumb) { background: var(--scrollbar-thumb); border-radius: 10px; border: 3px solid var(--calm-surface); }
  .ws-root :global(*::-webkit-scrollbar-thumb:hover) { background: var(--scrollbar-thumb-hover); }

  /* A phone: one pane fills the page, everything one taps is 40 px or more,
     and a menu comes up from below. */
  .tight .topbar { padding: 0.25rem 0.4rem; }
  .tight .brand { display: none; }
  .writing .topbar, .writing :global(.leaf-head) { display: none; }
  .tight .icon-btn { width: 40px; height: 40px; }
  .tight .center { padding: 0; }
  .tight .um-item, .tight .view-save-input, .tight .view-save-go { min-height: 44px; }
  .tight .view-save-input { font-size: 16px; }
  .tight .ctx-menu { left: 8px !important; right: 8px; top: auto !important; bottom: 8px; max-height: 80vh; overflow-y: auto; }
  .tight .ctx-item { min-height: 44px; font-size: 0.95rem; }
  .tight :global(.xterm-helper-textarea) { font-size: 16px; }
</style>
