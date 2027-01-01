<!--
  Watch: who works as terminals, side by side with other panes: one of the three ways of Team to see them (docs/adr/0069). An arrangement is a named tree of panes that the person can split, resize, collapse, close and
  save. Which there are and their order stay in this browser (components/ws/desks.svelte.js); the one that is open stands in the address.
  Ctrl+` goes to the next one, Ctrl+Alt with an arrow to the pane beside, Escape makes a pane small again.
-->
<script module>
  import { tick, untrack } from 'svelte';
  import { makeDesks } from '../ws/desks.svelte.js';
  // They are made once for the whole page, so that somebody who comes back finds each pane as they left it.
  let desks;
  const theDesks = () => { if (!desks) $effect.root(() => { untrack(() => { desks = makeDesks(); desks.begin(); }); }); return desks; };
</script>

<script>
  import Icon from '../Icon.svelte';
  import WsPane from '../ws/WsPane.svelte';
  import * as T from '../ws/layoutWs.js';
  import { agentIdentity } from '../../lib/agentIdentity.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { w } from '../../words/index.js';
  import { agentMenu, menuAt, showMenu, teamMenu } from '../../frame/does.svelte.js';
  import { lastAgent, sees } from '../../frame/last.svelte.js';
  import Later from '../../frame/Later.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Tabs from '../../parts/Tabs.svelte';
  import { hows, tabsOf } from './tabs.js';
  import { followAutomations, shows, whoRuns } from './team.svelte.js';

  let { nobody = false, asks = $bindable(false), onstarted = () => {} } = $props();
  const d = theDesks(), f = w.frame, now = $derived(d.active);
  const { selectAgent } = d;
  untrack(() => d.looked(lastAgent()));
  $effect(() => followAutomations(here.project)); // how many come by themselves stands in the tabs
  const chooses = (how) => { shows.how = how; if (how !== 'terminals') go(to('team')); };
  $effect(() => sees(d.selected));
  // How many panes are in sight goes by the room. The keyboard of a tablet takes some of it for a moment, and changes nothing about them.
  let wide = $state(0), high = $state(0);
  $effect(() => { const room = { w: wide, h: high }; untrack(() => { if (wide && high && !(size.keyboard && d.shown)) d.room = room; }); });

  // The address says which one is open. Without a name, or with the name of one that is gone, it is the one of last time.
  const named = (of) => of.name.toLowerCase().replace(/\s+/g, '-');
  $effect(() => {
    if (here.place !== 'watch' || !d.active) return;
    const asked = here.what, is = named(d.active) === asked ? d.active : d.list.find((one) => named(one) === asked);
    untrack(() => { if (is) d.select(is.id); else { d.opensTerminals(); go(to('watch', named(d.active)), { replace: true }); } });
  });
  const open = (id) => { d.select(id); go(to('watch', named(d.list.find((one) => one.id === id)))); };
  /** Something that opens another one, or gives it another name. */
  const does = (what) => () => { what(); go(to('watch', named(d.active)), { replace: true }); };

  let sheet = $state(''); // 'name' or 'saved'
  const choose = (e) => menuAt(e, (label, x, y) => showMenu(label, x, y, [
    ...d.list.map((one) => ({ label: one.name, icon: T.kindOf(one), checked: one.id === d.activeId, onpick: () => open(one.id) })),
    null,
    { label: f.newOne, icon: 'plus', onpick: does(d.add) },
    { label: f.saved, icon: 'view', onpick: () => { d.loadNames(); d.beginSaveView(); sheet = 'saved'; } },
    { label: f.usual, icon: 'reload', onpick: d.usualViews },
  ]), f.arrangements);
  const change = (e) => menuAt(e, (label, x, y) => {
    const at = d.list.findIndex((one) => one.id === d.activeId);
    showMenu(label, x, y, [
      { label: f.rename, onpick: () => { d.startRename(d.activeId); sheet = 'name'; } },
      { label: f.duplicate, onpick: does(() => d.duplicate(d.activeId)) },
      { label: f.up, disabled: at <= 0, onpick: () => d.move(d.activeId, -1) },
      { label: f.down, disabled: at >= d.list.length - 1, onpick: () => d.move(d.activeId, 1) },
      { label: f.addPane, onpick: () => d.onSplit(T.leaves(now.layout)[0].id, 'h') },
      null,
      { label: f.remove, danger: true, disabled: d.list.length <= 1, onpick: does(() => d.remove(d.activeId)) },
    ]);
  }, now.name);
  function paneMenu(leafId, x, y) {
    d.setFocusedLeaf(leafId);
    const alone = !T.parentOf(d.layout(), leafId);
    showMenu(f.pane, x, y, [
      { label: f.splitRight, onpick: () => d.onSplit(leafId, 'h') },
      { label: f.splitDown, onpick: () => d.onSplit(leafId, 'v') },
      { label: f.collapse(alone), disabled: alone, onpick: () => d.onCollapseLeaf(leafId) },
      { label: f.maximize(d.maximizedLeaf === leafId), onpick: () => d.onMaximizeLeaf(leafId) },
      { label: f.closePane, danger: true, disabled: T.countLeaves(d.layout()) <= 1, onpick: () => d.onCloseLeaf(leafId) },
    ]);
  }
  const closes = () => { d.cancelRename(); d.cancelSaveView(); sheet = ''; };
  /** One writes in it at once. */
  const first = (field) => { tick().then(() => { field.focus(); field.select(); }); };
  const rename = (e) => { e.preventDefault(); d.commitRename(); sheet = ''; go(to('watch', named(d.active)), { replace: true }); };
  const save = (e) => { e.preventDefault(); d.commitSaveView().then(() => d.beginSaveView()); };
  const load = async (name) => { await d.loadSavedView(name); closes(); go(to('watch', named(d.active)), { replace: true }); };

  function onkeydown(e) {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(e.target?.tagName || '') || e.target?.isContentEditable;
    if (!typing && (e.ctrlKey || e.metaKey)) {
      const side = e.altKey && { ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down' }[e.key];
      if (side) { e.preventDefault(); d.focusNeighborPane(side); return; }
      const step = e.altKey ? 0 : e.key === '`' ? 1 : e.key === 'Tab' ? (e.shiftKey ? -1 : 1) : 0;
      if (step) { e.preventDefault(); does(() => d.cycle(step))(); return; }
    }
    if (e.key === 'Escape' && d.maximizedLeaf) d.setMaxLeaf('');
  }
</script>

<svelte:window {onkeydown} />

<header class="head of-place">
  {#if size.tight}<Button sign="back" label={w.team.toSteps} onclick={() => chooses('steps')} />{/if}
  <h1>{f.team}</h1>
  {#if !size.tight}
    <div class="tabs-of"><Tabs label={f.team} tabs={tabsOf(whoRuns(here.project).count)} value="now" /></div>
    <div class="how"><Switch label={w.team.shown} options={hows} value="terminals" onchange={chooses} data-testid="team-shows" /></div>
  {/if}
  <div class="actions">
    {#if size.beside && !nobody}<Button href={to('room')}>{f.room}</Button>{/if}
    {#if now && !nobody}
      <button class="which" type="button" aria-haspopup="menu" aria-label={f.chooseArrangement(now.name)} onclick={choose}><Icon name={T.kindOf(now)} size={20} /><span>{now.name}</span><Icon name="down" size={18} /></button>
      <Button sign="more" label={f.moreFor(now.name)} aria-haspopup="menu" onclick={change} />
    {/if}
  </div>
</header>

<div class="canvas" bind:clientWidth={wide} bind:clientHeight={high}>
  {#if nobody}
    <Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
  {:else if now}
    {#if d.selector}
      <!-- More agents than panes: a click shows one that has none. -->
      <div class="selector" role="toolbar" aria-label={f.whichPanes} data-testid="ws-agent-selector">
        <span>{f.panesOf(d.visible.length, d.roster.length)}</span>
        <div class="chips">
          {#each d.roster as name (name)}
            {@const on = d.visible.includes(name)}
            <button aria-pressed={on} data-testid="ws-agent-chip" data-agent={name} data-on={on} onclick={() => selectAgent(name)}><i style:background={agentIdentity(name).color}></i>{calledOf(name, true)}</button>
          {/each}
        </div>
      </div>
    {/if}
    {#key now.id + '/' + live.rebuilds}
      <div class="stage-grid">
        {#if d.shown}<WsPane
          node={d.shown} tabs={d.tabs}
          sessions={live.shown} teams={live.teams} events={live.events} focusedSession={d.focusedSession} selectedAgent={d.selected} refused={live.refused}
          focusedLeafId={d.focusedLeaf}
          onfocusleaf={d.onFocusLeaf} onsetratio={d.onSetRatio} onsetfixed={d.onSetFixed} onsetagent={d.onSetAgent} onsetwidget={d.onSetWidget}
          onleafctxmenu={paneMenu} onpickagent={selectAgent} onopenagentnew={d.openAgentInNewPane} onagentctxmenu={agentMenu} onteamctxmenu={teamMenu}
          canClose={T.countLeaves(now.layout) > 1}
        />{/if}
      </div>
    {/key}
  {/if}
</div>

{#if sheet === 'name'}
  <Sheet title={f.nameOfView} small fixed onclose={closes}>
    <form id="arrangement" onsubmit={rename}><input aria-label={f.nameOfView} bind:value={d.newName} {@attach first} /></form>
    {#snippet actions()}<Button full onclick={rename}>{f.save}</Button>{/snippet}
  </Sheet>
{:else if sheet === 'saved'}
  <Sheet title={f.saved} small onclose={closes}>
    <p>{f.savedWhy}</p>
    <Rows label={f.saved}>
      {#each d.saved as name (name)}
        <Row title={name} more={d.opensWith === name ? f.opensWithIt : ''}>
          {#snippet tail()}
            <Button sign="star" label={d.opensWith === name ? f.noLonger(name) : f.opensWith(name)} aria-pressed={d.opensWith === name} onclick={() => d.setDefaultView(name)} />
            <Button disabled={d.busy} label={f.load(name)} onclick={() => load(name)}>{f.open}</Button>
          {/snippet}
        </Row>
      {/each}
    </Rows>
    <form class="save" onsubmit={save}><label for="save-as">{f.saveThese}</label><input id="save-as" placeholder={f.saveName} bind:value={d.saveName} /><Button full busy={d.busy} onclick={save}>{f.save}</Button></form>
  </Sheet>
{/if}

<style>
  /* The same places as on the page of the other two ways, in one row where the room is. On a phone the height belongs to the terminal: one row, with
     the way back to the tiles, where the tabs are. */
  .head { flex: 0 0 auto; display: grid; grid-template: 'name tabs how acts' auto / auto minmax(0, 1fr) auto auto; align-items: center; gap: var(--s2) var(--s4); box-sizing: border-box; padding: var(--s2) var(--side); background: var(--ground); color: var(--ink); }
  h1 { grid-area: name; }
  .tabs-of { grid-area: tabs; }
  .how { grid-area: how; }
  .actions { grid-area: acts; justify-self: end; }
  h1 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  .tabs-of { min-width: 0; }
  .actions { display: flex; align-items: center; gap: var(--s2); }
  @media (max-width: 1759px) { .head { grid-template: 'name name acts' auto 'tabs tabs how' auto / auto minmax(0, 1fr) auto; } }
  @media (max-width: 1039px) { .head { grid-template: 'name how acts' auto 'tabs tabs tabs' auto / auto minmax(0, 1fr) auto; } .how { justify-self: end; } }
  @media (max-width: 719px) { .head { display: flex; padding-block: var(--s1); gap: var(--s1) var(--s2); } .actions { min-width: 0; margin-inline-start: auto; } .which { min-width: 0; } }
  .canvas { flex: 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; overflow: hidden; border-top: 1px solid var(--line); }
  .stage-grid { flex: 1; width: 100%; min-height: 0; min-width: 0; }
  .which { display: inline-flex; align-items: center; gap: var(--s2); max-width: 16rem; min-height: var(--size-tap); padding: 0 12px; border: 1px solid var(--edge); background: none; color: var(--ink); font: inherit; font-weight: var(--w-strong); cursor: pointer; }
  .which span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (hover: hover) { .which:hover { background: var(--tint); } }
  .selector { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s3); padding: var(--s2) var(--s3); }
  .selector > span { color: var(--soft); font-size: var(--small); }
  .chips { display: flex; gap: var(--s1); min-width: 0; overflow-x: auto; }
  .chips button { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 6px; min-height: 36px; padding: 0 12px; border: 1px solid var(--edge); border-radius: 18px; background: none; color: var(--ink); font: inherit; font-size: var(--small); cursor: pointer; }
  .chips [aria-pressed='true'] { background: var(--ink); color: var(--ground); border-color: var(--ink); }
  .chips i { width: 8px; height: 8px; border-radius: 50%; box-shadow: 0 0 0 1px var(--ground); }
  p { margin: 0 0 var(--s3); color: var(--soft); }
  input { box-sizing: border-box; width: 100%; min-height: var(--size-tap); padding: 0 var(--s3); border: 1px solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; }
  .save { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--s1) var(--s2); margin-top: var(--s4); }
  .save label { grid-column: 1 / -1; font-weight: var(--w-strong); }
</style>
