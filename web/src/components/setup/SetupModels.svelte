<!--
  SetupModels: the subscriptions that agents work with, and a way to add one. It is the first
  step of the setup, and the same part of the settings. Services that take a key are there for
  who has one, and stand behind the subscriptions. Which sources there are says
  the register; an address of one's own becomes one (POST /api/v1/setup/models).

  Props:
    onchange()   an account came, went or was connected again
-->
<script>
  import { tick } from 'svelte';
  import ClaudeAccountConnect from '../v09/ClaudeAccountConnect.svelte';
  import Entry from './Entry.svelte';
  import { EMPTY, loadRegister, ofInstallation, takesKey } from '../../lib/register.js';
  import { ask } from '../../lib/setup.js';
  import './setup.css';

  let { onchange = () => {} } = $props();

  const CLAUDE = 'claude', OWN = 'own';
  let register = $state(EMPTY);
  let vault = $state([]);
  let claude = $state({ tokens: [], shared: false });
  let known = $state(false);
  let error = $state('');
  let news = $state('');

  async function load() {
    error = '';
    try {
      const [r, v, c] = await Promise.all([loadRegister(), ask('/vault'), ask('/claude-tokens').catch(() => ({}))]);
      register = r;
      vault = Array.isArray(v) ? v : v.creds || [];
      claude = { shared: !!c.shared, tokens: c.tokens || [] };
      known = true;
    } catch (e) {
      error = e?.message || String(e);
    }
  }
  $effect(() => { load(); });

  const rows = $derived.by(() => {
    const places = register.places.map((p) => p.account).filter(Boolean); // they stand in their own step
    // Where all agents share the sign-in of this machine, the stored ones are not used.
    const tokens = claude.tokens.filter((t) => !claude.shared || t.id === 'host');
    const signIn = (t) => (t ? { wrong: !!t.ended, says: t.ended ? 'Sign-in ended' : 'Connected', again: t.id } : {});
    const added = (account) => account.startsWith('own-');
    return [
      ...tokens.filter((t) => t.id === 'host').map((t) => ({
        id: t.id, name: t.address || 'Claude account', about: claude.shared ? 'Claude, used by all agents' : 'Claude, the sign-in of this machine', ...signIn(t),
      })),
      ...vault.filter((v) => !places.includes(v.provider)).map((v) => ({
        id: v.id, name: v.label || v.id, about: register.providers.find((p) => p.account === v.provider)?.name ?? v.provider_label ?? v.provider,
        remove: async () => {
          await ask(added(v.provider) ? `/setup/models/${encodeURIComponent(v.provider)}` : `/vault/${encodeURIComponent(v.id)}`, 'DELETE');
          await changed('');
        },
        ...signIn(tokens.find((t) => t.id === v.id)),
      })),
      ...ofInstallation(register).map((a) => ({ id: a.id, name: a.provider_label, installation: true })),
    ].map((row) => (row.about === row.name ? { ...row, about: '' } : row));
  });

  const sources = $derived(register.providers
    .filter((p) => takesKey(p) && p.account !== 'github-pat' && !p.id.startsWith('own-') && (p.models?.length || !p.speech))
    .sort((a, b) => a.name.localeCompare(b.name)));

  let open = $state(false);
  let others = $state(false); // the services that take a key are shown
  let what = $state('');     // 'claude', 'own' or the id of a source
  let replaces = $state(''); // the Claude account that is connected again
  const source = $derived(sources.find((s) => s.id === what));
  const adding = $derived(open || (known && !rows.length));
  let adder = $state(null);

  let key = $state('');
  let own = $state({ name: '', address: '', key: '', model: '' });
  let models = $state([]); // at the address of one's own, where a person has to choose
  let busy = $state(false);
  let refused = $state('');

  function choose(id, again = '') {
    open = true;
    what = id;
    replaces = again;
    key = refused = news = '';
    own = { name: '', address: '', key: '', model: '' };
    models = [];
  }
  async function changed(words) {
    open = false;
    what = '';
    news = words;
    await load();
    onchange();
    await tick();
    adder?.focus();
  }

  async function send(event, call) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    refused = '';
    try {
      await call();
    } catch (e) {
      refused = e?.message || String(e);
    } finally {
      busy = false;
    }
  }
  const saveKey = (event) => send(event, async () => {
    const { account, name } = source;
    let label = name;
    for (let n = 2; vault.some((v) => v.label === label); n++) label = `${name} ${n}`;
    await ask('/vault', 'POST', { provider: account, label, value: key.trim() });
    await changed(`${label} is connected.`);
  });
  const saveOwn = (event) => send(event, async () => {
    const answer = await ask('/setup/models', 'POST', own);
    if (answer.models) {
      models = answer.models;
      own.model = models[0];
      return;
    }
    await changed(`${own.name.trim() || own.address} is connected, with ${answer.model}.`);
  });
  function otherAddress() { models = []; own.model = refused = ''; }
</script>

<div class="setup" data-testid="setup-models">
  {#if error}
    <p class="bad" role="alert">{error} <button class="link" type="button" onclick={load}>Try again</button></p>
  {:else if !known}
    <p role="status">Loading…</p>
  {/if}

  {#if rows.length}
    <ul class="entries" aria-label="Connected subscriptions">
      {#each rows as r (r.id)}
        <Entry {...r}>
          {#if r.again}<button class="link" type="button" aria-label={`Connect ${r.name} again`} onclick={() => choose(CLAUDE, r.again)}>Connect again</button>{/if}
        </Entry>
      {/each}
    </ul>
  {/if}
  <p role="status" hidden={!news}>{news}</p>

  {#if known && rows.length}
    <p><button bind:this={adder} class="link" type="button" aria-expanded={adding} onclick={() => (open ? (open = false, what = '') : (open = true, news = ''))}>{adding ? 'Close' : 'Add a subscription'}</button></p>
  {/if}
  {#if known && adding}
    <div class="choices" role="group" aria-label="What do you want to connect?">
      <button class="choice" type="button" disabled={busy} aria-pressed={what === CLAUDE} onclick={() => choose(CLAUDE)}>Claude <small>your subscription</small></button>
      <button class="choice" type="button" disabled={busy} aria-pressed={what === OWN} onclick={() => choose(OWN)}>An address of your own <small>models in your company</small></button>
    </div>
    {#if sources.length}
      <p><button class="link" type="button" aria-expanded={others} onclick={() => { others = !others; if (source) what = ''; }}>{others ? 'Fewer' : 'Other model services'}</button></p>
    {/if}
    {#if others}
      <div class="choices" role="group" aria-label="Other model services">
        {#each sources as s (s.id)}
          <button class="choice" type="button" disabled={busy} aria-pressed={what === s.id} onclick={() => choose(s.id)}>{s.name} <small>a key</small></button>
        {/each}
      </div>
    {/if}

    {#if what === CLAUDE}
      {#key replaces}
        <ClaudeAccountConnect autostart {replaces} oncomplete={() => changed('Claude is connected.')} oncancel={() => { what = ''; open = false; }} />
      {/key}
    {:else if what === OWN}
      <form class="form" onsubmit={saveOwn}>
        <h3>Models at an address of your own</h3>
        <p>Any server that speaks the interface of OpenAI, as nearly all of them do.</p>
        {#if models.length}
          <label class="field">Which model shall your lead use?
            <select bind:value={own.model}>{#each models as m (m)}<option>{m}</option>{/each}</select>
          </label>
        {:else}
          <label class="field">Address <input type="text" inputmode="url" bind:value={own.address} placeholder="https://models.example.com/v1" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
          <label class="field">Key, if the server wants one <input type="password" bind:value={own.key} autocomplete="off" /></label>
          <label class="field">A name for it <input type="text" bind:value={own.name} placeholder="Our models" autocomplete="off" /></label>
        {/if}
        {#if refused}<p class="bad" role="alert">{refused}</p>{/if}
        <div class="buttons">
          <button class="main" disabled={busy || !own.address.trim()}>{busy ? 'Asking the server…' : 'Connect'}</button>
          {#if models.length}<button class="link" type="button" onclick={otherAddress}>Another address</button>{/if}
        </div>
      </form>
    {:else if source}
      <form class="form" onsubmit={saveKey}>
        <h3>{source.name}</h3>
        {#if source.about}<p>{source.about}</p>{/if}
        {#if source.get_key}<p><a class="link" href={source.get_key} target="_blank" rel="noreferrer">Get a key there</a></p>{/if}
        <label class="field">The key for {source.name} <input type="password" bind:value={key} placeholder="paste the key" autocomplete="off" /></label>
        {#if refused}<p class="bad" role="alert">{refused}</p>{/if}
        <div class="buttons"><button class="main" disabled={busy || !key.trim()}>{busy ? 'Saving…' : 'Save key'}</button></div>
      </form>
    {/if}
  {/if}
</div>
