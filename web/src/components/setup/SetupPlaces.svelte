<!--
  SetupPlaces: where agents may run. The lead chooses only from the places that are ticked here.
  Each says what it costs, who can read what runs there, and what it still needs. The daemon asks
  the places themselves, so that is what is so now.

  Props:
    onchange()   a place was allowed or taken away, or its account came or went
-->
<script>
  import Entry from './Entry.svelte';
  import SignInsThere from '../ws/SignInsThere.svelte';
  import { EMPTY, loadRegister } from '../../lib/register.js';
  import { ask } from '../../lib/setup.js';
  import './setup.css';

  let { onchange = () => {} } = $props();

  let places = $state(null);
  let asks = $state([]); // the accounts that need a sign-in in the cluster too
  let moves = $state(null); // how many agents share one container, and whether they get their own by themselves
  let register = $state(EMPTY); // the accounts of the places
  let vault = $state([]);
  let error = $state('');
  async function load() {
    error = '';
    try {
      const [s, r, v] = await Promise.all([ask('/setup'), loadRegister(), ask('/vault').catch(() => [])]);
      places = s.places.all;
      asks = s.places.sign_ins || [];
      moves = s.places.moves || null;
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
      const now = (await ask('/setup', 'PUT', { places: places.filter((p) => (p.id === id ? on : p.chosen)).map((p) => p.id) })).places;
      places = now.all;
      asks = now.sign_ins || [];
      moves = now.moves || null;
      onchange();
    } catch (e) {
      error = e?.message || String(e);
      places = places.map((p) => ({ ...p })); // the tick goes back
    }
  }
  async function letMove(on) {
    error = '';
    try {
      moves = (await ask('/setup', 'PUT', { moves: on })).places.moves || null;
    } catch (e) {
      error = e?.message || String(e);
      moves = { ...moves };
    }
  }
  const share = $derived(!moves?.share ? 'No agent is in the one container of this installation any more.'
    : moves.share === 1 ? 'One agent still runs in the one container of this installation.'
    : `${moves.share} agents still share the one container of this installation, and its memory.`);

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
    {#if error}<p><button class="link" type="button" onclick={load}>Try again</button></p>{:else}<p role="status">Loading…</p>{/if}
  {:else}
    <ul class="entries" aria-label="Places for agents">
      {#each places as p (p.id)}
        {@const entry = register.places.find((r) => r.id === p.id)}
        <li class="place">
          <label class="tick">
            <input type="checkbox" checked={p.chosen} disabled={!p.ready} aria-describedby={`about-${p.id}`} onchange={(e) => { const on = e.currentTarget.checked; e.currentTarget.checked = p.chosen; allow(p.id, on); }} />
            <b>{p.name}</b>{#if p.installation}<span class="mark">from your installation</span>{/if}
          </label>
          <div id={`about-${p.id}`}>
            <p>{p.about} {readers[p.trust] ?? ''} {price(p)}</p>
            {#if p.ready && entry?.by_itself}<p>{entry.by_itself}</p>{/if}
            {#if !p.ready}<p class="needs">No agent can start there now. {entry?.missing ?? ''}</p>{/if}
          </div>
          {#if moves?.place === p.id}
            <div class="moves" data-testid="moves">
              <p>{share}</p>
              <label class="tick">
                <input type="checkbox" checked={moves.on} onchange={(e) => { const on = e.currentTarget.checked; e.currentTarget.checked = moves.on; letMove(on); }} />
                Each gets a container of its own when it has nothing to do
              </label>
            </div>
          {/if}
          <SignInsThere asks={asks.filter((a) => a.place === p.id)} onchanged={() => { load(); onchange(); }} />
          {#if entry?.account}
            {#each vault.filter((v) => v.provider === entry.account) as v (v.id)}
              <ul class="entries"><Entry name={v.label || p.name} says="Connected" remove={remove(v)} /></ul>
            {:else}
              {#if connecting === p.id}
                <form class="form" onsubmit={(e) => connect(e, p, entry.account)}>
                  <label class="field">The key for {p.name} <input type="password" bind:value={key} placeholder="paste the key" autocomplete="off" /></label>
                  <div class="buttons">
                    <button class="main" disabled={busy || !key.trim()}>{busy ? 'Saving…' : 'Save key'}</button>
                    {#if entry.get_key}<a class="link" href={entry.get_key} target="_blank" rel="noreferrer">Get a key there</a>{/if}
                  </div>
                </form>
              {:else}
                <button class="link" type="button" onclick={() => { connecting = p.id; key = ''; }}>Connect your {p.name} account</button>
              {/if}
            {/each}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .place { padding: 0.55rem 0.8rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 12px; }
  .place p { margin: 0.1rem 0 0.2rem 1.65rem; }
  .place .needs { color: var(--warn); }
  .moves { margin-left: 1.65rem; }
  .moves p { margin-left: 0; }
  .mark { padding: 0 0.5rem; border: 1px solid var(--calm-border-strong); border-radius: 999px; color: var(--calm-fg-muted); font-size: 0.85rem; }
</style>
