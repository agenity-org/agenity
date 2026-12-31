// layoutWs.js — the WORKSPACES dashboard model.
//
// CORE CONCEPT (OS virtual-desktop, like Windows/Ubuntu workspaces):
//   A WORKSPACE is a named, saved, fully-composed layout — its own
//   recursive split-tree of panes. The operator creates/names/reorders/
//   deletes/duplicates workspaces and switches between them; each is a
//   whole desktop. This subsumes the dock/grid/chat ideas as user-made
//   arrangements.
//
// Two node kinds in a workspace's split-tree (same shape the reused
// CalmPane/CalmLeaf understand, so we can drive them directly):
//   leaf  : { kind:'leaf', id, widget, config }
//   split : { kind:'h'|'v', id, a, b, ratio }   // ratio = size of `a`
//
// PANE TYPES (leaf.widget): sessions | terminal | kanban | events |
//   transcript | changes | inspector | mcplog. Terminal leaves carry
//   config.agent. There are NO special fixed regions — the former roster is
//   now the `sessions` pane type and the former inspector is `inspector`, so
//   the whole desktop is one uniform, resizable, content-changeable tree.
//
// This module is ws-local (no collision with calm/layoutTree.js) and owns
// BOTH the tree algebra AND the per-user workspace persistence to
// localStorage. The seed compositions are just starting points — every
// seeded workspace is editable + deletable.

let _seq = 0;
export function nextId(prefix = 'n') {
  _seq += 1;
  return `${prefix}-${Date.now().toString(36)}-${_seq}`;
}

// ---- pane catalogue (single source of truth for menus + sanitize) ----
// Sessions replaces the old fixed roster; MCP Log moved out of Settings to a
// runtime pane. Every entry here is a generic, composable pane the operator
// can put anywhere in the split-tree.
export const PANE_TYPES = [
  { id: 'home',       label: 'Home' },
  { id: 'chat',       label: 'Chat' },
  { id: 'sessions',   label: 'Agents' },
  { id: 'terminal',   label: 'Terminal' },
  { id: 'inspector',  label: 'Details' },
  { id: 'project',    label: 'State' },
  { id: 'kanban',     label: 'Board' },
  { id: 'events',     label: 'Events' },
  { id: 'transcript', label: 'Team room' },
  { id: 'changes',    label: 'Changes' },
  { id: 'mcplog',     label: 'Tool calls' },
];
const KNOWN = new Set(PANE_TYPES.map((p) => p.id));
const BEFORE = { mesh: 'sessions', tasks: 'transcript' }; // two panes until 0.37, and what shows the nearest to them
const paneOf = (widget) => (KNOWN.has(widget) ? widget : BEFORE[widget] ?? 'terminal');

export function paneMeta(widget) {
  return PANE_TYPES.find((p) => p.id === widget) || PANE_TYPES[0];
}

// ---------------- shared layout constants ----------------
// SESSIONS_W is the FIXED pixel width of the left Sessions pane in EVERY
// seed that has one (Work, Talk) so it reads identically tab-to-tab
// (#3/#4 — operator-reported "Sessions width varies per tab"). It's a
// pixel constant, not a ratio, because ratios scale with the viewport and
// therefore differ between a 16%-Work-split and a 24%-Talk-split.
// DETAILS_W is the matching fixed width for the right Details rail. It is
// deliberately EQUAL to SESSIONS_W so the left (Sessions) and right (Details)
// rails render at identical px — a symmetric frame around the terminal region
// (operator-reported "Details rail wider than Sessions"). Splits carrying
// `fixed:'a'|'b'` + `fixedPx` render that side at a fixed px width (the other
// side flexes) — see WsPane.
export const SESSIONS_W = 260;
export const DETAILS_W = SESSIONS_W;
// Back-compat alias: older call sites referenced AGENT_DETAILS_W. Kept equal
// to DETAILS_W so any lingering reference still yields the symmetric width.
export const AGENT_DETAILS_W = DETAILS_W;

// ---------------- tree constructors ----------------
export function leaf(widget = 'terminal', config = {}) {
  return { kind: 'leaf', id: nextId('leaf'), widget, config };
}
export function hsplit(a, b, ratio = 0.5) { return { kind: 'h', id: nextId('split'), a, b, ratio }; }
export function vsplit(a, b, ratio = 0.5) { return { kind: 'v', id: nextId('split'), a, b, ratio }; }

// fixedSplit makes ONE side a fixed pixel width (the other flexes to fill).
// `which` is 'a' or 'b' — the fixed side. Used for the Sessions / Agent-
// Details rails so they're pixel-identical across every workspace tab. The
// kind is always 'h' (left/right rails). ratio is retained as a sane
// fallback if a consumer ignores the fixed hint.
export function fixedSplit(a, b, which, px) {
  return { kind: 'h', id: nextId('split'), a, b, ratio: which === 'a' ? 0.2 : 0.8, fixed: which, fixedPx: px };
}

// gridOf tiles 1..4 terminal leaves in a BALANCED grid (the auto-managed
// live-agent terminals for the Work view). 1→single, 2→side-by-side,
// 3→one-over-a-pair, 4→2×2. Each config carries the agent name (or {} when
// no agent is available so the pane still renders its "pick agent" state).
// With zero configs it returns ONE empty terminal leaf — the "no agent yet"
// placeholder — so the Work view always shows exactly one terminal pane when
// the team is empty (never the old hardcoded 3).
export function gridOf(configs) {
  const c = (configs && configs.length) ? configs : [{}];
  const L = (cfg) => leaf('terminal', cfg || {});
  if (c.length === 1) return L(c[0]);
  if (c.length === 2) return hsplit(L(c[0]), L(c[1]), 0.5);
  if (c.length === 3) return vsplit(hsplit(L(c[0]), L(c[1]), 0.5), L(c[2]), 0.5);
  // 4 (and any overflow, capped by the caller) → 2×2.
  return vsplit(hsplit(L(c[0]), L(c[1]), 0.5), hsplit(L(c[2]), L(c[3]), 0.5), 0.5);
}

// paneAgents names the agents that a terminal pane may be given without a person
// choosing them: workers that run, oldest first. This is the only such rule. A
// supervising agent, or one that no longer runs, is shown only when picked. One that
// is being started again keeps its pane. The lead before and the one after it have none: for
// the person there is one lead.
export function paneAgents(sessions) {
  return (sessions || [])
    .filter((s) => !s.exited && (s.live !== false || s.coming_back?.state === 'starting') && s.role !== 'shepherd' && !['next', 'before'].includes(s.shift))
    .sort(byAge)
    .map((s) => s.name);
}

// byAge puts the oldest agent first. created_at is the start of its last run: by that,
// an agent would go to the end each time it is started again.
const age = (s) => s.agent_created_at || s.created_at || '';
export const byAge = (a, b) => age(a).localeCompare(age(b)) || (a.name || '').localeCompare(b.name || '');

// AUTO_REGION marks the split whose `a` side is the DASHBOARD-MANAGED terminal
// region of the Work view — the centre column between the Sessions (left) and
// Details (right) rails. The dashboard reactively rebuilds that `a` subtree to
// a balanced grid of up-to-4 live, non-shepherd agent terminals as the roster
// changes (count-driven auto-fill). The marker rides on the SPLIT (not a leaf)
// so it survives the subtree being rebuilt out from under it. It is dropped
// the moment the operator manually edits the Work layout (per-workspace manual
// flag) so we never clobber their arrangement.
export const AUTO_REGION = 'work';

// findAutoRegionSplit returns the split node carrying autoRegion === AUTO_REGION
// (the managed terminal region's parent), or null. The managed terminal subtree
// is that split's `a` child.
export function findAutoRegionSplit(node) {
  if (!node || node.kind === 'leaf') return null;
  if (node.autoRegion === AUTO_REGION) return node;
  return findAutoRegionSplit(node.a) || findAutoRegionSplit(node.b);
}

// setAutoRegionChild replaces the `a` child of the auto-region split with
// `subtree` (the freshly-built terminal grid), immutably. No-op (returns the
// tree unchanged) when there is no auto-region split.
export function setAutoRegionChild(tree, subtree) {
  function rec(node) {
    if (!node || node.kind === 'leaf') return node;
    if (node.autoRegion === AUTO_REGION) return { ...node, a: subtree };
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}

// A fresh workspace leads with a Sessions pane beside a terminal so the
// operator can immediately reach agents (no fixed roster exists anymore).
// The Sessions rail is the shared fixed width.
export function defaultLayout() { return fixedSplit(leaf('sessions', {}), leaf('terminal', {}), 'a', SESSIONS_W); }

// ---------------- tree algebra (immutable rebuilds → $state fires) ----
export function leaves(node, out = []) {
  if (!node) return out;
  if (node.kind === 'leaf') { out.push(node); return out; }
  leaves(node.a, out);
  leaves(node.b, out);
  return out;
}
export function findLeaf(node, id) {
  if (!node) return null;
  if (node.kind === 'leaf') return node.id === id ? node : null;
  return findLeaf(node.a, id) || findLeaf(node.b, id);
}
export function countLeaves(node) { return leaves(node).length; }

// kindOf is what a view is for, by the panes that it holds: its sign in the bar, and its place there.
export function kindOf(w) {
  const has = (widget) => hasPane(w, widget);
  return has('chat') ? 'chat' : has('project') ? 'project' : has('transcript') ? 'room' : has('kanban') ? 'board'
    : has('sessions') ? 'agents' : has('changes') ? 'changes' : has('terminal') ? 'terminal' : 'view';
}
export function splitLeaf(tree, leafId, dir, newWidget = 'terminal', newConfig = {}) {
  const fresh = leaf(newWidget, newConfig);
  function rec(node) {
    if (!node) return node;
    if (node.kind === 'leaf') {
      if (node.id !== leafId) return node;
      return { kind: dir, id: nextId('split'), a: node, b: fresh, ratio: 0.5 };
    }
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return { tree: rec(tree), newId: fresh.id };
}

// replaceLeaf swaps the leaf with `leafId` for an arbitrary subtree
// (`subtree`). Used to graft the auto-opened terminal grid in place of the
// Work seed's placeholder terminal (#3). Immutable rebuild.
export function replaceLeaf(tree, leafId, subtree) {
  function rec(node) {
    if (!node) return node;
    if (node.kind === 'leaf') return node.id === leafId ? subtree : node;
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}

export function removeLeaf(tree, leafId) {
  function rec(node) {
    if (!node) return node;
    if (node.kind === 'leaf') return node;
    const a = rec(node.a);
    const b = rec(node.b);
    if (node.a.kind === 'leaf' && node.a.id === leafId) return b;
    if (node.b?.kind === 'leaf' && node.b.id === leafId) return a;
    return { ...node, a, b };
  }
  return rec(tree) || defaultLayout();
}

export function setLeafConfig(tree, leafId, config) {
  function rec(node) {
    if (!node) return node;
    if (node.kind === 'leaf') {
      if (node.id !== leafId) return node;
      return { ...node, config: { ...node.config, ...config } };
    }
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}

// newNames are the agents that have another name than before: the old name to the new. When
// another agent has the old name now, as the next lead does, what belongs to the name stays.
export function newNames(before, now) {
  const taken = new Set((now || []).map((s) => s.name));
  const was = new Map((before || []).filter((s) => s.agent_id).map((s) => [s.agent_id, s.name]));
  return new Map((now || []).filter((s) => was.has(s.agent_id) && was.get(s.agent_id) !== s.name && !taken.has(was.get(s.agent_id))).map((s) => [was.get(s.agent_id), s.name]));
}
// followNames gives each pane of a renamed agent its new name. A pane finds its agent by it.
export function followNames(layout, names) {
  return leaves(layout).filter((l) => names.has(l.config?.agent))
    .reduce((tree, l) => setLeafConfig(tree, l.id, { agent: names.get(l.config.agent) }), layout);
}
export function setLeafWidget(tree, leafId, widget, config = {}) {
  function rec(node) {
    if (!node) return node;
    if (node.kind === 'leaf') {
      if (node.id !== leafId) return node;
      return { ...node, widget, config };
    }
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}
export function setSplitRatio(tree, splitId, ratio) {
  const r = Math.max(0.12, Math.min(0.88, ratio));
  function rec(node) {
    if (!node || node.kind === 'leaf') return node;
    if (node.id === splitId) return { ...node, ratio: r };
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}
// setSplitFixedPx updates the pixel width of a fixed-rail split (the value
// set by dragging a fixed-rail divider). Clamped to a sane range.
export function setSplitFixedPx(tree, splitId, px) {
  const p = Math.max(140, Math.min(640, px));
  function rec(node) {
    if (!node || node.kind === 'leaf') return node;
    if (node.id === splitId && (node.fixed === 'a' || node.fixed === 'b')) return { ...node, fixedPx: p };
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}

export function parentOf(tree, leafId) {
  function rec(node) {
    if (!node || node.kind === 'leaf') return null;
    if (node.a?.kind === 'leaf' && node.a.id === leafId) return { split: node, side: 'a' };
    if (node.b?.kind === 'leaf' && node.b.id === leafId) return { split: node, side: 'b' };
    return rec(node.a) || rec(node.b);
  }
  return rec(tree);
}

// Collapse a leaf along its parent split axis: drive the split ratio to an
// extreme; expand restores the saved pre-collapse ratio. (#1 arrow-collapse
// for panes inside a workspace.)
export function collapseLeaf(tree, leafId, makeSmall) {
  const p = parentOf(tree, leafId);
  if (!p) return tree;
  const { split, side } = p;
  function rec(node) {
    if (!node || node.kind === 'leaf') return node;
    if (node.id === split.id) {
      // Fixed-px rail: collapse/expand by toggling the pixel width of the
      // fixed side (the renderer ignores ratio for fixed splits, so driving
      // ratio alone would do nothing). Only the FIXED side collapses.
      if (node.fixed === 'a' || node.fixed === 'b') {
        if (side !== node.fixed) return node;   // flex side can't collapse a rail
        if (makeSmall) {
          return { ...node, fixedPx: 12, _prevFixedPx: typeof node.fixedPx === 'number' ? node.fixedPx : 260 };
        }
        const prevPx = typeof node._prevFixedPx === 'number' ? node._prevFixedPx : 260;
        const { _prevFixedPx, ...rest } = node;
        return { ...rest, fixedPx: prevPx };
      }
      if (makeSmall) {
        const ratio = side === 'a' ? 0.04 : 0.96;
        return { ...node, ratio, _prevRatio: node.ratio ?? 0.5 };
      }
      const prev = typeof node._prevRatio === 'number' ? node._prevRatio : (node.ratio ?? 0.5);
      const ratio = prev > 0.9 || prev < 0.1 ? 0.5 : prev;
      const { _prevRatio, ...rest } = node;
      return { ...rest, ratio };
    }
    return { ...node, a: rec(node.a), b: rec(node.b) };
  }
  return rec(tree);
}
export function collapsedSide(split) {
  if (!split || split.kind === 'leaf') return '';
  // Fixed-px rail: collapsed when the fixed side is driven to its sliver px.
  if (split.fixed === 'a' || split.fixed === 'b') {
    return (typeof split.fixedPx === 'number' && split.fixedPx <= 20) ? split.fixed : '';
  }
  const r = split.ratio ?? 0.5;
  if (r <= 0.06) return 'a';
  if (r >= 0.94) return 'b';
  return '';
}

// ---------------- how a tree is drawn in the room that there is ----------------
// An arrangement is made on one screen and looked at on others. The tree that the person made stays as it is, and fitTo
// says how it is drawn in w by h pixels, so that each pane has at least what it needs (`need(leaf)`: { w, h }). As many
// panes as can be read are in sight: those with no room beside each other stand one above the other, and those with no
// room there either share a place, one at a time, with their names above it: { kind: 'one', id, leaves }. The rails at the
// sides never go above or below something. What comes out depends on the room and on what the person made, never on what a
// pane measures of itself: so nothing that a terminal does can change it back and forth.
const NAMES = 49; // the names above a place that several share (PhoneTabs)
const TURNED = 1, HIDDEN = 100; // what it costs to draw a split the other way round, and for each pane that is not in sight

export function fitTo(tree, w, h, need) {
  const [best] = ways(tree, w, h, need);
  return best ? drawn(best, w, h) : { kind: 'one', id: tree.id, leaves: leaves(tree) };
}
/** The places in what is drawn that several panes share. */
export function shared(node) {
  if (!node || node.kind === 'leaf') return [];
  return node.kind === 'one' ? [node] : [...shared(node.a), ...shared(node.b)];
}

// Every way to draw it that has room, with the least that it needs, the nearest to what the person made first.
function ways(node, w, h, need) {
  if (node.kind === 'leaf') { const least = need(node); return least.w <= w && least.h <= h ? [{ node, ...least, cost: 0 }] : []; }
  const found = [];
  if (!node.b) found.push(...ways(node.a, w, h, need).map((a) => ({ node, a, w: a.w, h: a.h, cost: a.cost })));
  else {
    const small = collapsedSide(node);
    const side = (is) => {
      if (small === is) return [{ node: node[is], w: node.fixed ? node.fixedPx : Math.ceil(w * 0.04), h: 0, cost: 0 }]; // it shows nothing, and stays so
      const all = ways(node[is], w, h, need);
      return node.fixed === is && node[is].kind === 'leaf' && node[is].widget !== 'terminal' ? all.map((x) => ({ ...x, w: Math.min(x.w, node.fixedPx) })) : all; // as narrow as the person made it
    };
    const second = side('b');
    for (const a of side('a')) {
      for (const b of second) {
        for (const kind of node.kind === 'h' && !node.fixed ? ['h', 'v'] : [node.kind]) {
          const least = kind === 'h' ? { w: a.w + b.w + 1, h: Math.max(a.h, b.h) } : { w: Math.max(a.w, b.w), h: a.h + b.h + 1 };
          if (least.w <= w && least.h <= h) found.push({ node, kind, a, b, ...least, cost: a.cost + b.cost + (kind === node.kind ? 0 : TURNED) });
        }
      }
    }
  }
  const all = leaves(node), needs = all.map(need), least = { w: Math.max(...needs.map((n) => n.w)), h: NAMES + Math.max(...needs.map((n) => n.h)) };
  if (all.length > 1 && least.w <= w && least.h <= h) found.push({ node: { kind: 'one', id: node.id, leaves: all }, ...least, cost: HIDDEN * (all.length - 1) });
  found.sort((x, y) => x.cost - y.cost);
  return found.filter((x, i) => !found.slice(0, i).some((y) => y.w <= x.w && y.h <= x.h)); // one that costs more is worth it only for less room
}
// The tree of one of these ways. The room between two panes is divided as the person did it, as far as both keep their least.
function drawn({ node, kind, a, b }, w, h) {
  if (!a) return node;
  if (!b) return { ...node, a: drawn(a, w, h) };
  const across = kind === 'h', room = (across ? w : h) - 1, turned = kind !== node.kind, leastA = across ? a.w : a.h, leastB = across ? b.w : b.h;
  const wish = node.fixed === 'a' ? node.fixedPx : node.fixed === 'b' ? room - node.fixedPx : turned ? (room * leastA) / (leastA + leastB) : room * (node.ratio ?? 0.5);
  const first = collapsedSide(node) ? wish : Math.max(leastA, Math.min(room - leastB, wish));
  const [inA, inB] = across ? [[first, h], [room - first, h]] : [[w, first], [w, room - first]];
  const out = { ...node, kind, turned, a: drawn(a, ...inA), b: drawn(b, ...inB) };
  return node.fixed ? { ...out, fixedPx: node.fixed === 'a' ? first : room - first } : { ...out, ratio: first / room };
}

// ---------------- sanitize (defend persistence loads) ----------------
export function sanitizeNode(node) {
  if (!node || typeof node !== 'object') return null;
  if (node.kind === 'leaf') {
    const widget = paneOf(node.widget);
    return { kind: 'leaf', id: typeof node.id === 'string' ? node.id : nextId('leaf'), widget, config: (node.config && typeof node.config === 'object') ? node.config : {} };
  }
  if (node.kind === 'h' || node.kind === 'v') {
    const a = sanitizeNode(node.a);
    const b = sanitizeNode(node.b);
    if (!a && !b) return null;
    if (!a) return b;
    if (!b) return node.autoRegion === AUTO_REGION ? { ...vsplit(a, null, 1), autoRegion: AUTO_REGION } : a;
    // Clamp the ratio away from the degenerate extremes (0 / 1 / NaN /
    // negative) that would render ONE side at zero size → the "View is empty
    // / unreadable" / blank-pane bug (#3). The [0.02,0.98] band still
    // preserves the deliberate 0.04/0.96 collapse values.
    let ratio = typeof node.ratio === 'number' && isFinite(node.ratio) ? node.ratio : 0.5;
    ratio = Math.max(0.02, Math.min(0.98, ratio));
    const out = { kind: node.kind, id: typeof node.id === 'string' ? node.id : nextId('split'), a, b, ratio };
    if (typeof node._prevRatio === 'number') out._prevRatio = node._prevRatio;
    // Preserve the fixed-pixel rail hint across persistence loads so the
    // Sessions / Agent-Details widths survive a reload (#3/#4).
    if ((node.fixed === 'a' || node.fixed === 'b') && typeof node.fixedPx === 'number') {
      out.fixed = node.fixed; out.fixedPx = node.fixedPx;
      if (typeof node._prevFixedPx === 'number') out._prevFixedPx = node._prevFixedPx;
    }
    // Preserve the auto-managed-terminal-region marker across reloads so the
    // count-driven Work auto-fill keeps targeting the right split (#4).
    if (node.autoRegion === AUTO_REGION) out.autoRegion = AUTO_REGION;
    return out;
  }
  return null;
}

// Deep-clone a tree with FRESH ids on every node. Used when duplicating a
// workspace: the copy is an independent desktop, so its node ids must not
// collide with the source (per-workspace focus/maximize keys by leaf id, and
// findLeaf returns the first id match — colliding ids would cross-link them).
export function cloneTreeFreshIds(node) {
  if (!node || typeof node !== 'object') return null;
  if (node.kind === 'leaf') {
    const widget = paneOf(node.widget);
    return { kind: 'leaf', id: nextId('leaf'), widget, config: { ...(node.config || {}) } };
  }
  if (node.kind === 'h' || node.kind === 'v') {
    const a = cloneTreeFreshIds(node.a);
    const b = cloneTreeFreshIds(node.b);
    if (!a && !b) return defaultLayout();
    if (!a) return b;
    if (!b) return node.autoRegion === AUTO_REGION ? { ...vsplit(a, null, 1), autoRegion: AUTO_REGION } : a;
    const ratio = typeof node.ratio === 'number' ? node.ratio : 0.5;
    const out = { kind: node.kind, id: nextId('split'), a, b, ratio };
    if ((node.fixed === 'a' || node.fixed === 'b') && typeof node.fixedPx === 'number') {
      out.fixed = node.fixed; out.fixedPx = node.fixedPx;
    }
    if (node.autoRegion === AUTO_REGION) out.autoRegion = AUTO_REGION;
    return out;
  }
  return defaultLayout();
}

// workSeedLayout builds the Work view's split-tree:
//   Sessions(fixed 260px) | [ AUTO-REGION: terminals | Details(fixed 260px) ]
// Both rails are FIXED px and EQUAL width (SESSIONS_W === DETAILS_W) so they
// frame the centre symmetrically across every tab. The centre column (the
// auto-region split's `a` child) starts as a SINGLE empty terminal — the
// "no agent yet" placeholder — and the dashboard reactively rebuilds it into a
// balanced grid of up-to-4 live-agent terminals as the roster grows
// (count-driven), until the operator manually edits the Work layout. The inner
// split carries autoRegion === AUTO_REGION so the dashboard can find + rebuild
// the region without disturbing either rail.
function workSeedLayout() {
  const inner = fixedSplit(leaf('terminal', {}), leaf('inspector', {}), 'b', DETAILS_W);
  inner.autoRegion = AUTO_REGION;
  return fixedSplit(leaf('sessions', {}), inner, 'a', SESSIONS_W);
}

// terminalSeedLayout is a FULL-WIDTH pure auto-region terminal grid (no rails).
// The whole tab is the count-driven live-agent grid — the split's `a` child is
// the managed grid, `b` is a thin zero-width sentinel the renderer collapses so
// the grid fills the tab. We mark a wrapping split (not a bare leaf) so the
// autoRegion marker can ride a split and survive the subtree being rebuilt.
function terminalSeedLayout() {
  // Wrap the managed grid as the `a` side of a vertical split whose `b` is a
  // tiny collapsed events strip; this gives the autoRegion marker a split to
  // ride while keeping the terminals dominant. Operators can grow `b` if they
  // want a log under the grid.
  return { ...vsplit(leaf('terminal', {}), null, 1), autoRegion: AUTO_REGION };
}

// retrofitAutoRegion upgrades a layout that predates the autoRegion marker
// (e.g. a server-saved "Default" view stored before v6) so the count-driven
// terminal auto-fill (syncAutoTerminalRegions) can manage its terminals. The
// pre-v6 blobs carry NO autoRegion marker, so without this their terminals are
// static (the frozen-grid bug). Returns a NEW layout (immutable); the input is
// not mutated.
//
// IDEMPOTENT: if the layout already carries an autoRegion split anywhere, it's
// returned UNCHANGED — a v6+ blob is already correct.
//
// RULE:
//   PURE-terminal layout (every leaf is a `terminal`, like the "Terminal" tab
//     h(terminal | v(terminal | terminal))): the WHOLE region is the managed
//     grid. We wrap the existing tree as the `a` child of a fresh split that
//     carries autoRegion === AUTO_REGION — matching the shape
//     terminalSeedLayout() produces and that syncAutoTerminalRegions expects
//     (it rebuilds the marked split's `a` child into gridOf(liveAgents)). The
//     wrapper's `b` is a thin collapsed events strip so the grid dominates.
//   MIXED layout (terminals beside transcript/inspector/etc., like "Work"):
//     left as-is — a single bound terminal, NOT a forced grid inside a mixed
//     pane. (We do NOT guess which terminal inside a composed desktop should
//     become the auto-region; forcing a grid there would clobber the operator's
//     deliberate composition.)
export function retrofitAutoRegion(layout) {
  if (!layout || typeof layout !== 'object') return layout;
  // Already marked anywhere → v6+ shape; leave untouched (idempotent).
  if (findAutoRegionSplit(layout)) return layout;

  const all = leaves(layout);
  if (!all.length) return layout;
  const pureTerminal = all.every((l) => l.widget === 'terminal');
  if (!pureTerminal) return layout;   // MIXED → single bound terminal, as-is

  // PURE-terminal → make the whole region the auto-managed grid. Mirror
  // terminalSeedLayout(): a vsplit whose `a` is the managed grid (the existing
  // pure-terminal tree, which syncAutoTerminalRegions will rebuild count-driven)
  // and whose `b` is a thin collapsed events strip, carrying the marker.
  return { ...vsplit(layout, null, 1), autoRegion: AUTO_REGION };
}

// ---------------- seed compositions ----------------
// The editable/deletable starting desktops — the global first-run default for
// EVERY operator (installed fresh on the v6 re-seed; see loadWorkspaces). Just
// compositions; the operator can rebuild them freely. Agents leads with a
// Sessions pane, so that agents are reachable out of the box; Terminal is a pure agent wall.
//   Agents — Sessions(260px) | terminals | Details(260px).
//     Agent list on the far left, the dashboard-managed live-terminal region
//     in the centre (1 pane empty, growing to a balanced up-to-4 grid as the
//     team grows), the focused agent's Details on the right. Both rails are
//     fixed + EQUAL width (SESSIONS_W === DETAILS_W).
//   Terminal — a full-width pure auto-region terminal grid (same count-driven
//     centre, no rails) for an at-a-glance wall of live agents.
//   Changes — what the chosen agent changed (WsChanges). It names the agent itself.
// What a person looks at every day, the conversation, the state, the Team room and the board, is a place of the page (docs/adr/0034).
export function seedWorkspaces() {
  return [
    {
      id: nextId('ws'),
      name: AGENTS,
      layout: workSeedLayout(),
    },
    {
      id: nextId('ws'),
      name: 'Terminal',
      layout: terminalSeedLayout(),
    },
    changesTab(),
  ];
}

const AGENTS = 'Agents';
function changesTab() { return { id: nextId('ws'), name: 'Changes', layout: leaf('changes', {}) }; }

// withNewTabs adds an arrangement that came later to those that were made before there was one. It
// does so once in a browser: who closes such a one does not get it again. `anyway` is for those
// that take the place of the first ones.
const NEW_TABS = [['changes', 'ws-changes-tab', changesTab]];
export const hasPane = (w, widget) => leaves(w.layout).some((l) => l.widget === widget);
export function withNewTabs(list, anyway = false) {
  list = list.filter((w) => !isPlace(w)).map((w) => (w.name === 'Work' && hasPane(w, 'sessions') ? { ...w, name: AGENTS } : w));
  if (!list.length) return seedWorkspaces();
  for (const [widget, key, make] of NEW_TABS) {
    try {
      if (!anyway && localStorage.getItem(key)) continue;
      localStorage.setItem(key, 'added');
    } catch { continue; }
    if (list.some((w) => leaves(w.layout).some((l) => l.widget === widget))) continue;
    list = [...list, make()];
  }
  return anyway ? list : inNewOrder(list);
}

// The usual views of before 0.38 that are places of the page now. One that a person has changed stays an arrangement.
const shape = (n) => (!n || n.kind === 'leaf' ? n?.widget : `${n.kind}(${shape(n.a)},${shape(n.b)})`);
const PLACES = { Home: ['home'], Chat: ['chat'], Project: ['project'], 'Team room': ['transcript', 'h(sessions,transcript)'], Talk: ['transcript', 'h(sessions,transcript)'], Board: ['kanban', 'h(kanban,v(events,mcplog))'] };
const isPlace = (w) => Object.hasOwn(PLACES, w.name) && PLACES[w.name].includes(shape(w.layout));

// inNewOrder puts those of before 0.32 into the order of the list, once in a browser, and takes the pane with what the
// program notes away from below the terminals, where nobody has changed it.
const SEEDS = [AGENTS, 'Terminal', 'Changes'];
function inNewOrder(list) {
  try {
    if (localStorage.getItem('ws-bar')) return list;
    localStorage.setItem('ws-bar', 'sorted');
  } catch { return list; }
  const at = (w) => (SEEDS.includes(w.name) ? SEEDS.indexOf(w.name) : SEEDS.length); // a person's own come last
  return list.map((w) => (w.name === 'Terminal' && w.layout.autoRegion && w.layout.b?.widget === 'events' ? { ...w, layout: { ...w.layout, b: null, ratio: 1 } } : w))
    .sort((a, b) => at(a) - at(b));
}

// usualViews is the list with those of the first ones that are missing in it.
export function usualViews(list) {
  const kinds = new Set(list.map(kindOf));
  return [...list, ...seedWorkspaces().filter((w) => !kinds.has(kindOf(w)))];
}

// ---------------- persistence (per-user → localStorage) ----------------
// Keyed so the data survives reloads. We persist the full workspace list,
// the active index, and per-workspace focus/maximize hints.
//
// v6: FORCE-RESEED to the canonical dynamic default for EVERY operator. The
// pre-v6 "migrate the customised local layout forward" path is the bug: an
// operator's hand-arranged / migrated-forward layout carries NO
// autoRegion==='work' marker, so syncAutoTerminalRegions skips it and the
// terminal grid stays frozen (the operator's reported "stuck at 3 panes"). On
// v6 absence we therefore ALWAYS install the fresh canonical seed (Work /
// Terminal / Talk / Board — all dynamic where it matters) and DROP the
// migrate-forward branches entirely. The operator's durable, server-saved
// named views are untouched and still loadable separately via the Views menu.
// v5 was equal-width rails + count-driven region but only ever reached
// fresh-cleared users; v4..v2 are the older shapes whose migrate-forward path
// we are now deliberately abandoning.
const STORE_KEY = 'ws-workspaces-v6';
const ACTIVE_KEY = 'ws-active-v6';
const ACTIVE_KEY_V5 = 'ws-active-v5';
const ACTIVE_KEY_V4 = 'ws-active-v4';
const ACTIVE_KEY_V3 = 'ws-active-v3';
const ACTIVE_KEY_V2 = 'ws-active-v2';

// DEFAULT_VIEW_KEY persists the NAME of a saved view the operator marked as
// their startup default (#3). When set + that view loads cleanly it takes
// precedence over the hardcoded seeds on first paint.
const DEFAULT_VIEW_KEY = 'ws-default-view-v4';
export function loadDefaultViewName() { try { return localStorage.getItem(DEFAULT_VIEW_KEY) || ''; } catch { return ''; } }
export function saveDefaultViewName(name) { try { if (name) localStorage.setItem(DEFAULT_VIEW_KEY, name); else localStorage.removeItem(DEFAULT_VIEW_KEY); } catch {} }

function parseStored(raw) {
  try {
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed) || parsed.length === 0) return null;
    const out = [];
    for (const w of parsed) {
      const layout = sanitizeNode(w?.layout) || defaultLayout();
      const ws = {
        id: typeof w?.id === 'string' ? w.id : nextId('ws'),
        name: (typeof w?.name === 'string' && w.name.trim()) ? w.name : 'Workspace',
        layout,
      };
      // workManual: once the operator manually edits a Work-style layout, the
      // count-driven terminal auto-fill (#4) stops touching it. Persist the
      // flag so the arrangement survives a reload as the operator left it.
      if (w?.workManual === true) ws.workManual = true;
      out.push(ws);
    }
    return out.length ? out : null;
  } catch { return null; }
}

// sanitizeWorkspaceList takes a raw workspaces array (e.g. a saved-view blob
// loaded from the server) and returns the same sanitized/migrated shape that
// loadWorkspaces produces from localStorage — valid layouts, ids backfilled,
// names defaulted. Returns null when the input isn't a usable list. Shared so
// server-loaded named views go through the exact same algebra as local ones.
export function sanitizeWorkspaceList(list) {
  // Accept the canonical array shape AND tolerate two legacy/edge shapes a
  // saved-view blob can take so a loaded view ALWAYS renders (#3 empty-view
  // fix): an object wrapper `{workspaces:[…]}` and a single workspace object
  // `{id,name,layout}`. Anything else → null (caller flashes + keeps current).
  if (list && !Array.isArray(list) && typeof list === 'object') {
    if (Array.isArray(list.workspaces)) list = list.workspaces;
    else if (list.layout || list.name) list = [list];
  }
  if (!Array.isArray(list) || list.length === 0) return null;
  const all = parseStored(JSON.stringify(list));
  return all && (all.filter((w) => !isPlace(w)).length ? all.filter((w) => !isPlace(w)) : seedWorkspaces());
}

export function loadWorkspaces() {
  try {
    // v6 FORCE-RESEED. Only a v6 store is honoured: a v6 store is EITHER the
    // freshly-installed canonical seed OR an arrangement the operator made
    // AFTER v6 shipped (both correct, both carry the autoRegion marker on the
    // Work/Terminal tabs). When there is NO v6 store yet — including every
    // operator carrying a stale v5/v4/v3/v2 layout — we return null so the
    // caller installs the fresh canonical seed. We deliberately DROP the
    // pre-v6 migrate-forward path: those layouts are the static, marker-less
    // trees that froze the terminal grid. The operator's durable named views
    // (server-side) are unaffected and still loadable from the Views menu.
    const v6 = localStorage.getItem(STORE_KEY);
    if (v6) return parseStored(v6);
    return null;   // no v6 store → caller seeds the canonical dynamic default
  } catch { return null; }
}

export function saveWorkspaces(workspaces) {
  try {
    // Strip transient _prevRatio is fine to keep; it's serializable.
    localStorage.setItem(STORE_KEY, JSON.stringify(workspaces));
  } catch {}
}

export function loadActiveId() {
  try { return localStorage.getItem(ACTIVE_KEY) || localStorage.getItem(ACTIVE_KEY_V5) || localStorage.getItem(ACTIVE_KEY_V4) || localStorage.getItem(ACTIVE_KEY_V3) || localStorage.getItem(ACTIVE_KEY_V2) || ''; } catch { return ''; }
}
export function saveActiveId(id) {
  try { localStorage.setItem(ACTIVE_KEY, id || ''); } catch {}
}
