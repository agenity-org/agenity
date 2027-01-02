<!--
  WsClusters: the clusters somewhere else that call this Agenity (docs/adr/0045). A new one gets one command, which
  stands here once; from its first call on it has a key of its own, and the list says how its line is. Which one runs
  the checks a person chooses at the checks (WsChecks).

    onchange   one came, went or has another line now
    onchoose   the way to the checks, where one of them is chosen
-->
<script>
  import { onMount, tick, untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { keep, known } from '../../lib/kept.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { onchange = () => {}, onchoose } = $props();
  const MADE = 'cluster command'; // it is said only once, so it stays while somebody looks at something else here
  const t = w.clusters, lines = (all) => JSON.stringify(all.clusters.map((c) => [c.id, c.name, c.state]));
  let is = $state(null); // what the daemon says
  let error = $state('');
  let name = $state('');
  let wrong = $state(''); // why it did not take what the person has just asked for
  let making = $state(false);
  let one = $state(known(MADE)?.value ?? null); // the cluster whose command is on the screen
  $effect(() => { const now = $state.snapshot(one); untrack(() => keep(MADE, now)); });
  let said = $state(''); // about the command, or that it has worked
  let came = $state(false); // one has just called for the first time
  let checks = $state(''); // the ID of the one that is chosen for the checks
  let leaving = $state(''); // the ID of the one that the person is about to take out
  let command = $state(); // where it stands
  let hurdles = $state(false); // what can stand in its way is open

  async function load() {
    try {
      const [now, rounds] = await Promise.all([ask('/clusters'), ask('/rounds')]);
      checks = rounds.settings?.at || '';
      const its = one && now.clusters.find((c) => c.id === one.id);
      if (its && !its.awaited) { // somebody has come with it, or its hour is over
        came = its.state === 'here' && Date.now() < Date.parse(one.until);
        said = came ? t.connected(its.name) : Date.now() < Date.parse(one.until) ? '' : t.over;
        one = null;
      }
      if (is && lines(is) !== lines(now)) onchange();
      is = now; error = '';
    } catch (e) { error = e?.message || String(e); }
  }
  // It can call at any moment while its command is on the screen.
  onMount(() => {
    load();
    let turn = 0;
    const clock = setInterval(() => { if (!document.hidden && ++turn % (is?.clusters.some((c) => c.awaited) ? 1 : 5) === 0) load(); }, 2000);
    return () => clearInterval(clock);
  });

  async function get(path, body) {
    making = true; wrong = ''; said = ''; came = false; leaving = ''; hurdles = false;
    try {
      one = await ask(path, 'POST', body);
      name = '';
      await load();
      await tick();
      command?.focus();
    } catch (e) { wrong = e?.message || String(e); }
    making = false;
  }
  function add(e) { e.preventDefault(); if (name.trim()) get('/clusters', { name }); }

  async function remove(c) {
    wrong = '';
    try { await ask(`/clusters/${encodeURIComponent(c.id)}`, 'DELETE'); if (one?.id === c.id) one = null; } catch (e) { wrong = e?.message || String(e); }
    leaving = '';
    await load();
  }
  async function copy() {
    try { await navigator.clipboard.writeText(one.command); said = t.copied; } catch { said = t.notCopied; }
  }
</script>

{#snippet choose()}<Button onclick={onchoose}>{t.choose}</Button>{/snippet}

<p class="lede">{t.lede}</p>
{#if error}<Trouble title={t.notShown} why={error} onagain={load} />
{:else if !is}<Waiting what={t.what} />
{:else}
  {#if one}
    <section class="command" aria-labelledby="cluster-command" data-testid="cluster-command">
      <h3 id="cluster-command">{t.run(one.name)}</h3>
      {#if one.unseen}<p class="bad" data-testid="cluster-unseen">{one.unseen}</p>{/if}
      {#if one.file}
        <p>{t.take}</p>
        <div class="acts"><Button sign="load" href={one.file} download="">{t.file(one.file.split('/').pop())}</Button></div>
      {/if}
      <p id="cluster-how">{t.how}</p>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (it is longer than the screen, so the keyboard has to get into it) -->
      <pre bind:this={command} tabindex="0" role="region" aria-labelledby="cluster-how"><code>{one.command}</code></pre>
      <div class="acts"><Button full onclick={copy}>{t.copy}</Button><Button onclick={() => { one = null; said = ''; }}>{t.close}</Button></div>
      <p>{t.once(one.until)}</p>
      <h4>{t.needs}</h4>
      <ul class="needs"><li>{t.you}</li><li>{t.cluster(is.to, is.from)}</li></ul>
      <Fold title={t.hurdles} says={t.hurdlesSay} level={4} open={hurdles} onopen={(on) => (hurdles = on)} data-testid="cluster-hurdles">
        <dl>
          {#each t.hurdle(is.images, one.look) as h (h.what)}
            <dt>{h.what}</dt>
            <dd>{h.does}{#if h.code}<code>{h.code}</code>{/if}</dd>
          {/each}
        </dl>
        <p>{t.stays}</p>
      </Fold>
    </section>
  {/if}
  <p class="says" role="status">{said}</p>
  {#if came}<p class="onward">{@render choose()}</p>{/if}

  {#if is.clusters.length}
    <ul class="all" data-testid="clusters">
      {#each is.clusters as c (c.id)}
        <li>
          <div class="who">
            <b>{c.name}</b>
            <span class:up={c.state === 'here'}>{t.state[c.state]?.(c.since) ?? c.state}</span>
            {#if c.awaited && c.state !== 'expected'}<span>{t.awaited}</span>{:else if c.other}<span>{t.other(c.version, is.version)}</span>{/if}
            {#if c.refused}<span class="bad">{t.refused(c.refused)}</span>{/if}
            {#if c.id === checks}<span class="up">{t.runsChecks}</span>{/if}
            {#if leaving === c.id}<span>{#if c.id === checks}{t.checksWait}{' '}{/if}{t.sure(c.remove)}</span>{/if}
          </div>
          <div class="acts">
            {#if leaving === c.id}
              <Button danger onclick={() => remove(c)} label={t.removeIt(c.name)}>{t.remove}</Button>
              <Button onclick={() => (leaving = '')}>{t.keep}</Button>
            {:else}
              {#if is.to}<Button onclick={() => get(`/clusters/${encodeURIComponent(c.id)}/again`, {})} busy={making} label={t.againFor(c.name)}>{t.again}</Button>{/if}
              <Button onclick={() => (leaving = c.id)} label={t.removeIt(c.name)}>{t.remove}</Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if !came && is.clusters.some((c) => ['here', 'silent'].includes(c.state))}<p class="onward">{@render choose()}</p>{/if}
  {:else if !is.why}<p class="says">{t.none}</p>{/if}

  {#if is.why}<p>{is.why}</p>
  {:else}
    <form onsubmit={add}>
      <label for="cluster-name">{t.name}</label>
      <div><input id="cluster-name" bind:value={name} placeholder={t.example} maxlength="40" autocomplete="off" aria-describedby="cluster-wrong" /><Button type="submit" busy={making}>{t.connect}</Button></div>
    </form>
  {/if}
  <p id="cluster-wrong" class="bad" role="alert">{wrong}</p>
{/if}

<style>
  section, form, .all, .lede { max-width: 44rem; }
  h3 { margin: 0 0 var(--s2); font-size: 1rem; }
  h4 { margin: var(--s4) 0 var(--s1); font-size: var(--small); }
  .command { margin-bottom: var(--s4); padding: var(--s4); border: var(--size-stroke) solid var(--ink); }
  pre { margin: var(--s2) 0; padding: var(--s3); border: 1px solid var(--edge); background: var(--ground); white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--small); user-select: all; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .command .acts { margin: var(--s3) 0; }
  .command > .bad { margin: 0 0 var(--s3); }
  ul { margin: 0; padding: 0; list-style: none; }
  .needs { display: grid; gap: var(--s2); padding-inline-start: var(--s4); list-style: disc; color: var(--soft); font-size: var(--small); }
  .command :global(.fold) { margin-top: var(--s4); }
  dl { margin: var(--s2) 0 0; font-size: var(--small); }
  dt { font-weight: var(--w-strong); }
  dd { margin: var(--s1) 0 var(--s4); color: var(--soft); overflow-wrap: anywhere; }
  dd code { display: block; margin-top: var(--s1); padding: var(--s2); border: 1px solid var(--edge); background: var(--ground); color: var(--ink); user-select: all; }
  .all { margin-bottom: var(--s5); }
  .all li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s4); padding: var(--s3) 0; border-top: 1px solid var(--line); }
  .who { flex: 1 1 16rem; display: grid; gap: var(--s1); min-width: 0; overflow-wrap: anywhere; }
  .who span { color: var(--soft); font-size: var(--small); }
  .who .up { color: var(--ink); }
  .says { color: var(--soft); font-size: var(--small); }
  .onward { margin: 0 0 var(--s5); }
  .says:empty, .bad:empty { display: none; }
  .bad, .who .bad { color: var(--red); }
  label { display: block; margin-bottom: var(--s1); font-weight: var(--w-strong); }
  form div { display: flex; flex-wrap: wrap; gap: var(--s2); }
  input { box-sizing: border-box; flex: 1 1 12rem; min-width: 0; min-height: var(--size-tap); padding: var(--s2) var(--s3); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font-size: max(16px, 1em); }
  input::placeholder { color: var(--soft); opacity: 1; }
</style>
