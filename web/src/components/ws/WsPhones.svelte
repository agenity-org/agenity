<!--
  WsPhones: the phones that may talk to this Agenity. A new one comes in with a code that is on the screen for ten
  minutes and works once; from then on it has a key of its own (docs/adr/0020).
-->
<script>
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import Icon from '../Icon.svelte';

  const APP = 'https://github.com/agenity-org/agenity/releases/latest';
  let phones = $state([]);
  let hub = $state('');
  let trouble = $state('');
  let error = $state('');
  let loading = $state(true);
  let making = $state(false);
  let code = $state(null); // { id, link, until, size, path } while it is on the screen
  let left = $state(0); // seconds that the code has left
  let welcome = $state(''); // the name of the phone that has just come in
  let leaving = $state(null); // the phone that the person is about to remove
  let copied = $state(false);
  let gone = false;

  async function load() {
    try {
      const a = await ask('/phones', 'GET');
      phones = a.phones ?? []; hub = a.hub ?? ''; trouble = a.trouble ?? ''; error = '';
      const came = code && phones.find((p) => p.id === code.id);
      if (came) { welcome = came.name; code = null; }
    } catch (e) { error = e?.message || String(e); }
    loading = false;
  }

  /** The code as one path: a square for each dark point. */
  async function drawn(link) {
    const { encode } = await import('uqr');
    const { size, data } = encode(link, { ecc: 'L', border: 0 });
    let path = '';
    data.forEach((row, y) => row.forEach((dark, x) => { if (dark) path += `M${x} ${y}h1v1h-1z`; }));
    return { size, path };
  }

  async function connect() {
    making = true; error = ''; welcome = ''; copied = false;
    try {
      const a = await ask('/phones', 'POST', {});
      code = { ...a, ...(await drawn(a.link)) };
      left = secondsTo(a.until);
    } catch (e) { error = e?.message || String(e); }
    making = false;
  }
  const secondsTo = (until) => Math.max(0, Math.round((new Date(until).getTime() - Date.now()) / 1000));

  async function remove(phone) {
    try { await ask(`/phones/${encodeURIComponent(phone.id)}`, 'DELETE'); } catch (e) { error = e?.message || String(e); }
    leaving = null;
    await load();
  }
  async function copy() {
    try { await navigator.clipboard.writeText(code.link); copied = true; } catch { copied = false; }
  }

  // While a code is on the screen the phone can come in at any moment.
  onMount(() => {
    load();
    let turn = 0;
    const clock = setInterval(() => {
      if (code) { left = secondsTo(code.until); if (left === 0) code = null; }
      if (!gone && ++turn % (code ? 2 : 10) === 0) load();
    }, 1000);
    return () => { gone = true; clearInterval(clock); };
  });

  const inApp = $derived(code ? 'agenity://phone' + code.link.slice(code.link.indexOf('#')) : '');
  function when(p) {
    if (p.here) return 'Connected now';
    const days = Math.floor((Date.now() - new Date(p.seen).getTime()) / 86_400_000);
    return days < 1 ? 'Last used today' : days === 1 ? 'Last used yesterday' : `Last used ${days} days ago`;
  }
</script>

<h2>Phones</h2>
<p class="lede">Talk to Agenity from anywhere: the app shows your chats and how far your projects are. Nothing has to be opened in your network, and nobody on the way can read along.</p>
{#if error}<p class="bad" role="alert">{error}</p>{/if}
{#if trouble && !error}<p class="bad" role="alert">Phones may not reach Agenity now: {trouble}.</p>{/if}
{#if welcome}<p class="good" role="status"><Icon name="check" size={18} /> “{welcome}” is connected.</p>{/if}

{#if code}
  <div class="code" data-testid="phone-code">
    <svg viewBox="-3 -3 {code.size + 6} {code.size + 6}" role="img" aria-label="The code for the phone" shape-rendering="crispEdges">
      <rect x="-3" y="-3" width={code.size + 6} height={code.size + 6} fill="#fff" /><path d={code.path} fill="#000" />
    </svg>
    <div>
      <ol>
        <li>Open the Agenity app on your phone. <a href={APP} target="_blank" rel="noreferrer">Get the app</a></li>
        <li>Point its camera at this code.</li>
      </ol>
      <p class="aaa">It works once, for {left >= 60 ? `${Math.ceil(left / 60)} more minutes` : `${left} more seconds`}. Show it to nobody: whoever has it can talk in your name.</p>
      <div class="acts">
        <a class="btn here" href={inApp}>Open in the app</a>
        <button class="btn" onclick={copy}>{copied ? 'Copied' : 'Copy the link'}</button>
        <button class="btn" onclick={() => (code = null)}>Close</button>
      </div>
    </div>
  </div>
{:else if !loading && hub}
  <p><button class="btn primary" onclick={connect} disabled={making}>{making ? 'One moment…' : 'Connect a phone'}</button></p>
{:else if !loading && !error}
  <p class="aaa">A phone finds this Agenity over a hub, and it has none. Start it with <code>--hub-url</code> and the address of one, or with <code>--phones-address</code> when phones reach it itself.</p>
{/if}

{#if phones.length}
  <ul>
    {#each phones as p (p.id)}
      <li>
        <Icon name="phone" size={20} />
        <span class="who"><b>{p.name}</b><span class:up={p.here}>{when(p)}</span></span>
        {#if leaving === p.id}
          <span class="sure">It has to be connected anew after that. <button class="btn danger" onclick={() => remove(p)}>Remove</button> <button class="btn" onclick={() => (leaving = null)}>Keep</button></span>
        {:else}
          <button class="btn" aria-label="Remove {p.name}" onclick={() => (leaving = p.id)}>Remove</button>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .code { display: grid; grid-template-columns: 240px minmax(0, 1fr); gap: 1.4rem; align-items: center; margin: 0.4rem 0 1.2rem; padding: 1.1rem; border: 1px solid var(--calm-border); border-radius: 12px; background: var(--calm-surface); }
  svg { width: 100%; border-radius: 8px; }
  ol { margin: 0 0 0.6rem; padding-left: 1.2rem; line-height: 1.7; font-size: 0.94rem; }
  .acts { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.8rem; }
  .here { display: none; }
  a { color: var(--calm-accent-text); }
  ul { margin: 0.6rem 0 0; padding: 0; list-style: none; border: 1px solid var(--calm-border); border-radius: 12px; overflow: hidden; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem 0.8rem; padding: 0.7rem 1rem; }
  ol li { display: list-item; padding: 0; }
  ul li + li { border-top: 1px solid var(--calm-border); }
  .who { flex: 1; min-width: 9rem; display: grid; }
  .who b { font-weight: 600; font-size: 0.94rem; overflow-wrap: anywhere; }
  .who span { font-size: 0.82rem; color: var(--calm-fg-muted); }
  .who .up { color: var(--calm-ok-text); }
  .sure { font-size: 0.84rem; color: var(--calm-fg-muted); }
  .btn { display: inline-flex; align-items: center; min-height: 34px; padding: 0 0.9rem; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: transparent; color: var(--calm-fg); font: inherit; font-size: 0.86rem; text-decoration: none; cursor: pointer; }
  .btn:hover { background: var(--calm-surface-2); }
  .btn.primary { border-color: transparent; background: var(--calm-primary); color: var(--calm-on-primary); }
  .btn.danger { color: var(--calm-danger-text); }
  .bad { color: var(--calm-danger-text); }
  .good { display: flex; align-items: center; gap: 0.5rem; color: var(--calm-ok-text); }
  @media (max-width: 700px) {
    .code { grid-template-columns: 1fr; }
    svg { max-width: 260px; justify-self: center; }
    .btn { min-height: 44px; }
  }
  /* The page is open on the phone itself: its camera cannot see this. */
  @media (pointer: coarse) { .here { display: inline-flex; } }
</style>
