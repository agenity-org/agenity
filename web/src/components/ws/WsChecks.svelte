<!--
  WsChecks: where the checks after each push run and why there, how much each may use, and which hosts it reaches
  (docs/adr/0039). What a person does not set, Agenity chooses, and both stand here as numbers. A cluster of the
  person's own that calls Agenity (docs/adr/0045) can be chosen for them. Then they run there or wait.
-->
<script>
  import { onMount } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  // open: a link leads to what a box may use. is: what the daemon says, for who shows it too
  let { open = false, is = $bindable(null) } = $props();
  const t = w.checks, TIME = to('rules', 'limits', 'check-time', { project: '' }); // how long one may take is a limit for all projects
  let size = $state(false), reach = $state(false);
  $effect(() => { if (open) size = true; });
  let error = $state('');
  let says = $state({}); // { of, text, bad }: at what the person has just changed
  let host = $state('');

  let changes = 0; // what was asked before a change says nothing about now
  async function load() {
    const before = changes;
    try {
      const now = await ask('/rounds');
      if (before === changes) is = now;
      error = '';
    } catch (e) { if (!is) error = e?.message || String(e); }
  }
  // The line of a cluster can go down and come back while somebody looks at this.
  onMount(() => {
    load();
    const clock = setInterval(() => { if (!document.hidden) load(); }, 10_000);
    return () => clearInterval(clock);
  });

  const box = $derived(is?.where?.place === 'box');
  const far = $derived(t.clusters.includes(is?.where?.kind)); // the boxes are in one, that of Agenity or another
  const places = $derived([{ id: '', name: t.proposed, about: t.own[is?.own || 'beside'] }, ...(is?.clusters || []).map((c) => ({ id: c.id, name: c.name, about: c.away || t.connected }))]);
  const mine = $derived(is?.settings || {});
  const hosts = $derived(mine.hosts || []);
  const hostsOf = $derived(mine.hosts_of || {}); // by the address of the repository
  const count = (state) => (is?.rounds || []).filter((r) => r.state === state).length;

  /** Each change sends all settings, so the next one waits for the answer: with older ones it would take this one back. */
  let last = Promise.resolve();
  const save = (of, change, done = t.saved) => (last = last.then(() => send(of, change, done)));
  async function send(of, change, done) {
    says = {}; changes++;
    try {
      const now = await ask('/rounds/settings', 'PUT', { ...mine, ...change() });
      is = { ...now, rounds: is.rounds };
      says = { of, text: done };
      return true;
    } catch (e) { says = { of, text: e?.message || String(e), bad: true }; return false; } finally { changes++; }
  }
  let picked = $state(null); // the place that the daemon is told just now
  async function place(id) {
    picked = id;
    await save('at', () => ({ at: id }), t.moved);
    picked = null; // the daemon says what holds
  }
  const GB = 1024;
  /** One of the numbers. An empty field lets Agenity choose again. */
  async function number(e, name, unit) {
    const field = e.currentTarget;
    const typed = Math.round(Number(field.value) * unit) || 0;
    if (!(await save(name, () => ({ [name]: typed })))) return;
    field.value = String(is.where[name] / unit);
  }
  async function add(e) {
    e.preventDefault();
    if (host.trim() && (await save('hosts', () => ({ hosts: [...hosts, host] })))) host = '';
  }
</script>

{#snippet said(of, usual = '')}
  <p class="says" class:bad={says.of === of && says.bad} role="status" id={`checks-${of}-says`}>{says.of === of ? says.text : usual}</p>
{/snippet}
{#snippet field(name, label, unit, usual)}
  <div class="field">
    <label for={`checks-${name}`}>{label}</label>
    <input id={`checks-${name}`} type="number" min="1" step={unit === 1 ? 1 : 'any'} value={is.where[name] / unit} onchange={(e) => number(e, name, unit)} aria-describedby={`checks-${name}-says`} />
    {@render said(name, usual)}
  </div>
{/snippet}

<div class="checks">
{#if error}<Trouble title={t.notShown} why={error} onagain={load} />
{:else if !is}<Waiting what={t.what} />
{:else if is.off}<p>{is.off}</p>
{:else}
  <section aria-labelledby="checks-where">
    <div class="head"><h3 id="checks-where">{t.where}</h3><Button href={to('places', 'all', 'clusters')}>{places.length > 1 ? t.another : t.first}</Button></div>
    <p data-testid="checks-where">{is.where.words}{#if is.where.help}{' '}{is.where.help}{/if}</p>
    {#if count('runs') + count('waits')}<p class="says">{t.now(count('runs'), count('waits'))}</p>{/if}
    {#if is.open?.length}<p class="says">{box ? t.notLimited(is.open, far) : t.open(is.open)}</p>{/if}
    {#if places.length > 1}
      <div class="places" role="radiogroup" aria-labelledby="checks-where" aria-describedby="checks-at-says">
        {#each places as p (p.id)}
          <label class:on={(picked ?? mine.at ?? '') === p.id}>
            <input type="radio" name="checks-at" value={p.id} checked={(picked ?? mine.at ?? '') === p.id} onchange={() => place(p.id)} />
            <span><b>{p.name}</b><small>{p.about}</small></span>
          </label>
        {/each}
      </div>
    {/if}
    {@render said('at')}
  </section>
  {#if is.where.minutes}
    {#if !box}
      <p>{t.takes(is.where.minutes)} <a href={TIME}>{t.underRules}</a></p>
    {:else if is.where.memory_mib}
      <Fold title={t.size} says={t.sizeNow(is.where.cores, Math.round(is.where.memory_mib / GB), is.where.minutes, is.where.at_once)} open={size} onopen={(on) => (size = on)}>
        <p>{t.sizes} {t.takes(is.where.minutes)} <a href={TIME}>{t.underRules}</a></p>
        <div class="fields">
          {@render field('cores', t.cores, 1, is.where.most_cores ? t.coresOf(is.where.most_cores, far) : '')}
          {@render field('memory_mib', t.memory, GB, is.where.most_mib ? t.memoryOf(Math.round(is.where.most_mib / GB), far) : '')}
          {@render field('disk_mib', t.disk, GB, t.diskSays(Math.round((is.where.most_disk_mib || 0) / GB)))}
          {@render field('at_once', t.atOnce, 1, t.atOnceSays)}
          {@render field('tries', t.triesAtOnce, 1, t.triesAtOnceSays)}
        </div>
        {#if mine.memory_mib || mine.disk_mib || mine.at_once || mine.cores || mine.tries}<Button onclick={() => save('memory_mib', () => ({ memory_mib: 0, disk_mib: 0, at_once: 0, cores: 0, tries: 0 }))}>{t.choose}</Button>{/if}
      </Fold>
    {/if}
  {/if}
  {#if box}
    <Fold title={t.hosts} says={t.hostsNow((is.usual_hosts || []).length + hosts.length + Object.values(hostsOf).flat().length)} open={reach} onopen={(on) => (reach = on)}>
      <p>{t.hostsSay}</p>
      <ul class="usual">{#each is.usual_hosts || [] as h (h)}<li>{h}</li>{/each}</ul>
      {#if hosts.length}
        <h4>{t.yours}</h4>
        <ul class="yours" data-testid="checks-hosts">
          {#each hosts as h (h)}<li><span>{h}</span><Button sign="close" label={t.remove(h)} onclick={() => save('hosts', () => ({ hosts: hosts.filter((x) => x !== h) }))} /></li>{/each}
        </ul>
      {/if}
      {#each Object.entries(hostsOf) as [repo, its] (repo)}
        <h4>{t.only(repo.split('/').slice(-2).join('/'))}</h4>
        <ul class="yours" data-testid="checks-hosts-of">
          {#each its as h (h)}<li><span>{h}</span><Button sign="close" label={t.removeOf(h, repo.split('/').slice(-2).join('/'))} onclick={() => save('hosts', () => ({ hosts_of: { ...hostsOf, [repo]: (hostsOf[repo] || []).filter((x) => x !== h) } }))} /></li>{/each}
        </ul>
      {/each}
      <form onsubmit={add}>
        <label for="checks-host">{t.add}</label>
        <div><input id="checks-host" bind:value={host} placeholder="registry.example.org" autocapitalize="none" autocomplete="off" spellcheck="false" aria-describedby="checks-hosts-says" /><Button type="submit">{t.addIt}</Button></div>
        {@render said('hosts', t.addSays)}
      </form>
    </Fold>
  {/if}
{/if}
</div>

<style>
  section, .checks > :global(.fold) { max-width: 40rem; margin-bottom: var(--s5); }
  .checks > :global(.fold + .fold) { margin-top: calc(-1 * var(--s5)); }
  h3 { margin: 0 0 var(--s2); font-size: 1rem; }
  h4 { margin: var(--s3) 0 var(--s1); font-size: var(--small); }
  .says { margin-top: var(--s1); color: var(--soft); font-size: var(--small); }
  .says:empty { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s1) var(--s3); }
  .places { margin: var(--s3) 0; border-bottom: 1px solid var(--line); }
  .places label { display: flex; align-items: flex-start; gap: var(--s3); min-height: 60px; margin: 0; padding: var(--s3); padding-inline-start: 0; border-top: 1px solid var(--line); font-weight: inherit; cursor: pointer; }
  .places .on { padding-inline-start: var(--s4); border-top-color: transparent; background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .places label:has(input:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: 0; }
  .places input { flex: 0 0 auto; width: 20px; height: 20px; min-height: 0; margin: 2px 0 0; accent-color: var(--ink); }
  .places span { min-width: 0; overflow-wrap: anywhere; }
  small { display: block; color: var(--soft); font-size: var(--small); }
  .bad { color: var(--red); }
  .fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr)); gap: var(--s4); margin: var(--s3) 0; }
  label { display: block; margin-bottom: var(--s1); font-weight: var(--w-strong); }
  input { box-sizing: border-box; width: 100%; min-height: var(--size-tap); padding: var(--s2) var(--s3); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font-size: max(16px, 1em); }
  input::placeholder { color: var(--soft); opacity: 1; }
  .fields input { width: 7rem; }
  ul { list-style: none; margin: 0; padding: 0; overflow-wrap: anywhere; }
  .usual { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: var(--s2) 0; color: var(--soft); font-size: var(--small); }
  .yours li { display: flex; align-items: center; justify-content: space-between; min-height: var(--size-tap); border-top: 1px solid var(--line); }
  form { margin-top: var(--s4); }
  form div { display: flex; gap: var(--s2); }
  form input { flex: 1; min-width: 0; }
</style>
