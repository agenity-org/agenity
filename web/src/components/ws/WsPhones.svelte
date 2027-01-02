<!--
  WsPhones: My devices, the phones that may talk to this Agenity. A new one comes in with a code that is on the screen for ten
  minutes and works once; from then on it has a key of its own (docs/adr/0020).
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Page from '../../parts/Page.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import Icon from '../Icon.svelte';
  import Set from '../settings/Set.svelte';
  import more from '../../words/more.js';

  let { title } = $props();
  const w = more.phones;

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
    return p.here ? w.here : w.used(Math.floor((Date.now() - new Date(p.seen).getTime()) / 86_400_000));
  }
</script>

{#snippet actions()}{#if !code && !loading && hub}<Button sun onclick={connect} busy={making}>{making ? w.connecting : w.connect}</Button>{/if}{/snippet}

<Page {title} narrow {actions} data-testid="me-devices"><Set>
{#if error}<p class="bad" role="alert">{error}</p>{/if}
{#if trouble && !error}<p class="bad" role="alert">{w.trouble(trouble)}</p>{/if}
{#if welcome}<p class="good" role="status"><Icon name="check" size={18} /> {w.isConnected(welcome)}</p>{/if}

{#if code}
  <div class="code" data-testid="phone-code">
    <svg viewBox="-3 -3 {code.size + 6} {code.size + 6}" role="img" aria-label={w.code} shape-rendering="crispEdges">
      <rect x="-3" y="-3" width={code.size + 6} height={code.size + 6} fill="#fff" /><path d={code.path} fill="#000" />
    </svg>
    <div>
      <ol>
        <li>{w.open} <a href={APP} target="_blank" rel="noreferrer">{w.get}</a></li>
        <li>{w.point}</li>
      </ol>
      <p class="aaa">{w.once(left)}</p>
      <div class="acts">
        <span class="here"><Button href={inApp}>{w.openHere}</Button></span>
        <Button onclick={copy}>{copied ? w.copied : w.copy}</Button>
        <Button onclick={() => (code = null)}>{w.close}</Button>
      </div>
    </div>
  </div>
{:else if !loading && !hub && !error}
  <p class="aaa">{w.noHub[0]} <code>--hub-url</code> {w.noHub[1]} <code>--direct-address</code> {w.noHub[2]}</p>
{/if}

{#if phones.length}
  <Rows label={w.list}>
    {#each phones as p (p.id)}
      <Row title={p.name} more={leaving === p.id ? w.anew : when(p)}>
        {#snippet lead()}<Icon name="phone" size={24} />{/snippet}
        {#snippet tail()}
          {#if leaving === p.id}<Button danger onclick={() => remove(p)}>{w.remove}</Button><Button onclick={() => (leaving = null)}>{w.keep}</Button>
          {:else}<Button label={w.removeOf(p.name)} onclick={() => (leaving = p.id)}>{w.remove}</Button>{/if}
        {/snippet}
      </Row>
    {/each}
  </Rows>
{/if}
<p class="lede after">{w.why}</p>
</Set></Page>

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
