<!--
  SecondReader: what the step of that name says at a ticket (docs/adr/0085): whether somebody reads it who has not worked at it and why, who does it now, and what
  they have said. A person who may order work says here whether it is needed for this one, and can be the one who reads.

    sheet      see Way; sheet.second_reader is { now, word, why }
    may        this person may say something here
    onchange   something was said: look again
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { canOpen } from '../../lib/work.svelte.js';
  import w from '../../words/board.js';

  let { sheet, may = false, onchange = () => {} } = $props();
  const t = w.second, of = $derived(sheet.second_reader), now = $derived(of.now), word = $derived(of.word);
  const open = $derived(now && ['waits', 'reads'].includes(now.state)), ends = $derived(sheet.card.column !== 'proven');
  const pull = $derived(now && sheet.pulls.find((p) => p.commit === now.commit && canOpen(p.url)));

  let busy = $state(''), no = $state(''), says = $state(false), wrong = $state('');
  async function does(what, path, body) {
    busy = what; no = '';
    try { await ask(path, 'POST', { repo: sheet.repo, number: sheet.card.number, ...body }); says = false; wrong = ''; } catch (why) { no = why.message; }
    await onchange();
    busy = '';
  }
  const need = (is) => does(`need ${is}`, '/kanban/second-reader', { need: is });
  const read = (passed) => does(`read ${passed}`, '/kanban/read', { branch: now.branch, commit: now.commit, passed, ...(passed ? {} : { points: wrong.split('\n').map((l) => ({ what: l.trim() })).filter((p) => p.what) }) });
</script>

{#if word}<p>{word.yes ? t.wanted(word.by) : t.unwanted(word.by)}</p>{/if}
{#if now?.state === 'passed'}<p>{t.passed(calledOf(now.who), now.at)}</p><p class="soft">{t.commit(now.commit)}</p>
{:else if now?.state === 'returned'}
  <p>{t.returned(calledOf(now.who), now.at)}</p>
  <ul>{#each now.points ?? [] as p, i (i)}<li>{#if p.file}<code>{p.file}{p.line ? `:${p.line}` : ''}</code>{' '}{/if}{p.what}</li>{/each}</ul>
  <p class="soft">{t.again}</p>
{:else if now}<p>{now.person ? t.yours : now.state === 'reads' ? t.reads(calledOf(now.by)) : t.waits}</p>{#if !word?.yes}<p class="soft">{t.because(now.why)}</p>{/if}
{:else if of.why}<p>{t.soon}</p>{#if !word}<p class="soft">{t.because(of.why)}</p>{/if}
{:else if !word}<p>{t.spared}</p><p class="soft">{t.later}</p>{/if}

{#if no}<p class="bad" role="alert">{no}</p>{/if}
{#if may && ends}
  {#if says}
    <form onsubmit={(e) => { e.preventDefault(); if (wrong.trim()) read(false); }}>
      <Field label={t.wrong} why={t.wrongWhy}><textarea bind:value={wrong} rows="3" maxlength="2000" {@attach (e) => e.focus()}></textarea></Field>
      <div><Button sun type="submit" busy={busy === 'read false'} disabled={!wrong.trim()}>{t.giveBack}</Button><Button onclick={() => { says = false; }}>{w.cancel}</Button></div>
    </form>
  {:else}
    <div>
      {#if open}
        {#if pull}<Button href={pull.url} target="_blank" rel="noopener noreferrer">{t.change}</Button>{/if}
        <Button sun={now.person} busy={busy === 'read true'} disabled={!!busy} onclick={() => read(true)}>{t.fine}</Button>
        <Button disabled={!!busy} onclick={() => { says = true; no = ''; }}>{t.giveBack}</Button>
      {/if}
      {#if word}<Button quiet busy={busy === 'need null'} disabled={!!busy} onclick={() => need(null)}>{t.asRules}</Button>
      {:else if open || (of.why && !now)}<Button quiet busy={busy === 'need false'} disabled={!!busy} onclick={() => need(false)}>{t.noNeed}</Button>
      {:else if !now}<Button busy={busy === 'need true'} disabled={!!busy} onclick={() => need(true)}>{t.need}</Button>{/if}
    </div>
  {/if}
{/if}

<style>
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  ul { display: grid; gap: var(--s1); margin: 0; padding-inline-start: 1.2em; }
  code { font-family: var(--code); font-size: var(--small); overflow-wrap: anywhere; }
  div { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s1); }
  form { width: 100%; }
</style>
