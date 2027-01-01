<!--
  Notices: when something new comes into the Inbox while the person is elsewhere on the page, a card at the top says so, once. It goes away by itself, waits
  while a hand or the keyboard is on it, and takes no keyboard. What the bell does not tell them comes with no card either. What waited before the page
  was opened is no news: the bell says how many there are.
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import MessageSign from '../../parts/MessageSign.svelte';
  import { calledOf, chats, inbox } from '../../lib/chats.svelte.js';
  import { here, to } from '../../lib/here.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  const t = w.inbox, STAYS = 12_000;

  let last = -1, now = $state.raw(null), held = $state(false);
  const newest = $derived(chats() ? inbox().newest ?? null : undefined);
  $effect(() => {
    if (newest === undefined) return;
    const at = newest ? Date.parse(newest.at) : 0, first = last < 0;
    if (at <= last) { if (untrack(() => now) && newest?.id !== untrack(() => now.id)) now = null; return; } // it was read elsewhere
    last = at;
    if (!first && untrack(() => here.under.place) !== 'inbox') now = newest;
  });
  $effect(() => { if (here.under.place === 'inbox') now = null; });
  $effect(() => {
    if (!now || held) return;
    const goes = setTimeout(() => { now = null; }, STAYS);
    return () => clearTimeout(goes);
  });
  function close() { now = null; held = false; }
</script>

<div class="notices" role="status">
  {#if now}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="card" data-testid="in-notice" onpointerenter={() => { held = true; }} onpointerleave={() => { held = false; }} onfocusin={() => { held = true; }} onfocusout={() => { held = false; }}>
      <MessageSign kind={now.kind} />
      <a href={to('inbox', 'open', now.id)} onclick={close}><b>{now.title}</b><span>{[t.came(w.parts.messages[now.kind], now.from && now.from !== 'you' ? calledOf(now.from) : ''), now.project && projectName(now.project)].filter(Boolean).join(', ')}</span></a>
      <Button quiet sign="close" label={w.parts.close} onclick={close} />
    </div>
  {/if}
</div>

<style>
  .card { position: fixed; z-index: 1300; inset-block-start: calc(74px + var(--in-top, 0px)); inset-inline-end: var(--size-side); display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: start; gap: var(--s3); box-sizing: border-box; width: min(26rem, calc(100vw - 2 * var(--size-side))); padding: var(--s3) var(--s3) var(--s3) var(--s4); border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); box-shadow: 0 8px 30px rgb(0 0 0 / 0.18); animation: comes 0.18s ease-out; }
  @keyframes comes { from { opacity: 0; transform: translateY(-8px); } }
  @media (prefers-reduced-motion: reduce) { .card { animation: none; } }
  a { display: grid; align-content: center; min-height: var(--size-tap); color: var(--ink); text-decoration: none; }
  b { display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow-wrap: anywhere; }
  span { color: var(--soft); font-size: var(--small); }
  @media (hover: hover) { a:hover b { text-decoration: underline; text-underline-offset: 3px; } }
</style>
