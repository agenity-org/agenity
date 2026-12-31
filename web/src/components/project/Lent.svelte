<!--
  Lent: on whose subscriptions the work of a project runs. Work runs on those of the person who ordered it, and on what
  somebody has lent to the project. Only whoever has connected one lends it and takes it back (docs/adr/0029, 6).

  Props:
    team   the project
-->
<script>
  import { calledBy } from '../../lib/people.svelte.js';
  import { ask } from '../../lib/setup.js';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { w } from '../../words/index.js';

  let { team } = $props();
  const p = w.people;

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
    if (a) set(a, 'PUT', p.isLent(a.label, team));
  }
</script>

{#if all}
  <section aria-label={p.subscriptionsOf} data-testid="lent">
    <h3>{p.subscriptions}</h3>
    <p>{p.runsOn(here.length)}</p>
    {#if here.length}
      <Rows label={p.subscriptionsOf}>
        {#each here as a (a.id)}
          {#snippet back()}<Button label={p.takeThisBack(a.label)} {busy} onclick={() => set(a, 'DELETE', p.notLentAnyMore(a.label, team))}>{p.takeBack}</Button>{/snippet}
          <Row title={a.label} more={p.lentBy(isMine(a) ? p.you : all.owners?.[a.id] || calledBy(''))} tail={isMine(a) ? back : undefined} />
        {/each}
      </Rows>
    {/if}
    {#if choosing}
      <form onsubmit={lend}>
        <p>{p.lendWhy(team)}</p>
        {#if free.length > 1}<label>{p.whichOne} <select bind:value={chosen}>{#each free as a (a.id)}<option value={a.id}>{a.label}</option>{/each}</select></label>{/if}
        <div class="acts"><Button full type="submit" {busy}>{p.lend(free.length === 1 ? free[0].label : '')}</Button><Button onclick={() => (choosing = false)}>{p.keep}</Button></div>
      </form>
    {:else if free.length}
      <Button onclick={() => { chosen = free[0].id; news = error = ''; choosing = true; }}>{p.lendOne}</Button>
    {/if}
    {#if error}<p class="wrong" role="alert">{error}</p>{/if}
    <p role="status" hidden={!news}>{news}</p>
  </section>
{/if}

<style>
  section { display: grid; justify-items: start; gap: var(--s2); max-width: 40rem; margin: var(--s5) 0; }
  section > :global(ul) { width: 100%; }
  h3 { margin: 0; font-size: var(--name); font-weight: var(--w-head); }
  p { margin: 0; color: var(--soft); font-size: var(--small); }
  form { display: grid; gap: var(--s3); }
  select { min-height: var(--size-tap); max-width: 100%; padding: 0 var(--s3); border: 1px solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
