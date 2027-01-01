<!--
  Names: where one can go (docs/adr/0064). At the left on a wide page: six pages of the work, and below them the four of the organization. On a
  phone it is the bar below, and its last name, More, leads to all that has no name there. Each is a link, so it can be opened beside.

    phone     it is the bar
    forYou    how many things wait for this person; only the Inbox says it
    fresh     there is something to read in a conversation
    calls     an agent goes on only when this person does something, such as sign in again: Team says it in red
    bare      Agenity is being set up: there is no work to go to yet, but the organization is there
-->
<script>
  import Icon from '../components/Icon.svelte';
  import Badge from '../parts/Badge.svelte';
  import { here, to } from '../lib/here.svelte.js';
  import { w } from '../words/index.js';
  import { lastTalk } from './leads.svelte.js';

  let { phone = false, forYou = 0, fresh = false, calls = false, bare = false } = $props();
  const f = w.frame;

  // The bar of a phone leads to the conversation where one was, and a second tap to all of them.
  const talk = $derived(phone && here.lit !== 'chat' && lastTalk() ? to('chat', lastTalk()) : to('chat'));
  const work = $derived([
    { id: 'home', icon: 'home', to: to('home') },
    { id: 'inbox', icon: 'inbox', to: to('inbox') },
    { id: 'chat', icon: 'chat', to: talk },
    { id: 'board', icon: 'board', to: to('board') },
    { id: 'team', icon: 'agents', to: to('team') },
    phone ? { id: 'more', icon: 'menu', to: to('more') } : { id: 'library', icon: 'library', to: to('library') },
  ]);
  const ORGANIZATION = [{ id: 'people', icon: 'person', to: to('people') }, { id: 'connectors', icon: 'plug', to: to('connectors') }, { id: 'places', icon: 'cluster', to: to('places') }, { id: 'rules', icon: 'settings', to: to('rules') }, { id: 'records', icon: 'records', to: to('records') }];
  const lit = $derived(phone && !work.some((p) => p.id === here.lit) ? 'more' : here.lit);
</script>

{#snippet place(p)}
  <a href={p.to} aria-current={lit === p.id ? 'page' : undefined}>
    <i class="sign"><Icon name={p.icon} size={phone ? 24 : 22} /></i>
    <span>{f[p.id]}</span>
    {#if p.id === 'inbox'}<span class="count"><Badge count={forYou} /></span>{/if}
    {#if p.id === 'chat' && fresh}<b class="fresh" role="img" aria-label={f.fresh}></b>{/if}
    {#if p.id === 'team' && calls}<b class="fresh calls" role="img" aria-label={f.calls}></b>{/if}
  </a>
{/snippet}

{#if phone}
  <nav class="bar" aria-label={f.agenity}>{#each bare ? work.slice(-1) : work as p (p.id)}{@render place(p)}{/each}</nav>
{:else}
  <nav class="rail" aria-label={f.agenity}>
    <a class="brand" href={to('home')}>{f.agenity}</a>
    {#if !bare}{#each work as p (p.id)}{@render place(p)}{/each}{/if}
    <div class="organization" role="group" aria-labelledby="names-organization">
      <strong id="names-organization">{f.organization}</strong>
      {#each ORGANIZATION as p (p.id)}{@render place(p)}{/each}
    </div>
  </nav>
{/if}

<style>
  a { color: var(--ink); text-decoration: none; }
  .sign { display: grid; place-items: center; font-style: normal; }
  .fresh { width: 10px; height: 10px; border-radius: 50%; background: var(--ink); }
  .fresh.calls { background: var(--badge); }

  .rail { flex: 0 0 auto; width: var(--size-rail); box-sizing: border-box; display: flex; flex-direction: column; gap: 2px; padding: var(--s4) var(--s3); background: var(--tint); overflow-y: auto; }
  .rail a { flex: 0 0 auto; box-sizing: border-box; display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: var(--size-tap); padding: 6px 12px; border-radius: var(--round); line-height: 1.2; }
  .rail a > span:not(.count) { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rail .brand { margin-bottom: var(--s3); font-size: 1.375rem; font-weight: var(--w-head); }
  .rail :is(.count, .fresh) { flex: 0 0 auto; margin-inline-start: auto; }
  .rail [aria-current='page'] { background: var(--ground); font-weight: var(--w-strong); box-shadow: 0 1px 3px rgb(0 0 0 / 0.12); }
  @media (hover: hover) { .rail a:not([aria-current='page'], .brand):hover span:not(.count) { text-decoration: underline; text-underline-offset: 4px; } }
  .organization { display: flex; flex-direction: column; gap: 2px; margin-top: auto; padding-top: var(--s5); }
  .organization strong { padding: 0 12px var(--s1); font-size: var(--small); font-weight: var(--w-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .bar { flex: 0 0 auto; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); border-top: 1px solid var(--line); background: var(--ground); }
  .bar a { position: relative; box-sizing: border-box; display: grid; justify-items: center; align-content: start; gap: 2px; min-height: 58px; padding: 8px 0; color: var(--soft); font-size: var(--tiny); }
  .bar .sign { width: 44px; height: 26px; border-radius: 13px; }
  .bar [aria-current] { color: var(--ink); font-weight: var(--w-strong); }
  .bar [aria-current] .sign { background: var(--sun); color: var(--on-sun); }
  .bar .count { position: absolute; top: 2px; inset-inline-start: calc(50% + 8px); }
  .bar .fresh { position: absolute; top: 4px; inset-inline-start: calc(50% + 12px); box-shadow: 0 0 0 2px var(--ground); }
</style>
