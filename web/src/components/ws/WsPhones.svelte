<!--
  WsPhones: the phones that may talk to this Agenity. A new one comes in with a code that is on the screen for ten
  minutes and works once; from then on it has a key of its own (docs/adr/0020).
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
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
        <span class="here"><Button href={inApp}>Open in the app</Button></span>
        <Button onclick={copy}>{copied ? 'Copied' : 'Copy the link'}</Button>
        <Button onclick={() => (code = null)}>Close</Button>
      </div>
    </div>
  </div>
{:else if !loading && hub}
  <p><Button full onclick={connect} busy={making}>{making ? 'One moment…' : 'Connect a phone'}</Button></p>
{:else if !loading && !error}
  <p class="aaa">A phone finds this Agenity over a hub, and it has none. Start it with <code>--hub-url</code> and the address of one, or with <code>--direct-address</code> when phones reach it itself.</p>
{/if}

{#if phones.length}
  <Rows label="Your phones">
    {#each phones as p (p.id)}
      <Row title={p.name} more={leaving === p.id ? 'It has to be connected anew after that.' : when(p)}>
        {#snippet lead()}<Icon name="phone" size={24} />{/snippet}
        {#snippet tail()}
          {#if leaving === p.id}<Button danger onclick={() => remove(p)}>Remove</Button><Button onclick={() => (leaving = null)}>Keep</Button>
          {:else}<Button label="Remove {p.name}" onclick={() => (leaving = p.id)}>Remove</Button>{/if}
        {/snippet}
      </Row>
    {/each}
  </Rows>
{/if}

<style>
  .code { display: grid; grid-template-columns: 240px minmax(0, 1fr); gap: var(--s5); align-items: center; max-width: 44rem; margin-bottom: var(--s5); padding: var(--s4); background: var(--tint); }
  svg { width: 100%; }
  ol { margin: 0 0 var(--s3); padding-inline-start: 1.2rem; line-height: 1.7; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s4); }
  .here { display: none; }
  .aaa { color: var(--soft); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  .good { display: flex; align-items: center; gap: var(--s2); margin-bottom: var(--s3); color: var(--sea); font-weight: var(--w-strong); }
  p + :global(ul) { margin-top: var(--s4); }
  @media (max-width: 700px) {
    .code { grid-template-columns: 1fr; }
    svg { max-width: 260px; justify-self: center; }
  }
  /* The page is open on the phone itself: its camera cannot see this. */
  @media (pointer: coarse) { .here { display: inline-flex; } }
</style>
