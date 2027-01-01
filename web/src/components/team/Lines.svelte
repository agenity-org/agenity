<!--
  Lines: a list with the same four things of each one: who it is, what it does or when it comes, what it runs on and for whom, how it stands. Beside
  each other where there is room, else below each other. The whole line opens it.

    label     what the list is of
    rows      [{ id, href, name, under, face | sign, does, doesMore, runs, runsMore, state, stateMore, tone: 'works' | 'needs' | '', oncontextmenu }]
    current   the ID of the one that is open
-->
<script>
  import Icon from '../Icon.svelte';
  import Face from '../chat/Face.svelte';
  import { w } from '../../words/index.js';
  let { label, rows, current = '', ...rest } = $props();
</script>

<div class="lines" {...rest}>
  <div class="heads" aria-hidden="true">{#each w.team.heads as head (head)}<span>{head}</span>{/each}</div>
  <ul role="list" aria-label={label}>
    {#each rows as r (r.id)}
      <li class:current={r.id === current} data-line={r.id}>
        <div class="who">
          {#if r.sign}<span class="sign"><Icon name={r.sign} size={20} /></span>{:else}<Face chat={r.face} size={36} />{/if}
          <p><a href={r.href} aria-current={r.id === current ? 'true' : undefined} oncontextmenu={r.oncontextmenu}>{r.name}</a>{#if r.under}<span>{r.under}</span>{/if}</p>
        </div>
        <p class="does">{r.does}{#if r.doesMore}<span class="one">{r.doesMore}</span>{/if}</p>
        <p class="runs">{r.runs}{#if r.runsMore}<span>{r.runsMore}</span>{/if}</p>
        <p class="state {r.tone}">{#if r.tone === 'works'}<i aria-hidden="true"></i>{/if}{r.state}{#if r.stateMore}<span>{r.stateMore}</span>{/if}</p>
      </li>
    {/each}
  </ul>
</div>

<style>
  .lines { container: lines / inline-size; }
  ul { margin: 0; padding: 0; list-style: none; }
  .heads, li { display: grid; grid-template-columns: minmax(0, 1.2fr) minmax(0, 1.8fr) minmax(0, 1.1fr) minmax(0, 0.9fr); gap: var(--s1) var(--s4); align-items: center; padding-inline: var(--s3); }
  .heads { padding-block: var(--s2); border-block-end: 1px solid var(--line); color: var(--soft); font-size: var(--tiny); font-weight: var(--w-strong); }
  li { position: relative; min-height: 66px; box-sizing: border-box; padding-block: var(--s2); border-block-end: 1px solid var(--line); }
  p { min-width: 0; margin: 0; font-size: var(--small); overflow-wrap: anywhere; }
  p > span { display: block; color: var(--soft); font-size: var(--tiny); font-weight: var(--w-text); }
  .one { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .who { display: flex; align-items: center; gap: var(--s3); min-width: 0; }
  .sign { flex: 0 0 auto; display: grid; place-items: center; width: 36px; height: 36px; border-radius: var(--round-s); background: var(--tint); }
  a { color: inherit; font-size: var(--name); font-weight: var(--w-strong); text-decoration: none; }
  a::after { content: ''; position: absolute; inset: 0; }
  a:focus-visible { outline: 0; }
  a:focus-visible::after { outline: var(--size-ring) solid var(--ink); outline-offset: -2px; }
  @media (hover: hover) { li:hover a { text-decoration: underline; text-underline-offset: 3px; } }
  .current { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .current .sign { background: var(--ground); }
  .works { color: var(--sea); font-weight: var(--w-strong); }
  .needs { color: var(--red); font-weight: var(--w-strong); }
  i { display: inline-block; width: 9px; height: 9px; margin-inline-end: 6px; border-radius: 50%; background: var(--sea); }
  @container lines (max-width: 719px) {
    .heads { display: none; }
    li { grid-template-columns: minmax(0, 1fr) auto; padding-inline: var(--s2); }
    .state { grid-area: 1 / 2; max-width: 12rem; text-align: end; }
    .does, .runs { grid-column: 1 / -1; padding-inline-start: calc(36px + var(--s3)); }
    .runs { color: var(--soft); font-size: var(--tiny); }
    .runs span { display: inline; }
    .runs span::before { content: ' · '; }
  }
</style>
