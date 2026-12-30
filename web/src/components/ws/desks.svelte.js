// The arrangements of panes a person watches their agents in: named trees of panes that can be split, resized, collapsed,
// closed and saved. Which there are, their order and the one that is open stay in this browser (localStorage); what a
// person saves under a name lies with the daemon. layoutWs.js has the trees, this file says what happens to them.
//
// makeDesks() is called once, while a component is set up: its effects end with that component.
import { tick, untrack } from 'svelte';
import { isStopped } from '../../lib/lifecycle.js';
import { choose, itself, loadChats, openChat, page } from '../../lib/chats.svelte.js';
import { ITSELF, isItself, seenItself } from '../../lib/itself.svelte.js';
import { aloud } from '../../lib/aloud.svelte.js';
import { live, onAgents, onConnect, signedIn } from '../../lib/live.svelte.js';
import { flash } from '../../lib/says.svelte.js';
import { size } from '../../lib/size.svelte.js';
import { stepOfAddress } from '../../lib/setup.js';
import { want } from '../../lib/work.svelte.js';
import { isPast } from '../../lib/moment.svelte.js';
import { openTicket } from '../../lib/ticket.svelte.js';
import * as T from './layoutWs.js';

const API = '/api/v1';

export function makeDesks() {
  // ---- data state ----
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

  // ---- saved views (server-side, durable named snapshots) ----
  // The `workspaces` array above is the live working set (auto-persisted to
  // localStorage). A SAVED VIEW is a named snapshot of that array PUT to the
  // server (GET/PUT /api/v1/workspaces[/{name}]) so it survives a browser
  // clear + is reachable cross-device. Loading a view replaces the working
  // set + re-persists it to localStorage.
  let savedViews = $state([]);         // [name, …] from GET /api/v1/workspaces
  let viewsBusy = $state(false);       // a save/load is in flight
  let savingView = $state(false);      // the inline "name this view" input is showing
  let saveViewName = $state('');       // bound to that input
  // Name of the saved view the operator marked as the STARTUP default (#3).
  // When set, it's loaded over the hardcoded seeds on mount.
  let defaultViewName = $state('');

  let phoneChose = $state({});         // workspaceId -> true once a tab was tapped there

  let renamingId = $state('');
  let renameVal = $state('');

  function pushMRU(name) { if (!name) return; mruFocus = [name, ...mruFocus.filter((n) => n !== name)].slice(0, 12); }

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
    const most = panesIn(workspaces.find((w) => w.id === wsId)?.layout);
    if (roster.length <= most) return roster.slice();
    const chosen = (wsVisibleAgents[wsId] || []).filter((n) => roster.includes(n));
    const out = chosen.slice(0, most);
    for (const n of roster) {
      if (out.length >= most) break;
      if (!out.includes(n)) out.push(n);   // backfill first-by-spawn-order
    }
    return out;
  }

  // Agenity itself has one of the panes where a person opened it: it gets none by itself, for it is no
  // worker. It keeps that until the person closes it, also while the daemon has not said yet that it is there.
  const showsItself = (layout) => !!terminalOf(layout, ITSELF);
  const panesIn = (layout) => MAX_TERMINAL_PANES - (showsItself(layout) ? 1 : 0);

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
      const want = [...(showsItself(region.a) ? [ITSELF] : []), ...visibleAgentsFor(w.id, roster)];  // ≤4 chosen/default agents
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
  let workRoster = $derived(T.paneAgents(live.sessions));
  // True when the active desktop auto-manages terminals and we have overflow.
  let showAgentSelector = $derived(
    !!activeWs && !activeWs.workManual
    && !!T.findAutoRegionSplit(activeWs.layout)
    && workRoster.length > panesIn(activeWs.layout)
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
  // showItself gives Agenity itself the first pane of a desktop that fills itself, and that goes on doing so.
  function showItself() {
    const region = !activeWs.workManual && T.findAutoRegionSplit(activeWs.layout);
    if (!region) return false;
    const names = [ITSELF, ...regionAgentNames(region.a).filter(Boolean)].slice(0, MAX_TERMINAL_PANES);
    setCurLayout(T.setAutoRegionChild(activeWs.layout, T.gridOf(names.map((agent) => ({ agent })))));
    showPane(terminalOf(curLayout(), ITSELF));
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
    const swapped = !pane && !!activeWs && (isItself(name) ? showItself() : showAgentSelector && workRoster.includes(name) && showInstead(name));
    pushMRU(name);
    if (pane) showPane(pane);
    if (pane || swapped) return;
    // A stopped agent has nothing to show in a pane, and takes none from one that works.
    if (isStopped(live.sessions.find((s) => s.name === name))) { flash(`${name} is stopped. Choose Start in its menu to go on.`); return; }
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
    const region = !activeWs?.workManual && T.findAutoRegionSplit(curLayout());
    if (region && isItself(T.findLeaf(region.a, leafId)?.config?.agent)) { // the desktop goes on filling itself, without it
      if (maximizedLeafId === leafId) setMaxLeaf('');
      setCurLayout(T.setAutoRegionChild(curLayout(), T.gridOf(regionAgentNames(region.a).filter((n) => n && !isItself(n)).map((agent) => ({ agent })))));
      setFocusedLeaf(firstTerminalLeafId(curLayout()));
      return;
    }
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

  let focusedSession = $derived(live.shown.find((s) => s.name === selectedAgent) || null);

  // ---------------- workspace operations ----------------
  function selectWorkspace(id) { activeId = id; }
  page.showsChat = (name) => {
    const view = workspaces.find((w) => T.hasPane(w, 'chat'));
    if (view) selectWorkspace(view.id);
    choose(name);
    aloud.opens(name);
  };
  // A link in a message leads to a file or a ticket of a repository that an agent works in.
  page.showsWork = (work) => {
    if (work.ticket && !isPast()) { // its sheet lies over where the person is
      const project = live.sessions.find((s) => s.name === work.agent)?.team || 'default';
      return openTicket({ project, number: work.ticket, agent: project === 'default' ? work.agent : '' });
    }
    const pane = work.ticket ? 'kanban' : 'changes';
    if (!workspaces.some((w) => T.hasPane(w, pane))) workspaces = [...workspaces, T.seedWorkspaces().find((w) => T.hasPane(w, pane))]; // the person has deleted it
    const view = workspaces.filter((w) => T.hasPane(w, pane)).sort((a, b) => T.countLeaves(a.layout) - T.countLeaves(b.layout))[0];
    selectedAgent = work.agent;
    pushMRU(work.agent);
    want(work);
    selectWorkspace(view.id);
    if (size.tight) phonePane(T.leaves(view.layout).find((l) => l.widget === pane).id);
  };
  // What the team room says about a ticket.
  page.showsRoom = async (project, ticket) => {
    const view = workspaces.find((w) => T.hasPane(w, 'transcript'));
    if (!view) return;
    selectWorkspace(view.id);
    await tick();
    window.dispatchEvent(new CustomEvent('agenity-talk-team', { detail: project }));
    window.dispatchEvent(new CustomEvent('chepherd-transcript-filter', { detail: ticket }));
  };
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

  function usualViews() {
    const had = workspaces.length;
    workspaces = T.usualViews(workspaces);
    flash(workspaces.length > had ? 'They are back.' : 'All of them are there.');
  }
  // Mark (or unmark) a saved view as the STARTUP default (#3). Persisted so a
  // reload honours it over the hardcoded seeds. Toggling the current default
  // off reverts startup to the seeds.
  function setDefaultView(name) {
    defaultViewName = (defaultViewName === name) ? '' : name;
    T.saveDefaultViewName(defaultViewName);
    flash(defaultViewName ? `“${name}” is now your default view` : 'Default view cleared');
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

  // The one pane a phone shows. A desktop with a talk opens on the talk.
  let phoneLeaf = $derived.by(() => {
    if (!size.tight || !activeWs) return null;
    const all = T.leaves(activeWs.layout);
    return (!phoneChose[activeWs.id] && all.find((l) => l.widget === 'chat' || l.widget === 'transcript'))
      || all.find((l) => l.id === focusedLeafId) || all[0] || null;
  });

  let opensOn = ''; // the view with which the page opens, until it is known which agents there are
  // nothingIn says that a pane would be empty, for want of the agents that it needs.
  function nothingIn(pane) {
    const here = live.sessions.filter((s) => !s.exited);
    switch (pane?.widget) {
      case 'terminal': case 'changes': return !T.paneAgents(live.sessions).length;
      case 'home': return !live.sessions.length;
      case 'project': return !here.some((s) => s.team && s.team !== 'skill-check' && s.role !== 'shepherd');
      case 'kanban': return !here.some((s) => s.repo_url || s.github_url);
      case 'sessions': case 'inspector': case 'transcript': return !live.sessions.length;
    }
    return false;
  }
  function phonePane(id) {
    phoneChose = { ...phoneChose, [activeWs.id]: true };
    showPane(id);
  }

  // Mesh and Tasks ask by themselves, and only while such a pane is there.
  let peers = $state([]);
  let tasks = $state([]);
  let hasMeshPane = $derived(workspaces.some((w) => T.leaves(w.layout).some((l) => l.widget === 'mesh')));
  let hasTasksPane = $derived(workspaces.some((w) => T.leaves(w.layout).some((l) => l.widget === 'tasks')));
  async function loadMesh() { try { const r = await fetch(`${API}/peers`); if (r.ok) { const j = await r.json(); peers = j.peers || []; } } catch {} }
  async function loadTasks() { try { const r = await fetch(`${API}/tasks`); if (r.ok) { const j = await r.json(); tasks = j.tasks || []; } } catch {} }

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
    if (!persistReady || live.needLogin) return;
    if (!hasMeshPane && !hasTasksPane) return;
    if (hasMeshPane) loadMesh();
    if (hasTasksPane) loadTasks();
    const iv = setInterval(() => { if (hasMeshPane) loadMesh(); if (hasTasksPane) loadTasks(); }, 4000);
    return () => clearInterval(iv);
  });

  let firstNew = $state('');
  $effect(() => {
    const pane = firstNew && activeWs && terminalOf(activeWs.layout, firstNew);
    if (pane) untrack(() => { firstNew = ''; phonePane(pane); });
  });

  // ---------------- what comes from the daemon ----------------
  $effect(() => onAgents(({ renamed, itself: runs }) => {
    if (opensOn) {
      // The Chat is where a person goes on when there is nothing in the view of last time, and where they
      // begin while there is no project that could stand on the first page.
      const chat = activeId === opensOn && nothingIn(phoneLeaf || T.leaves(activeWs?.layout)[0]) && workspaces.find((w) => T.hasPane(w, 'chat'));
      opensOn = '';
      if (chat) selectWorkspace(chat.id);
    }
    if (renamed.size) {
      workspaces = workspaces.map((w) => ({ ...w, layout: T.followNames(w.layout, renamed) }));
      selectedAgent = renamed.get(selectedAgent) || selectedAgent;
    }
    const here = live.sessions;
    if (selectedAgent && !(isItself(selectedAgent) ? runs : here.find((x) => x.name === selectedAgent))) {
      const fb = mruFocus.find((n) => n !== selectedAgent && here.find((x) => x.name === n && !x.exited));
      selectedAgent = fb || '';
    }
    if (!selectedAgent && here.length) {
      // Only the focus. The panes get their agents from fillEmptyPanes, and one
      // that a person filled keeps its agent.
      selectedAgent = T.paneAgents(here)[0] || here.find((x) => !x.exited)?.name || '';
    }
  }));
  // The person asked Agenity for somebody else: the page in front of them that shows its chat
  // opens theirs. A live conversation goes on with them, whatever is in front of the person.
  onConnect(async (e) => {
    let to = '';
    try { to = JSON.parse(e.data).meta?.agent; } catch {}
    if (!to || !itself()) return;
    const here = itself().name, speaks = aloud.live && aloud.agent === here;
    const shows = T.hasPane(activeWs, 'chat') && document.visibilityState === 'visible' && (openChat() || here) === here;
    if (!speaks && !shows) return;
    if (speaks) aloud.goesTo(to);
    if (shows) { await loadChats(); choose(to); }
  });

  /** Runs once, when it is known how the daemon checks who asks: takes what this browser has kept. */
  function begin() {
    // Load persisted workspaces, else seed the defaults.
    const loaded = T.loadWorkspaces();
    workspaces = T.withNewTabs(loaded && loaded.length ? loaded : T.seedWorkspaces());
    // The first time that there is a Home the page opens on it.
    const savedActive = loaded?.some((w) => T.hasPane(w, 'home')) || !T.hasPane(workspaces[0], 'home') ? T.loadActiveId() : '';
    activeId = (savedActive && workspaces.find((w) => w.id === savedActive)) ? savedActive : workspaces[0].id;
    // An address can name the one to open: /app/#work, /app/#team-room. It counts once.
    const asked = { '#work': '#agents', '#talk': '#team-room' }[location.hash.toLowerCase()] ?? location.hash.toLowerCase(); // the names they had before
    const named = asked && workspaces.find((w) => '#' + w.name.toLowerCase().replace(/\s+/g, '-') === asked);
    if (named) { activeId = named.id; history.replaceState(history.state, '', location.pathname + location.search); }
    // Seed per-workspace focus to the first leaf of each.
    const focusSeed = {};
    for (const w of workspaces) focusSeed[w.id] = T.leaves(w.layout)[0]?.id || '';
    wsFocus = focusSeed;
    persistReady = true;
    defaultViewName = T.loadDefaultViewName();
    if (!(loaded && loaded.length)) startWithSaved();
    if ((size.tight || T.hasPane(activeWs, 'home')) && !named && !stepOfAddress()) opensOn = activeId; // who has asked for a view gets it
  }
  // The view with a star, else the one that the daemon has as "Default", over the first ones. Only
  // where this browser has none of its own yet, and quietly: without either the first ones stay.
  function startWithSaved() {
    if (defaultViewName) applyDefaultViewOnStartup(defaultViewName);
    else applyServerDefaultForNewUser();
  }
  /** Somebody has signed in on a page that has kept nothing yet. */
  function signedInNow() { if (!T.loadWorkspaces()) startWithSaved(); }

  /** Shows the conversation; false when no arrangement has one. A phone shows it before its other panes. */
  function showChat() {
    const chat = workspaces.find((w) => T.hasPane(w, 'chat'));
    if (!chat) return false;
    selectWorkspace(chat.id);
    const { [chat.id]: _, ...rest } = phoneChose;
    phoneChose = rest;
    return true;
  }
  /** A phone shows the pane of this agent as soon as there is one. A desktop has it anyway. */
  function showsFirst(name) { if (size.tight) firstNew = name; }

  return {
    begin, signedInNow,
    get list() { return workspaces; }, get active() { return activeWs; }, get activeId() { return activeId; },
    get selected() { return selectedAgent; }, get focusedSession() { return focusedSession; },
    get focusedLeaf() { return focusedLeafId; }, get maximizedLeaf() { return maximizedLeafId; }, get phoneLeaf() { return phoneLeaf; },
    get roster() { return workRoster; }, get selector() { return showAgentSelector; }, get visible() { return visibleAgents; },
    get peers() { return peers; }, get tasks() { return tasks; },
    showsItself, showChat, showsFirst, selectAgent, openAgentInNewPane, phonePane,
    // the panes
    onFocusLeaf, onSetRatio, onSetFixed, onSplit, onCloseLeaf, onSetAgent, onSetWidget, onMaximizeLeaf, onCollapseLeaf,
    setFocusedLeaf, setMaxLeaf, focusNeighborPane, layout: curLayout,
    // the arrangements
    select: selectWorkspace, selectByIndex: selectWorkspaceByIndex, cycle: cycleWorkspace, add: addWorkspace, duplicate: duplicateWorkspace,
    remove: deleteWorkspace, move: moveWorkspace, reorder: reorderWorkspace,
    get renaming() { return renamingId; }, get newName() { return renameVal; }, set newName(v) { renameVal = v; }, startRename, commitRename, cancelRename,
    // what is saved under a name
    get saved() { return savedViews; }, get busy() { return viewsBusy; }, get saving() { return savingView; },
    get saveName() { return saveViewName; }, set saveName(v) { saveViewName = v; }, get opensWith() { return defaultViewName; },
    loadNames: loadSavedViewNames, beginSaveView, cancelSaveView, commitSaveView, loadSavedView, setDefaultView, usualViews,
  };
}
