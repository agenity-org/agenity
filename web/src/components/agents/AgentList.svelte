<!--
  AgentList: with whom one can speak and whom one can watch, at the right of the page Agents (docs/adr/0078). Agenity itself, the Team room, the agents
  of the project, what comes by itself. Another one is seen the same way as the one before. Folded it is a row of signs; on a phone it lies in a sheet.

    project   only of this one, '' for all
    state     only of this kind, '' for all (who.svelte.js)
    tab       how one sees them: the links lead to the same for another one
    now       the key of the one that is in the middle, 'room' for the Team room
    folded    signs alone; `onfold` turns it, and without it there is no button
    onpick    (key) a person went to somebody
-->
<script>
  import Face from '../chat/Face.svelte';
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { agentMenu, menuAt } from '../../frame/does.svelte.js';
  import { w } from '../../words/index.js';
  import { listOf, viewsOf } from './who.svelte.js';
  let { project = '', state = '', tab = 'chat', now = '', folded = false, onfold = undefined, onpick = () => {} } = $props();
  const t = w.agents, f = w.frame, id = $props.id();

  const list = $derived(listOf(project, state)), several = $derived(!project && list.teams.length > 1);
  const view = $derived(['room', 'list'].includes(tab) ? 'chat' : tab);
  const leads = (row) => to('agents', row.kind === 'auto' ? 'steps' : viewsOf(row).includes(view) ? view : 'chat', row.key);
  const large = $derived(tab === 'terminal'); // one terminal is in the middle, and the others are one tap away
</script>

{#snippet line(row)}
  <li>
    <a class="row" href={leads(row)} aria-current={row.key === now ? 'true' : undefined} title={folded ? [row.name, row.says].join(': ') : row.title} oncontextmenu={row.menu ? (e) => menuAt(e, agentMenu, row.menu) : undefined} onclick={() => onpick(row.key)}
      data-testid={row.kind === 'auto' ? 'auto-row' : 'chat-row'} data-agent={row.key}>
      <span class="sign">{#if row.sign}<i class="square"><Icon name={row.sign} size={20} /></i>{:else}<Face chat={row.face} size={36} />{/if}{#if row.tone || row.off === false}<i class="dot {row.tone}"></i>{/if}</span>
      <span class="words"><strong>{row.name}</strong><span class="says" class:needs={row.tone === 'needs'}>{row.says}</span></span>
      {#if row.fresh && row.key !== now}<b aria-label={w.chat.fresh(row.fresh)}>{row.fresh > 99 ? '99+' : row.fresh}</b>{/if}
    </a>
  </li>
{/snippet}

<nav class="list" class:folded aria-label={t.list} data-testid="agents-list">
  {#if onfold}<div class="top">{#if !folded}<p>{t.many(list.count)}</p>{/if}<Button sign="view" label={folded ? t.unfold : t.fold} aria-expanded={!folded} onclick={onfold} /></div>{/if}
  <ul role="list">
    {#if large}<li><a class="row" href={to('agents', 'terminal')} title={folded ? t.tiles : undefined} onclick={() => onpick('')}><span class="sign"><i class="square"><Icon name="tiles" size={20} /></i></span><span class="words"><strong>{t.tiles}</strong></span></a></li>{/if}
    {#if list.itself}{@render line(list.itself)}{/if}
    {#if live.sessions.length && !state}
      <li><a class="row" href={to('agents', 'room')} aria-current={now === 'room' ? 'true' : undefined} title={folded ? f.room : undefined} onclick={() => onpick('room')} data-testid="room-row"><span class="sign"><i class="square"><Icon name="room" size={20} /></i></span><span class="words"><strong>{f.room}</strong><span class="says">{f.roomWhy}</span></span></a></li>
    {/if}
  </ul>
  {#each list.teams as g, i (g.team)}
    {#if several && !folded}<h3 id="{id}-{i}">{projectName(g.team)}</h3>{/if}
    <ul role="list" aria-labelledby={several && !folded ? `${id}-${i}` : undefined} aria-label={several && folded ? projectName(g.team) : undefined}>{#each g.rows as row (row.key)}{@render line(row)}{/each}</ul>
  {/each}
  {#if list.auto.length}<ul role="list" class="apart">{#each list.auto as row (row.key)}{@render line(row)}{/each}</ul>{/if}
  {#if state && !list.teams.length && !list.auto.length && !folded}<p class="none">{t.nobody}</p>{/if}
  <ul role="list" class="apart"><li><a class="row" href={to('agents', 'list', '', {})} title={folded ? t.all : undefined} onclick={() => onpick('')}><span class="sign"><i class="square"><Icon name="menu" size={20} /></i></span><span class="words"><strong>{t.all}</strong><span class="says">{t.allWhy}</span></span></a></li></ul>
</nav>

<style>
  .list { box-sizing: border-box; display: flex; flex-direction: column; min-height: 0; overflow-y: auto; padding: 0 var(--s2) var(--s4); }
  .top { display: flex; align-items: center; justify-content: space-between; min-height: var(--size-tap); padding-inline-start: var(--s2); }
  .folded .top { justify-content: center; padding: 0; }
  p { margin: 0; color: var(--soft); font-size: var(--small); }
  .none { padding: var(--s3) var(--s2); }
  ul { margin: 0; padding: 0; list-style: none; }
  .apart { margin-block-start: var(--s2); padding-block-start: var(--s2); border-block-start: 1px solid var(--line); }
  h3 { margin: var(--s3) var(--s2) 2px; overflow: hidden; color: var(--soft); font-size: var(--tiny); font-weight: var(--w-strong); text-overflow: ellipsis; white-space: nowrap; }
  .row { display: flex; align-items: center; gap: var(--s3); min-height: 56px; box-sizing: border-box; padding: 6px var(--s2); border-radius: var(--round); color: inherit; text-decoration: none; }
  @media (hover: hover) { .row:hover { background: var(--tint); } }
  .row[aria-current] { background: color-mix(in srgb, var(--sun) 14%, var(--ground)); }
  .row:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: -2px; }
  .sign { position: relative; flex: 0 0 auto; display: inline-flex; }
  .square { display: grid; place-items: center; width: 36px; height: 36px; border-radius: var(--round-s); background: var(--tint); color: var(--soft); }
  .dot { position: absolute; inset-block-end: -2px; inset-inline-end: -2px; box-sizing: border-box; width: 12px; height: 12px; border: 2px solid var(--ground); border-radius: 50%; background: var(--edge); }
  .dot.works { background: var(--sea); }
  .dot.needs { background: var(--red); }
  .words { flex: 1; min-width: 0; display: grid; }
  strong, .says { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  strong { font-weight: var(--w-strong); line-height: 1.3; }
  .says { color: var(--soft); font-size: var(--small); line-height: 1.3; }
  .needs.says { color: var(--red); font-weight: var(--w-strong); }
  b { flex: 0 0 auto; box-sizing: border-box; min-width: 20px; padding: 0 6px; border-radius: 10px; background: var(--red); color: var(--ground); font-size: var(--tiny); font-weight: var(--w-strong); line-height: 20px; text-align: center; }
  .folded .row { position: relative; justify-content: center; padding-inline: 0; }
  .folded .words { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .folded b { position: absolute; inset-block-start: 4px; inset-inline-end: 2px; }
</style>
