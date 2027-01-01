<!--
  Rules (docs/adr/0075): by what the agents work, and who may change it does so here. What stands on this page is what they are told, and what Agenity
  goes by where it decides itself. So far one tab: who does what (GET, PUT /api/v1/rules/who-does-what).

    project   '' for all of them: then what is changed holds for each project that has nothing of its own there
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Page from '../../parts/Page.svelte';
  import Popover from '../../parts/Popover.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { keep, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  import { calledIn } from './called.js';
  import WhoDoesWhat from './WhoDoesWhat.svelte';
  let { project = '' } = $props();
  const t = w.rules, PATH = '/rules/who-does-what', at = (of) => PATH + (of ? `?project=${encodeURIComponent(of)}` : '');

  let all = $state.raw(null), trouble = $state(''), no = $state(''), said = $state(''), busy = $state(false), turn = 0, shown = null;
  async function read() {
    const mine = ++turn;
    try { const got = await ask(at(project)); if (mine === turn) { all = got; trouble = ''; } } catch (why) { if (mine === turn) trouble = why.message; }
  }
  // Again when an agent of the project comes, goes or gets another role.
  const signs = $derived(project ? live.sessions.filter((s) => s.team === project).map((s) => [s.name, s.exited, ...(s.carries || [])].join()).join('|') : '');
  $effect(() => {
    void signs;
    const of = project;
    untrack(() => {
      if (of !== shown) { all = known(at(of))?.value ?? null; trouble = no = said = ''; lists = null; shown = of; }
      read();
    });
  });
  $effect(() => onBack(read));
  const may = $derived(!!all?.may && !isPast());

  async function does(path, method, body) {
    if (busy) return;
    const of = project, before = all, asked = Date.now();
    busy = true; no = said = '';
    try {
      const got = await ask(path, method, { project: of, ...body });
      keep(at(of), got, asked);
      if (of === project) { turn++; all = got; said = news(before, got); }
    } catch (why) { if (of === project) { no = why.message; read(); } }
    busy = false;
  }
  const give = (work, who, part, last = '') => does(PATH, 'PUT', { work, who, part, last });
  const back = (work = '', who = '') => does(`${PATH}/back`, 'POST', { work, who });
  /** What is other than it was, for who does not see it: whoever gets the last word takes it from somebody. */
  const news = (before, now) => now.rows.flatMap((row) => now.columns.map((c) => [row, c, row.cells[c.id]?.part ?? '', before.rows.find((r) => r.id === row.id)?.cells[c.id]?.part ?? '']))
    .filter(([, , is, was]) => is !== was).map(([row, c, is]) => t.cell(row.name, calledIn(c), t.parts[is])).join('. ');

  let lists = $state.raw(null);
  const changes = $derived(all?.rows.flatMap((row) => all.columns.filter((c) => row.cells[c.id]?.set).map((c) => ({ row, c, is: row.cells[c.id] }))) ?? []);
  function list(e) { const r = e.currentTarget.getBoundingClientRect(); lists = { x: r.right, y: r.bottom + 6 }; }
  const file = $derived(all?.file), lies = $derived(!file ? '' : file.why ? t.notInGit(file.path, file.why) : file.waits ? t.soonInGit(file.path) : file.at && changes.length ? t.inGit(file.path, clockOf(file.at)) : '');
</script>

{#snippet actions()}
  {#if all?.changed}<Button sign="reply" aria-haspopup="dialog" onclick={list}>{t.changed(all.changed)}</Button>{/if}
  <Button sign="records" label={t.log} href={to('records', '', '', { kind: 'settings' })} />
{/snippet}

<Page title={t.title} tabs={Object.entries(t.tabs).map(([id, label]) => ({ id, label, href: to('rules', id) }))} tab="who" {actions} wide data-testid="rules">
  {#if isPast()}<p class="soft">{t.now}</p>{/if}
  {#if no}<p class="trouble" role="alert">{no}</p>{/if}
  {#if all}
    <WhoDoesWhat table={all} {project} {may} {busy} ongive={give} onback={back} />
    {#if lies}<p class="soft" class:trouble={!!file.why} data-testid="rules-file">{lies}</p>{/if}
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={8} />{/if}
  <div class="heard" role="status">{said}</div>
</Page>

{#if lists && changes.length}
  <Popover label={t.whatChanged} at={lists} end onclose={() => { lists = null; }} data-testid="rules-changed">
    <ul>
      {#each changes as { row, c, is } (`${row.id}/${c.id}`)}
        <li>
          <div><strong>{t.ofCell(row.name, calledIn(c))}</strong><span>{t.parts[is.part]}</span><small>{t.was(t.parts[is.base])}</small><small>{t.by(is.by, is.at && clockOf(is.at))}</small></div>
          {#if may}<Button sign="reply" label={`${t.back}: ${t.ofCell(row.name, calledIn(c))}`} {busy} onclick={() => back(row.id, c.id)} />{/if}
        </li>
      {/each}
    </ul>
    {#if may}<Button {busy} onclick={() => back()}>{t.allBack}</Button>{/if}
  </Popover>
{/if}

<style>
  p { margin-block: 0 var(--s3); }
  .soft { margin-block-start: var(--s3); color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
  ul { margin: 0 0 var(--s2); padding: 0; list-style: none; }
  li { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); padding: var(--s2); border-block-end: 1px solid var(--line); }
  li div { display: grid; min-width: 0; overflow-wrap: anywhere; }
  small { color: var(--soft); font-size: var(--small); }
</style>
