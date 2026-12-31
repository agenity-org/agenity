<!--
  BringLook: what was found in the notes, before anything of it counts: what was worked on last and what would come first, at most five
  questions, then all of it in groups, what is held back and what stays out. Each group says where it goes, and shows all that goes there:
  nothing is ticked that nobody has seen.

  Props:
    id, arrival           the draft, as the daemon says it
    name                  of the project
    onsay(body)           what the person says to a thing, a question or a line that is held back; a promise
    level                 of its heading
-->
<script>
  import BringHeld from './BringHeld.svelte';
  import BringThing from './BringThing.svelte';
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { GROUPS, fileOf, shown, stands } from '../../lib/bring.js';
  import { w } from '../../words/index.js';
  import { tick } from 'svelte';

  let { id, arrival, name, onsay, level = 2 } = $props();
  const b = w.bring;
  const FEW = 6, FILES = 12;

  const later = $derived(!!arrival.begun); // newer notes for one that has moved in
  const by = $derived(new Map(arrival.things.map((t) => [t.id, t])));
  const first = $derived((arrival.first || []).map((one) => by.get(one)).filter(Boolean));
  const last = $derived(arrival.things.filter((t) => t.kind === 'stood' && t.take));
  const things = $derived(shown(arrival)), known = $derived(arrival.things.filter((t) => (!later || t.new) && stands(t)));
  const groups = $derived(GROUPS.map((kind) => ({ kind, all: things.filter((t) => t.kind === kind), there: known.filter((t) => t.kind === kind).length })).filter((g) => g.all.length || g.there));
  let whole = $state({}); // the groups that show all they have, of those where nothing happens
  const folds = (g) => !whole[g.kind] && (g.kind === 'done' || g.kind === 'order') && !g.all.slice(FEW).some((t) => t.take);
  // One that could name somebody says itself that it stays inside, when the others of its group go into the repository.
  const ways = (g) => { const all = new Set(g.all.map((t) => t.way).filter(Boolean)); if (all.size > 1) all.delete('inside'); return g.kind === 'done' ? [] : [...all]; };

  // What a person takes out in a long list stays where it is: a list that jumps under the hand is no list.
  const asks = $derived(arrival.asks || []);
  let askError = $state('');
  async function answers(q, says) {
    askError = '';
    try { await onsay({ ask: q.id, says }); } catch (e) { askError = b.notChanged(e?.message || String(e)); }
  }
  const says = (q) => q.answer || (q.kind === 'against' ? 'a' : 'done');

  const left = $derived(arrival.left || []);
  const lies = $derived([...new Set(arrival.files.map((f) => f.lies).filter(Boolean))]); // files that are the same in the repository

  let place = $state(null), file = $state(null), fileError = $state(''), at = $state();
  async function open(one) {
    place = one; file = null; fileError = '';
    try {
      file = await fileOf(id, arrival.files.findIndex((f) => f.name === one.file));
      await tick();
      at?.scrollIntoView({ block: 'center' });
    } catch (e) { fileError = e?.message || String(e); }
  }
  const outOf = (one) => arrival.files.find((f) => f.name === one.file)?.out || [];
</script>

<svelte:element this={`h${level}`} class="big">{later ? b.knowNew : b.know(name)}</svelte:element>
{#if later && !things.length}<p class="soft">{b.nothingNew}</p>
{:else if !arrival.things.length}<p class="soft">{b.nothing}</p>{/if}

{#if last.length || first.length}
  <div class="sum" data-testid="bring-sum">
    {#if last.length}<svelte:element this={`h${level + 1}`} class="part">{b.lastOn}</svelte:element>{#each last as t (t.id)}<p dir="auto">{t.text}</p>{/each}{/if}
    {#if first.length}<svelte:element this={`h${level + 1}`} class="part">{b.first}</svelte:element><ol>{#each first as t (t.id)}<li dir="auto">{t.text.split('\n')[0]}</li>{/each}</ol><p class="soft">{b.firstWhy}</p>{/if}
  </div>
{/if}

{#if asks.length}
  <section class="asks" aria-labelledby="bring-asks">
    <svelte:element this={`h${level + 1}`} class="part" id="bring-asks">{b.asks(asks.length)}</svelte:element>
    <p class="soft">{b.asksWhy}</p>
    {#each asks as q (q.id)}
      {@const A = by.get(q.a)}{@const B = by.get(q.b)}
      <fieldset data-testid="bring-ask">
        <legend dir="auto">{q.kind === 'against' ? b.against : b.isIt(A?.text)}</legend>
        {#if q.kind !== 'against'}<p class="soft">{q.ticket ? b.doneThere(q.ticket) : B ? b.doneNote(B.text) : ''}</p>{/if}
        {#each q.kind === 'against' ? [['a', A], ['b', B], ['both']] : [['done'], ['open']] as [value, t] (value)}
          <label><input type="radio" name={q.id} {value} checked={says(q) === value} onchange={() => answers(q, value)} />
            <span dir="auto">{t ? t.text : { both: b.both, done: b.isDone, open: b.isOpen }[value]}{#if t?.in?.[0]}<small>{b.source(t.in[0].file, t.in[0].from, t.in[0].to)}</small>{/if}</span></label>
        {/each}
      </fieldset>
    {/each}
    {#if askError}<p class="bad" role="alert">{askError}</p>{/if}
  </section>
{/if}

{#each groups as g (g.kind)}
  {@const taken = g.all.filter((t) => t.take).length}
  <section aria-labelledby="bring-{g.kind}" data-testid="bring-group" data-kind={g.kind}>
    <svelte:element this={`h${level + 1}`} class="part" id="bring-{g.kind}">{b.groups[g.kind][0]} {#if g.all.length}<span class="count">{b.counts(taken, g.all.length)}</span>{/if}</svelte:element>
    <p class="soft">{[...ways(g).map((way) => b.goes(way, arrival.public)), b.groups[g.kind][1]].filter(Boolean).join(' ')}</p>
    <ul class:none={!g.all.length}>
      {#each folds(g) ? g.all.slice(0, FEW) : g.all as t (t.id)}
        <BringThing thing={t} than={by.get(t.than)?.text} onsay={(change) => { if (!folds(g)) whole[g.kind] = true; return onsay({ thing: t.id, ...change }); }} onopen={open} />
      {/each}
    </ul>
    {#if g.there}<p class="soft there">{b.thereAlready(g.there, g.all.length > 0)}</p>{/if}
    {#if folds(g) && g.all.length > FEW}<Button quiet onclick={() => (whole[g.kind] = true)}>{b.more(g.all.length - FEW)}</Button>{/if}
  </section>
{/each}

{#if lies.length}
  <section aria-labelledby="bring-lies" data-testid="bring-lies">
    <svelte:element this={`h${level + 1}`} class="part" id="bring-lies">{b.lies(lies.length)}</svelte:element>
    <p class="soft">{b.liesWhy}</p>
    <ul class="plain">{#each whole.lies ? lies : lies.slice(0, FILES) as at (at)}<li>{at}</li>{/each}</ul>
    {#if !whole.lies && lies.length > FILES}<Button quiet onclick={() => (whole.lies = true)}>{b.more(lies.length - FILES)}</Button>{/if}
  </section>
{/if}

<BringHeld {id} files={arrival.files} onlet={(file, { from, to }) => onsay({ let: { file, line: from, to } })} level={level + 1} />

{#if left.length || arrival.loose?.length}
  <section aria-labelledby="bring-left" data-testid="bring-left">
    <svelte:element this={`h${level + 1}`} class="part" id="bring-left">{b.left}</svelte:element>
    <ul class="plain">
      {#each whole.left ? left : left.slice(0, FILES) as l, i (i)}<li>{l.name}: {b.leftFile[l.why] || l.why}</li>{/each}
    </ul>
    {#if !whole.left && left.length > FILES}<Button quiet onclick={() => (whole.left = true)}>{b.more(left.length - FILES)}</Button>{/if}
    {#if arrival.loose?.length}
      <p class="soft">{b.loose(arrival.loose.length)}</p>
      <p class="places">{#each arrival.loose.slice(0, 20) as one (one.file + one.from)}<Button quiet onclick={() => open(one)}>{b.source(one.file, one.from, one.to)}</Button> {/each}{#if arrival.loose.length > 20}…{/if}</p>
    {/if}
  </section>
{/if}

{#if place}
  <Sheet title={place.file} onclose={() => (place = null)}>
    {#if fileError}<Trouble title={b.failed} why={fileError} onagain={() => open(place)} />
    {:else if !file}<Waiting what={place.file} />
    {:else}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="file" role="region" aria-label={place.file} tabindex="0">
        {#each file.text.split('\n') as text, i (i)}{@const is = i + 1 >= place.from && i + 1 <= place.to}
          {#if i + 1 === place.from}<div class="line is" bind:this={at}><i>{i + 1}</i><mark dir="auto">{text || ' '}</mark></div>
          {:else}<div class="line" class:is><i>{i + 1}</i>{#if outOf(place).includes(i + 1)}<em>{b.fileOut}</em>{:else if is}<mark dir="auto">{text || ' '}</mark>{:else}<span dir="auto">{text || ' '}</span>{/if}</div>{/if}
        {/each}
      </div>
    {/if}
  </Sheet>
{/if}

<style>
  .big { font-size: 1.375rem; overflow-wrap: anywhere; }
  section { margin-top: var(--s5); }
  .part { font-size: 1.0625rem; }
  .count { margin-inline-start: var(--s1); color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .soft, small { color: var(--soft); }
  small { display: block; font-size: var(--small); overflow-wrap: anywhere; }
  ul { margin: var(--s2) 0 0; padding: 0; list-style: none; border-bottom: 1px solid var(--line); }
  .none { display: none; }
  .there { margin-top: var(--s2); font-size: var(--small); }
  .plain { border: 0; }
  .plain li { padding: var(--s1) 0; overflow-wrap: anywhere; }
  .sum { margin-top: var(--s4); padding: var(--s4); border-inline-start: 6px solid var(--ink); background: var(--tint); overflow-wrap: anywhere; }
  .sum .part + p, .sum ol { margin-top: var(--s1); }
  .sum .part:not(:first-child) { margin-top: var(--s4); }
  .sum ol { padding-inline-start: 1.5rem; }
  .sum li { padding: 2px 0; }
  .sum .soft { margin-top: var(--s2); font-size: var(--small); }
  fieldset { min-width: 0; margin: var(--s3) 0 0; padding: var(--s4); border: var(--size-stroke) solid var(--edge); }
  legend { float: inline-start; width: 100%; padding: 0; font-weight: var(--w-strong); overflow-wrap: anywhere; }
  legend + * { clear: both; }
  fieldset label { display: flex; align-items: flex-start; gap: var(--s3); min-height: var(--size-tap); padding-top: var(--s2); cursor: pointer; }
  fieldset input { flex: 0 0 auto; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--ink); }
  fieldset span { min-width: 0; overflow-wrap: anywhere; }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  .places { display: flex; flex-wrap: wrap; gap: 0 var(--s3); font-size: var(--small); }
  .places :global(.button) { font-size: inherit; text-align: start; overflow-wrap: anywhere; }
  .file { overflow-wrap: anywhere; font-size: var(--small); line-height: 1.6; }
  .line { display: grid; grid-template-columns: 3rem minmax(0, 1fr); gap: var(--s2); white-space: pre-wrap; }
  .line i { color: var(--soft); font-style: normal; text-align: end; user-select: none; }
  .line em { color: var(--soft); }
  mark { background: var(--sun-wash); color: var(--ink); font-weight: var(--w-strong); }
</style>
