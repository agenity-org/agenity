<!--
  WsChecks: where the checks after each push run and why there, how much each may use, and which hosts it reaches
  (docs/adr/0039). What a person does not set, Agenity chooses, and both stand here as numbers.
-->
<script>
  import { onMount } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  const t = w.checks;
  let is = $state(null); // what the daemon says
  let error = $state('');
  let says = $state({}); // { of, text, bad }: at what the person has just changed
  let host = $state('');

  async function load() {
    try { is = await ask('/rounds'); error = ''; } catch (e) { error = e?.message || String(e); }
  }
  onMount(load);

  const box = $derived(is?.where?.place === 'box');
  const mine = $derived(is?.settings || {});
  const hosts = $derived(mine.hosts || []);
  const hostsOf = $derived(mine.hosts_of || {}); // by the address of the repository
  const count = (state) => (is?.rounds || []).filter((r) => r.state === state).length;

  /** Each change sends all settings, so the next one waits for the answer: with older ones it would take this one back. */
  let last = Promise.resolve();
  const save = (of, change) => (last = last.then(() => send(of, change)));
  async function send(of, change) {
    says = {};
    try {
      const now = await ask('/rounds/settings', 'PUT', { ...mine, ...change() });
      is = { ...now, rounds: is.rounds };
      says = { of, text: t.saved };
      return true;
    } catch (e) { says = { of, text: e?.message || String(e), bad: true }; return false; }
  }
  const GB = 1024;
  /** One of the three numbers. An empty field lets Agenity choose again. */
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

<h2>{t.settings}</h2>
<p class="lede">{t.lede}</p>
{#if error}<Trouble title={t.notShown} why={error} onagain={load} />
{:else if !is}<Waiting what={t.what} />
{:else if is.off}<p>{is.off}</p>
{:else}
  <section aria-labelledby="checks-where">
    <h3 id="checks-where">{t.where}</h3>
    <p data-testid="checks-where">{is.where.words}</p>
    {#if count('runs') + count('waits')}<p class="says">{t.now(count('runs'), count('waits'))}</p>{/if}
    {#if is.open?.length}<p class="says">{box ? t.notLimited(is.open, is.where.kind === 'cluster') : t.open(is.open)}</p>{/if}
  </section>
  {#if is.where.minutes}
    {#if !box}
      <section class="fields">{@render field('minutes', t.minutes, 1, t.minutesSay)}</section>
    {:else if is.where.memory_mib}
      <section aria-labelledby="checks-size">
        <h3 id="checks-size">{t.size}</h3>
        <p>{t.sizes(is.where.cores)}</p>
        <div class="fields">
          {@render field('minutes', t.minutes, 1, t.minutesSay)}
          {@render field('memory_mib', t.memory, GB, is.where.most_mib ? t.memoryOf(Math.round(is.where.most_mib / GB), is.where.kind === 'cluster') : '')}
          {@render field('disk_mib', t.disk, GB, t.diskSays(Math.round((is.where.most_disk_mib || 0) / GB)))}
          {@render field('at_once', t.atOnce, 1, t.atOnceSays)}
        </div>
        {#if mine.memory_mib || mine.disk_mib || mine.at_once || mine.minutes}<Button onclick={() => save('memory_mib', () => ({ memory_mib: 0, disk_mib: 0, at_once: 0, minutes: 0 }))}>{t.choose}</Button>{/if}
      </section>
    {/if}
  {/if}
  {#if box}
    <section aria-labelledby="checks-hosts">
      <h3 id="checks-hosts">{t.hosts}</h3>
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
    </section>
  {/if}
{/if}

<style>
  section { max-width: 40rem; margin-bottom: var(--s5); }
  h3 { margin: 0 0 var(--s2); font-size: 1rem; }
  h4 { margin: var(--s3) 0 var(--s1); font-size: var(--small); }
  .says { margin-top: var(--s1); color: var(--soft); font-size: var(--small); }
  .bad { color: var(--red); }
  .fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr)); gap: var(--s4); margin: var(--s3) 0; }
  label { display: block; margin-bottom: var(--s1); font-weight: var(--w-strong); }
  input { box-sizing: border-box; width: 100%; min-height: var(--size-tap); padding: var(--s2) var(--s3); border: 1px solid var(--edge); background: var(--ground); color: var(--ink); font-size: max(16px, 1em); }
  input::placeholder { color: var(--soft); opacity: 1; }
  .fields input { width: 7rem; }
  ul { list-style: none; margin: 0; padding: 0; overflow-wrap: anywhere; }
  .usual { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: var(--s2) 0; color: var(--soft); font-size: var(--small); }
  .yours li { display: flex; align-items: center; justify-content: space-between; min-height: var(--size-tap); border-top: 1px solid var(--line); }
  form { margin-top: var(--s4); }
  form div { display: flex; gap: var(--s2); }
  form input { flex: 1; min-width: 0; }
</style>
