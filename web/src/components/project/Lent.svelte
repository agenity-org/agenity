<!--
  Lent: on whose subscriptions the work of a project runs. Work runs on those of the person who ordered it, and on what
  somebody has lent to the project. Only whoever has connected one lends it and takes it back (docs/adr/0029, 6).

  Props:
    team   the project
-->
<script>
  import { calledBy } from '../../lib/people.svelte.js';
  import { ask } from '../../lib/setup.js';

  let { team } = $props();

  let all = $state.raw(null); // the answer of GET /claude-accounts
  let error = $state(''), news = $state('');
  let choosing = $state(false), busy = $state(false);
  let chosen = $state('');

  const load = () => ask('/claude-accounts').then((a) => { all = a; }, () => {}); // the settings say why
  $effect(() => { load(); const again = setInterval(load, 60_000); return () => clearInterval(again); });

  const here = $derived((all?.accounts ?? []).filter((a) => all.lent?.[a.id]?.includes(team)));
  const mine = $derived((all?.accounts ?? []).filter((a) => all.yours?.includes(a.id) && !a.id.startsWith('installation:')));
  const free = $derived(mine.filter((a) => !here.includes(a)));
  const isMine = (a) => mine.includes(a);

  async function set(a, method, words) {
    if (busy) return;
    busy = true; error = news = '';
    try {
      await ask(`/claude-accounts/${encodeURIComponent(a.id)}/lent/${encodeURIComponent(team)}`, method);
      choosing = false; news = words;
    } catch (e) { error = e?.message || String(e); }
    busy = false;
    await load();
  }
  function lend(e) {
    e.preventDefault();
    const a = free.find((x) => x.id === chosen) ?? free[0];
    if (a) set(a, 'PUT', `${a.label} is lent to ${team}.`);
  }
</script>

{#if all}
  <section aria-label="Subscriptions of this project" data-testid="lent">
    <h3>Subscriptions</h3>
    <p>Each piece of work runs on a subscription of the person who has ordered it{here.length ? ', and on these:' : '.'}</p>
    {#if here.length}
      <ul>
        {#each here as a (a.id)}
          <li><span><b>{a.label}</b> lent by {isMine(a) ? 'you' : all.owners?.[a.id] || calledBy('')}</span>
            {#if isMine(a)}<button type="button" disabled={busy} aria-label={`Take ${a.label} back`} onclick={() => set(a, 'DELETE', `${a.label} is not lent to ${team} any more.`)}>Take back</button>{/if}</li>
        {/each}
      </ul>
    {/if}
    {#if choosing}
      <form onsubmit={lend}>
        <p>All work of {team} may run on it then, whoever has ordered it. You can take it back at any time.</p>
        {#if free.length > 1}<label>Which one? <select bind:value={chosen}>{#each free as a (a.id)}<option value={a.id}>{a.label}</option>{/each}</select></label>{/if}
        <div class="acts"><button class="yes" disabled={busy}>Lend {free.length === 1 ? free[0].label : 'it'}</button> <button type="button" onclick={() => (choosing = false)}>Keep it to myself</button></div>
      </form>
    {:else if free.length}
      <button type="button" onclick={() => { chosen = free[0].id; news = error = ''; choosing = true; }}>Lend one of yours to this project</button>
    {/if}
    {#if error}<p class="bad" role="alert">{error}</p>{/if}
    <p role="status" hidden={!news}>{news}</p>
  </section>
{/if}

<style>
  section { margin: 1.4rem 0 1.2rem; display: grid; justify-items: start; gap: 0.5rem; }
  h3 { margin: 0; font-size: 1rem; }
  p { margin: 0; font-size: 0.9rem; line-height: 1.5; color: var(--calm-fg-muted); }
  ul { width: 100%; max-width: 40rem; margin: 0; padding: 0; list-style: none; border: 1px solid var(--calm-border); border-radius: 12px; }
  li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.3rem 1rem; padding: 0.5rem 0.9rem; font-size: 0.9rem; overflow-wrap: anywhere; }
  li + li { border-top: 1px solid var(--calm-border); }
  form { display: grid; gap: 0.6rem; }
  label { font-size: 0.9rem; }
  select { min-height: 34px; max-width: 100%; padding: 0 0.6rem; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: var(--calm-input); color: var(--calm-fg); font: inherit; }
  .acts { display: flex; flex-wrap: wrap; gap: 0.5rem; }
  button { min-height: 34px; padding: 0 0.9rem; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: transparent; color: var(--calm-fg); font: inherit; font-size: 0.86rem; cursor: pointer; }
  button:hover { background: var(--calm-surface-2); }
  button:disabled { opacity: 0.6; cursor: default; }
  button.yes { border-color: transparent; background: var(--calm-primary); color: var(--calm-on-primary); }
  .bad { color: var(--calm-danger-text); }
  @media (max-width: 700px) { button, select { min-height: 44px; } }
</style>
