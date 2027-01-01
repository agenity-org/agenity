<!--
  Lessons: what the agents of a project have learned, whoever they were (docs/adr/0068). What an agent has written down waits for somebody who says
  that it is right; what holds stands in the repository, and every agent gets it with a ticket that it fits.

    team     the project
    onopen   (number, project) the sheet of a ticket
-->
<script>
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import Words from '../chat/Words.svelte';
  import { about, when } from '../../lib/library.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { lang, w } from '../../words/index.js';
  let { team, onopen = () => {} } = $props();
  const t = w.artifacts.lessons, path = $derived(about(team));

  let has = $state.raw(null), trouble = $state(''), busy = $state(''), wrong = $state({});
  async function read() {
    try { has = await ask(path); trouble = ''; } catch (e) { trouble = e.message; }
  }
  $effect(() => { has = known(path)?.value ?? null; read(); });
  $effect(() => onBack(read));
  async function says(lesson, word) {
    if (busy) return;
    busy = lesson.id + word; wrong = {};
    try { has = await ask(about(team, 'lesson'), 'POST', { id: lesson.id, word }); root?.focus({ preventScroll: true }); } catch (e) { wrong = { [lesson.id]: e.message }; }
    busy = '';
  }
  let root = $state();
  const all = $derived(has?.lessons || []), drafts = $derived(all.filter((l) => l.state === 'draft')), holds = $derived(all.filter((l) => ['confirmed', 'holds', 'leaves'].includes(l.state)));
</script>

{#snippet one(l)}
  <li data-lesson={l.id}>
    <h3>{l.title}</h3>
    <Words text={l.text} repo={has.repo} />
    <p class="soft">
      {t.by(l.by, when(l.when, Date.now(), lang))}{#if l.ticket}{' '}<button type="button" onclick={() => onopen(l.ticket, team)}>#{l.ticket}</button>{/if}
      {#if l.rests_on?.length}<br />{t.rests(l.rests_on)}{/if}
      {#if l.given}<br />{t.helped(l.given, l.helped)}{/if}
    </p>
    {#if l.strange}<p class="soft">{t.strange}</p>{/if}
    {#if l.moved?.length}<p><b>{t.moved}</b></p>{/if}
    {#each l.doubt || [] as d, i (i)}{#if d.why}<p class="soft"><q>{d.why}</q></p>{/if}{/each}
    {#if t.state[l.state]}<p><b>{t.state[l.state]}</b></p>
    {:else if mayIn(team, 'work.order')}
      <div class="row">
        {#if l.state === 'draft'}<Button full busy={busy === `${l.id}right`} onclick={() => says(l, 'right')}>{t.right}</Button><Button busy={busy === `${l.id}wrong`} onclick={() => says(l, 'wrong')}>{t.wrong}</Button>
        {:else}<Button quiet busy={busy === `${l.id}wrong`} onclick={() => says(l, 'wrong')}>{t.no}</Button>{/if}
      </div>
    {/if}
    {#if wrong[l.id]}<p class="wrong" role="alert">{wrong[l.id]}</p>{/if}
  </li>
{/snippet}

<div class="lessons" data-testid="lessons" tabindex="-1" bind:this={root}>
  {#if !has && trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else if !has}<Waiting what={t.looking} rows={4} />
  {:else}
    <AsOf of={path} at={cameAt(path)} />
    {#if drafts.length}<section><h2>{t.draft}</h2><p class="soft">{t.draftWhy}</p><ul role="list">{#each drafts as l (l.id)}{@render one(l)}{/each}</ul></section>{/if}
    {#if holds.length}<section><h2>{t.holds}</h2><p class="soft">{t.why}</p><ul role="list">{#each holds as l (l.id)}{@render one(l)}{/each}</ul></section>{/if}
    {#if !drafts.length && !holds.length}<Empty title={t.none}>{t.noneWhy}</Empty>{/if}
  {/if}
</div>

<style>
  .lessons { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s5); max-width: 45rem; }
  .lessons:focus { outline: 0; } /* it only holds the place of the keyboard */
  ul { margin: var(--s2) 0 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); padding: var(--s4) 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  .soft { color: var(--soft); font-size: var(--small); }
  .soft button { padding: 12px 4px; margin-block: -12px; border: 0; background: none; color: inherit; font: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .wrong { font-weight: var(--w-strong); color: var(--red); }
</style>
