<!--
  Artifacts: what agents made for a person, the newest first (docs/adr/0068): of one's own, of the projects or of the organization. What one looks for
  is in the address.

    level     mine, project or organization
    project   the one that the page is about, '' for all that this person sees
    comes     how they come in is asked
    loose     says back whether one of them belongs to no project, so that somebody can sort them
-->
<script>
  import { onDestroy, untrack } from 'svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { LEVELS, artifactNews, list, programName } from '../../lib/artifacts.svelte.js';
  import { offers } from '../../lib/filter.svelte.js';
  import { here, sift, to } from '../../lib/here.svelte.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import ArtifactTile from './ArtifactTile.svelte';

  let { level, project = '', comes = $bindable(false), loose = $bindable(false) } = $props();
  const t = w.artifacts, ONE = 60;

  const base = $derived({ level: LEVELS[level], team: level === 'organization' ? '' : project });
  const looks = $derived({ q: here.asks.q, kind: here.asks.kind, program: here.asks.program }), some = $derived(!!(looks.q || looks.kind || looks.program));
  const path = $derived(list({ ...base, ...looks, limit: ONE }));
  let has = $state.raw(untrack(() => known(path)?.value ?? null)), further = $state.raw({ list: [], next: '' }), trouble = $state(''), gets = $state(false), turn = 0, asked = '';
  async function read() {
    const mine = ++turn, of = path;
    gets = true;
    try {
      const answer = await ask(of);
      if (mine !== turn) return;
      if (asked !== of) further = { list: [], next: '' };
      asked = of; has = answer; trouble = '';
    } catch (e) { if (mine === turn) trouble = e.message; }
    if (mine === turn) gets = false;
  }
  // What was there stays until the answer to the next question comes; of another project nothing stays.
  let whose = '';
  $effect(() => {
    void path; artifactNews();
    const of = JSON.stringify(base), was = known(path)?.value;
    if (was || whose && whose !== of) has = was ?? null;
    whose = of; trouble = '';
    untrack(read);
  });
  $effect(() => onBack(read));

  const all = $derived(has ? [...has.artifacts, ...further.list.filter((a) => !has.artifacts.some((b) => b.id === a.id))] : []);
  const next = $derived(further.list.length ? further.next : has?.next);
  $effect(() => { loose = level === 'project' && (!project || project === 'default') && all.some((a) => a.level === 'project' && !a.where && (!a.team || a.team === 'default')); });
  onDestroy(() => { loose = false; });
  let adds = $state(false);
  async function more() {
    const of = path;
    adds = true;
    try { const answer = await ask(list({ ...base, ...looks, limit: ONE, before: next })); if (of === path) further = { list: [...further.list, ...answer.artifacts], next: answer.next }; }
    catch (e) { trouble = e.message; }
    adds = false;
  }
  // One that everything is by is no choice.
  offers(() => (!has || (!some && all.length < 2) ? [] : [
    ...(has.kinds.length > 1 || looks.kind ? [{ id: 'kind', label: t.kindLabel, every: t.everyKind, options: has.kinds.map((k) => ({ id: k, label: t.kind(k) })) }] : []),
    ...(has.programs.length > 1 || looks.program ? [{ id: 'program', label: t.programLabel, every: t.everyProgram, options: has.programs.map((p) => ({ id: p.id, label: programName(p) })) }] : []),
    { id: 'q', label: t.find, word: true },
  ]));
  const href = (a) => to('library', 'artifacts', a.id, { of: level === 'project' ? '' : level });
</script>

{#snippet every()}<Button onclick={() => sift({ q: '', kind: '', program: '' })}>{t.all}</Button>{/snippet}

<div class="artifacts" data-testid="artifacts" aria-busy={gets && !!has}>
  {#if !has && trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else if !has}<Waiting what={t.looking} rows={6} />
  {:else}
    <AsOf of={path} at={cameAt(path)} />
    {#if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />{/if}
    <p class="unseen" role="status">{some ? t.list(has.total) : ''}</p>
    {#if all.length}
      <ul class="tiles" role="list" aria-label={t.tabs.artifacts}>{#each all as a (a.id)}<li><ArtifactTile {a} href={href(a)} project={level !== 'organization' && !!project ? '' : a.team} /></li>{/each}</ul>
      {#if next}<div class="more"><Button busy={adds} onclick={more}>{adds ? w.parts.trying : t.more}</Button></div>{/if}
    {:else if some}<Empty title={t.noneSuch} action={every}>{t.noneSuchWhy}</Empty>
    {:else}<Empty title={t.none}>{t.noneWhy[level]}</Empty>{/if}
  {/if}
</div>

{#if comes}
  <Sheet title={t.comesTitle} onclose={() => (comes = false)}>
    <div class="comes">
      <table>
        <thead><tr>{#each t.comesHead as h (h)}<th scope="col">{h}</th>{/each}</tr></thead>
        <tbody>{#each t.comesRows as [name, itself, here_] (name)}<tr><th scope="row">{name}</th><td data-head={t.comesHead[1]}>{itself}</td><td data-head={t.comesHead[2]}>{here_}</td></tr>{/each}</tbody>
      </table>
      <p>{t.comesRules}</p>
    </div>
  </Sheet>
{/if}

<style>
  .artifacts { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(15rem, 45%), 1fr)); gap: var(--s4); margin: 0; padding: 0; list-style: none; }
  @media (max-width: 719px) { .tiles { gap: var(--s3); } }
  li { min-width: 0; display: grid; }
  .more { justify-self: start; }
  .unseen { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .comes { display: grid; gap: var(--s4); }
  .comes p { color: var(--soft); }
  table { width: 100%; border-collapse: collapse; text-align: start; }
  th, td { padding: var(--s3) var(--s3) var(--s3) 0; border-top: 1px solid var(--line); text-align: start; vertical-align: top; }
  thead th { border-top: 0; color: var(--soft); font-size: var(--small); }
  tbody th { font-weight: var(--w-strong); white-space: nowrap; }
  /* A phone: one after the other, each with the name of its column. */
  @media (max-width: 599px) {
    thead { display: none; }
    tr { display: block; padding: var(--s3) 0; border-top: 1px solid var(--line); }
    tr:first-child { border-top: 0; }
    tbody th, td { display: block; padding: var(--s1) 0; border: 0; }
    td::before { content: attr(data-head); display: block; color: var(--soft); font-size: var(--small); }
  }
</style>
