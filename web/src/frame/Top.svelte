<!--
  Top: what stands above every page (docs/adr/0064, 0074). At the left the one filter: of which project the page speaks, and what of it. At the right
  what is new, and the person's own pages behind their picture.

    bare      Agenity is being set up: there is no project yet
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Bell from '../components/inbox/Bell.svelte';
  import Badge from '../parts/Badge.svelte';
  import Face from '../parts/Face.svelte';
  import Popover from '../parts/Popover.svelte';
  import { inbox } from '../lib/chats.svelte.js';
  import { here } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { loadMe } from '../lib/me.svelte.js';
  import { tellsApart } from '../lib/people.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { askGate, who } from '../lib/who.svelte.js';
  import { w } from '../words/index.js';
  import Filter from './Filter.svelte';
  import OwnPages from './OwnPages.svelte';

  let { bare = false } = $props();
  const f = w.frame;
  let open = $state(''), at = $state.raw(null);

  function show(e, which, end = false) {
    const r = e.currentTarget.getBoundingClientRect();
    at = { x: end ? r.right : r.left, y: r.bottom + 6 };
    open = which;
  }
  const close = () => { open = ''; };
  $effect(() => { loadMe(); });
  // A list that hangs here belongs to the page below it: with the way back of the browser, or a link elsewhere, it goes.
  $effect(() => { void [here.place, here.what, here.part, here.project]; untrack(close); });
  // Once for each person that a gate lets in, and not with each news of who else is here.
  const gate = $derived(live.gate && !tellsApart() ? live.gate : '');
  $effect(() => { if (gate) untrack(askGate); });
</script>

<header class="top" class:phone={!size.rail}>
  {#if bare}<b class="of">{f.agenity}</b>{:else}<Filter phone={!size.rail} />{/if}

  <div class="mine">
    {#if !bare}<button class="bell" type="button" aria-label={f.bell(inbox().bell)} title={f.bell(inbox().bell)} aria-haspopup="dialog" aria-expanded={open === 'bell'} onclick={(e) => show(e, 'bell', true)} data-testid="bell"><Icon name="bell" size={23} /><span class="count"><Badge count={inbox().bell} /></span></button>{/if}
    <button class="me" type="button" aria-label={f.mePicture(who()?.name)} title={f.mePicture(who()?.name)} aria-haspopup="dialog" aria-expanded={open === 'me'} onclick={(e) => show(e, 'me', true)} data-testid="me"><Face person name={who()?.name ?? ''} letters={who()?.letters ?? ''} size={36} /></button>
  </div>
</header>

{#if open === 'bell'}
  <Popover label={f.inInbox(inbox().open)} {at} end onclose={close} data-testid="bell-list"><Bell /></Popover>
{:else if open === 'me'}
  <Popover label={f.me} {at} end onclose={close} data-testid="own-pages">
    {#if who()}<div class="says"><h2>{who().name}</h2>{#if who().address && !who().name.includes(who().address)}<p>{who().address}</p>{/if}</div>{/if}
    <OwnPages onclose={close} />
  </Popover>
{/if}

<style>
  .top { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s2); box-sizing: border-box; min-height: 65px; padding: 7px var(--side); border-bottom: 1px solid var(--line); background: var(--ground); }
  .top.phone { min-height: 56px; padding-block: 6px; }
  button { display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box; min-width: var(--size-tap); min-height: var(--size-tap); padding: 0; border: 0; border-radius: var(--round); background: none; color: var(--ink); font: inherit; cursor: pointer; }
  .of { min-width: 0; font-weight: var(--w-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mine { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s1); margin-inline-start: auto; }
  .bell { position: relative; }
  .bell .count { position: absolute; top: 1px; inset-inline-start: calc(50% + 2px); }
  .me { border-radius: 50%; }
  @media (hover: hover) { .bell:hover { background: var(--tint); } }

  .says { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); padding: var(--s1) var(--s2) var(--s2); }
  .says h2 { font-size: var(--name); overflow-wrap: anywhere; min-width: 0; }
  .says p { flex: 1 0 100%; color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .says a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: var(--ink); text-underline-offset: 3px; }
</style>
