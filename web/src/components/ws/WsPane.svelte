<!--
  WsPane — recursive renderer for a workspace's split-tree.

  A `leaf` renders a WsLeaf (any of the 7 pane types). A `split` renders
  two child WsPanes with a draggable divider between them (#7 — every
  split, H and V, resizes via its own splitter). <svelte:self> recurses so
  arbitrarily deep arrangements compose. Each leaf receives a `collapse`
  descriptor derived from its parent split for the chevron affordance (#1).

  All live data (events/peers/tasks) + the focusedSession + the context-menu
  callback are threaded through the recursion unchanged.
-->
<script>
  import WsLeaf from './WsLeaf.svelte';
  import * as T from './layoutWs.js';

  let {
    node,
    sessions = [],
    teams = [],
    memberships = [],
    events = [],
    peers = [],
    tasks = [],
    focusedSession = null,
    selectedAgent = '',
    refused = '',
    focusedLeafId = '',
    onfocusleaf = () => {},
    onsetratio = () => {},
    onsetfixed = () => {},
    onsetagent = () => {},
    onsetwidget = () => {},
    onleafctxmenu = () => {},
    onpickagent = () => {},
    onopenagentnew = () => {},
    onagentctxmenu = () => {},
    onteamctxmenu = () => {},
    canClose = true,
  } = $props();

  // A split with `fixed:'a'|'b'` renders that side at a FIXED pixel width
  // (the other side flexes to fill) so rails like Sessions / Agent-Details
  // are pixel-identical across every workspace tab (#3/#4). Only horizontal
  // rails use this; vertical splits stay ratio-based.
  let fixedSide = $derived(node && node.kind === 'h' && (node.fixed === 'a' || node.fixed === 'b') ? node.fixed : '');
  let fixedPx = $derived(typeof node?.fixedPx === 'number' ? node.fixedPx : 260);

  let container = $state(null);
  let dragging = $state(false);

  function startDrag(ev) {
    ev.preventDefault();
    dragging = true;
    const horiz = node.kind === 'h';
    const rect = container.getBoundingClientRect();
    function onMove(e) {
      const point = e.touches ? e.touches[0] : e;
      if (fixedSide) {
        // Fixed-px rail: drag adjusts the pixel width of the fixed side,
        // clamped sensibly, so the rail stays the operator's chosen size
        // (still pixel-stable across tabs since it's not a ratio).
        const fromLeft = point.clientX - rect.left;
        let px = fixedSide === 'a' ? fromLeft : (rect.width - fromLeft);
        px = Math.max(140, Math.min(640, px));
        onsetfixed(node.id, px);
        return;
      }
      let ratio = horiz ? (point.clientX - rect.left) / rect.width : (point.clientY - rect.top) / rect.height;
      onsetratio(node.id, ratio);
    }
    function onUp() {
      dragging = false;
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
      window.removeEventListener('touchmove', onMove);
      window.removeEventListener('touchend', onUp);
    }
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    window.addEventListener('touchmove', onMove, { passive: false });
    window.addEventListener('touchend', onUp);
  }

  let aPct = $derived(node.kind !== 'leaf' ? (node.ratio ?? 0.5) * 100 : 0);
</script>

{#if node.kind === 'leaf'}
  <WsLeaf
    {node}
    {sessions}
    {teams}
    {memberships}
    {events}
    {peers}
    {tasks}
    {focusedSession}
    {selectedAgent}
    {refused}
    focused={focusedLeafId === node.id}
    {canClose}
    onfocus={() => onfocusleaf(node.id)}
    onsetagent={(name) => onsetagent(node.id, name)}
    onsetwidget={(w) => onsetwidget(node.id, w)}
    onctxmenu={(x, y) => onleafctxmenu(node.id, x, y)}
    {onpickagent}
    {onopenagentnew}
    {onagentctxmenu}
    {onteamctxmenu}
  />
{:else}
  <div class="split {node.kind === 'h' ? 'split-h' : 'split-v'}" bind:this={container}>
    <div
      class="split-side"
      class:rail={fixedSide === 'a'}
      style={fixedSide === 'a' ? `flex:0 0 ${fixedPx}px` : fixedSide === 'b' ? 'flex:1 1 0; min-width:0' : (node.kind === 'h' ? `flex:${aPct} 1 0` : `height:${aPct}%`)}
    >
      <svelte:self
        node={node.a}
        {sessions} {teams} {memberships} {events} {peers} {tasks} {focusedSession} {selectedAgent} {refused}
        {focusedLeafId}
        {onfocusleaf} {onsetratio} {onsetfixed} {onsetagent} {onsetwidget} {onleafctxmenu} {onpickagent} {onopenagentnew} {onagentctxmenu} {onteamctxmenu}
        canClose={true}
      />
    </div>
    {#if node.b}
    <div class="divider {node.kind === 'h' ? 'divider-h' : 'divider-v'} {dragging ? 'is-dragging' : ''}" onmousedown={startDrag} ontouchstart={startDrag} role="separator" aria-orientation={node.kind === 'h' ? 'vertical' : 'horizontal'} aria-label="Resize panes" tabindex="-1">
      <span class="grip"></span>
    </div>
    <div
      class="split-side"
      class:rail={fixedSide === 'b'}
      style={fixedSide === 'b' ? `flex:0 0 ${fixedPx}px` : fixedSide === 'a' ? 'flex:1 1 0; min-width:0' : (node.kind === 'h' ? `flex:${100 - aPct} 1 0` : `height:${100 - aPct}%`)}
    >
      <svelte:self
        node={node.b}
        {sessions} {teams} {memberships} {events} {peers} {tasks} {focusedSession} {selectedAgent} {refused}
        {focusedLeafId}
        {onfocusleaf} {onsetratio} {onsetfixed} {onsetagent} {onsetwidget} {onleafctxmenu} {onpickagent} {onopenagentnew} {onagentctxmenu} {onteamctxmenu}
        canClose={true}
      />
    </div>
    {/if}
  </div>
{/if}

<style>
  .split { display: flex; width: 100%; height: 100%; min-width: 0; min-height: 0; }
  .split-h { flex-direction: row; }
  .split-v { flex-direction: column; }
  .split-side { position: relative; min-width: 0; min-height: 0; overflow: hidden; }

  /* One line. What one takes hold of is wider than it, over both panes. */
  .divider { flex: 0 0 1px; position: relative; background: var(--calm-border); z-index: 4; }
  .grip { position: absolute; transition: background 0.15s ease; }
  .divider-h .grip { inset: 0 -4px; cursor: col-resize; }
  .divider-v .grip { inset: -4px 0; cursor: row-resize; }
  .divider:hover .grip, .divider.is-dragging .grip { background: color-mix(in srgb, var(--calm-accent) 45%, transparent); }

  /* A phone is too narrow for two panes side by side: they stand one above the
     other, and the side rails leave most of the height to the rest (#770). */
  @media (max-width: 719px) {
    .split-h { flex-direction: column; }
    .split-h > .rail { max-height: 30%; }
    .divider-h { pointer-events: none; }
    .divider-h .grip { display: none; }
  }
</style>
