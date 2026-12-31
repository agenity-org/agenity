<!--
  SetupPlaces: where agents may run. The lead chooses only from the places that are ticked here.
  Each says what it costs, who can read what runs there, and what it still needs. The daemon asks
  the places themselves, so that is what is so now.

  Props:
    onchange()   a place was allowed or taken away, or its account came or went
-->
<script>
  import Entry from './Entry.svelte';
  import { EMPTY, loadRegister } from '../../lib/register.js';
  import { ask } from '../../lib/setup.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import Field from '../../parts/Field.svelte';

  let { onchange = () => {} } = $props();

  let places = $state(null);
  let register = $state(EMPTY); // the accounts of the places
  let vault = $state([]);
  let error = $state('');
  async function load() {
    error = '';
    try {
      const [s, r, v] = await Promise.all([ask('/setup'), loadRegister(), ask('/vault').catch(() => [])]);
      places = s.places.all;
      register = r;
      vault = Array.isArray(v) ? v : v.creds || [];
    } catch (e) {
      error = e?.message || String(e);
    }
  }
  $effect(() => { load(); });

  async function allow(id, on) {
    error = '';
    try {
      places = (await ask('/setup', 'PUT', { places: places.filter((p) => (p.id === id ? on : p.chosen)).map((p) => p.id) })).places.all;
      onchange();
    } catch (e) {
      error = e?.message || String(e);
      places = places.map((p) => ({ ...p })); // the tick goes back
    }
  }

  let connecting = $state('');
  let key = $state('');
  let busy = $state(false);
  async function connect(event, p, account) {
    event.preventDefault();
    busy = true;
    error = '';
    try {
      await ask('/vault', 'POST', { provider: account, label: p.name, value: key.trim() });
      connecting = key = '';
      await load();
      onchange();
    } catch (e) {
      error = e?.message || String(e);
    } finally {
      busy = false;
    }
  }
  const price = (p) => (p.usd_per_hour ? `About $${Number(p.usd_per_hour.toFixed(2))} for each hour.` : p.trust === 'own' ? 'It costs nothing more.' : '');
  const readers = { own: 'Nobody else can read what runs there.', checked: 'Somebody checked these computers.' };

  const remove = (v) => async () => {
    await ask(`/vault/${encodeURIComponent(v.id)}`, 'DELETE');
    await load();
    onchange();
  };
</script>

<div class="setup" data-testid="setup-places">
  {#if error}
    <p class="bad" role="alert">{error}</p>
  {/if}
  {#if !places}
    {#if error}<p><Button quiet onclick={load}>Try again</Button></p>{:else}<Waiting what="the places" rows={2} />{/if}
  {:else}
    <ul class="entries" aria-label="Places for agents">
      {#each places as p (p.id)}
        {@const entry = register.places.find((r) => r.id === p.id)}
        <li class="place">
          <label class="tick">
            <input type="checkbox" checked={p.chosen} disabled={!p.ready} aria-describedby={`about-${p.id}`} onchange={(e) => { const on = e.currentTarget.checked; e.currentTarget.checked = p.chosen; allow(p.id, on); }} />
            <span><b>{p.name}</b>{#if p.installation}<small>from your installation</small>{/if}</span>
          </label>
          <div id={`about-${p.id}`}>
            <p>{p.about} {readers[p.trust] ?? ''} {price(p)}</p>
            {#if p.ready && entry?.by_itself}<p>{entry.by_itself}</p>{/if}
            {#if !p.ready}<p class="needs">No agent runs there yet. {entry?.missing ?? ''}</p>{/if}
          </div>
          {#if entry?.account}
            {#each vault.filter((v) => v.provider === entry.account) as v (v.id)}
              <ul class="entries"><Entry name={v.label || p.name} says="Connected" remove={remove(v)} /></ul>
            {:else}
              {#if connecting === p.id}
                <form class="form" onsubmit={(e) => connect(e, p, entry.account)}>
                  <Field label={`The key for ${p.name}`}><input type="password" bind:value={key} placeholder="paste the key" autocomplete="off" /></Field>
                  <div class="buttons">
                    <Button full {busy} disabled={!key.trim()} type="submit">{busy ? 'Saving…' : 'Save key'}</Button>
                    {#if entry.get_key}<a href={entry.get_key} target="_blank" rel="noreferrer">Get a key there</a>{/if}
                  </div>
                </form>
              {:else}
                <Button quiet onclick={() => { connecting = p.id; key = ''; }}>Connect your {p.name} account</Button>
              {/if}
            {/each}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .place { padding: var(--s1) 0 var(--s3); border-top: 1px solid var(--line); }
  .place:first-child { border-top: 0; }
  .place > :not(.tick) { margin-inline-start: 32px; }
  .place p { font-size: var(--small); }
  .place p.needs { color: var(--ink); }
  .place .form { margin-top: var(--s2); }
  small { display: block; color: var(--soft); }
</style>
