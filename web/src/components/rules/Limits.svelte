<!--
  Limits (docs/adr/0080): every number that steers the work, in groups, with who changed it and the way back. A change holds at once. Whoever lets one loose
  reads first what that means, in the same row. What is technical stands below, folded, and is only read there.

    all       as the daemon says them (GET /api/v1/rules/limits)
    project   the one that is looked at, '' for all
    at        the limit that a link leads to, if it was one
    may       this person may change them here
    busy      a change is on its way
    no        why the last one was not taken
    does(path, method, body, onloose)   gives the new state or null; onloose hears what it means to let one loose, and nothing was changed then
-->
<script>
  import { onDestroy, tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import { offers } from '../../lib/filter.svelte.js';
  import { here } from '../../lib/here.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  import { limitSays } from './called.js';
  let { all, project = '', at = '', may = false, busy = false, no = '', does } = $props();
  const t = w.rules, l = t.limit, id = $props.id();

  const areas = $derived(all.areas.map((area) => ({ area, limits: all.limits.filter((one) => one.area === area) })).filter((one) => one.limits.length));
  const only = $derived(areas.some((one) => one.area === here.asks.area) ? here.asks.area : '');
  offers(() => [{ id: 'area', label: l.area, every: l.every, options: areas.map((one) => ({ id: one.area, label: one.area, count: one.limits.length })) }]);

  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone; // a sprint ends by the clock of whoever says how long it is

  // What a hand has set and the daemon does not know yet. Several steps in a row are one change.
  let draft = $state({}), timer = null;
  let asks = $state.raw(null); // { id, means, to, back }: the one that is let loose and waits for a word
  const shown = (one) => draft[one.id] ?? one.is;
  onDestroy(() => clearTimeout(timer));
  const within = (one, n) => Math.min(one.most, Math.max(one.least, n));
  function step(one, up) {
    const is = Number(shown(one)) || one.least, by = is + (up ? 0 : -1) < 20 ? 1 : is + (up ? 0 : -1) < 100 ? 5 : is + (up ? 0 : -1) < 1000 ? 50 : 500;
    draft[one.id] = within(one, up ? Math.floor(is / by) * by + by : Math.ceil(is / by) * by - by);
    clearTimeout(timer);
    timer = setTimeout(() => sets(one), 500);
  }
  async function sets(one, known = false) {
    clearTimeout(timer);
    const value = Number(draft[one.id]);
    if (draft[one.id] === '' || !Number.isInteger(value) || value === one.is) { leave(one); return; }
    asks = null;
    let loose = false;
    const got = await does('/rules/limits', 'PUT', { limit: one.id, value, known, ...(one.id === 'sprint-hours' && { zone }) }, (means, to) => { loose = true; asks = { id: one.id, means, to, value }; });
    if (got || !loose) delete draft[one.id];
  }
  async function back(one, known = false) {
    clearTimeout(timer);
    delete draft[one.id];
    asks = null;
    await does('/rules/limits/back', 'POST', { limit: one.id, known }, (means, to) => { asks = { id: one.id, means, to, back: true }; });
    await tick(); // the button that was pressed is gone
    if (asks?.id === one.id) document.getElementById(`${id}-${one.id}-word`)?.querySelector('button')?.focus();
    else document.getElementById(`${id}-${one.id}`)?.focus({ preventScroll: true });
  }
  async function leave(one) {
    delete draft[one.id];
    if (asks?.id !== one.id) return;
    asks = null;
    await tick();
    document.getElementById(`${id}-${one.id}`)?.focus();
  }

  $effect(() => {
    const row = at ? document.querySelector(`[data-limit="${CSS.escape(at)}"]`) : null;
    row?.scrollIntoView({ block: 'center' });
    row?.querySelector('input, select')?.focus({ preventScroll: true });
  });

  // The numbers of the program itself are many, and most people never open them.
  let technical = $state.raw(null), open = $state(false), why = $state('');
  async function unfold(is) {
    open = is;
    if (!is || technical) return;
    try { technical = (await ask('/rules/limits/technical')).numbers; why = ''; } catch (e) { why = e.message; }
  }
  /** A table of the program is its numbers. Where the list has only the beginning of a long one, it says that there are several. */
  const inWords = (value) => (/… [0-9a-f]{8}$/.test(value) ? l.several : value.replace(/^[^"{]*\{(.*)\}$/, '$1'));
  const places = $derived([...new Set((technical ?? []).map((n) => n.where))].map((where) => ({ where, numbers: technical.filter((n) => n.where === where) })));
</script>

{#snippet who(one)}
  {#if project && one.all}{l.everywhere}
  {:else if one.set}<span><b>{one.set.by || l.somebody}</b>{one.set.at ? `, ${clockOf(one.set.at)}` : ''}</span>
  {:else if one.above}{l.above(one.above.by, one.above.at && clockOf(one.above.at))}
  {:else}{l.shipped}{/if}
{/snippet}

{#if no}<p class="bad" role="alert">{no}</p>{/if}
<div aria-busy={busy} data-testid="limits">
  {#each areas as { area, limits }, i (area)}
    {#if !only || only === area}
      <section aria-labelledby="{id}-area-{i}">
        <h2 id="{id}-area-{i}">{area}</h2>
        <ul>
          {#each limits as one (one.id)}
            {@const can = may && !(project && one.all)}{@const loose = asks?.id === one.id ? asks : null}
            <li class:asked={loose} class:current={at === one.id} data-limit={one.id}>
              <div class="name">{l.under(area, one.name)}{#if loose}<p class="loose" role="alert">{loose.means}</p>{/if}</div>
              <div class="value">
                {#if !can}<b>{limitSays(one, one.is)}</b>
                {:else if one.choices}
                  <select id="{id}-{one.id}" class:set={one.set} aria-label={one.name} value={String(shown(one))} onchange={(e) => { draft[one.id] = Number(e.currentTarget.value); sets(one); }}>
                    {#each one.choices as c (c.value)}<option value={String(c.value)}>{c.name}</option>{/each}
                  </select>
                {:else}
                  <button type="button" aria-label={l.less(one.name)} disabled={Number(shown(one)) <= one.least} onclick={() => step(one, false)}>−</button>
                  <input id="{id}-{one.id}" class="n" class:set={one.set} type="number" inputmode="numeric" min={one.least} max={one.most} step="1" aria-label={[one.name, one.unit].filter(Boolean).join(', ')} value={shown(one)}
                    oninput={(e) => { clearTimeout(timer); draft[one.id] = e.currentTarget.value; }} onchange={() => sets(one)} />
                  <button type="button" aria-label={l.more(one.name)} disabled={Number(shown(one)) >= one.most} onclick={() => step(one, true)}>+</button>
                  <span class="unit">{one.unit}</span>
                {/if}
              </div>
              {#if loose}
                <div class="word" id="{id}-{one.id}-word"><Button sun {busy} onclick={() => (loose.back ? back(one, true) : sets(one, true))}>{l.setTo(loose.to)}</Button><Button onclick={() => leave(one)}>{l.leave}</Button></div>
              {:else}
                <div class="by">{@render who(one)}</div>
                <div class="back">{#if can && one.set}<Button quiet sign="reply" {busy} onclick={() => back(one)}>{l.backTo(limitSays(one, Number(one.set.base), false))}</Button>{/if}</div>
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/each}
</div>

{#if !only}
  <div class="technical">
    <Fold title={l.technical} says={l.technicalSays(all.technical)} {open} level={2} onopen={unfold}>
      {#if why}<p class="bad" role="alert">{why}</p>{/if}
      {#each places as { where, numbers } (where)}
        <h3>{where}</h3>
        <dl>{#each numbers as n (n.name)}<div><dt title={n.name}>{n.what}</dt><dd>{inWords(n.value)}</dd></div>{/each}</dl>
      {/each}
    </Fold>
  </div>
{/if}

<style>
  p { margin: 0; }
  .bad { margin-block-end: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  h2 { margin: 0; padding: var(--s3) var(--s3) var(--s2); border-block-end: 1px solid var(--line); font-size: var(--text); }
  section:first-child h2 { padding-block-start: 0; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 11fr) minmax(0, 9fr) minmax(0, 6fr) minmax(0, 4fr); align-items: center; gap: 0 var(--s3); min-height: 46px; padding: 0 var(--s3); border-block-end: 1px solid var(--line); }
  @media (hover: hover) { li:hover { background: var(--tint); } }
  .current { background: var(--tint); }
  .asked, li.asked:hover { background: var(--warn-wash); padding-block: var(--s2); }
  .loose { color: var(--warn); font-size: var(--small); font-weight: var(--w-strong); }
  .value { display: flex; align-items: center; gap: 4px; min-width: 0; }
  .unit { margin-inline-start: 6px; color: var(--soft); font-size: var(--small); }
  button { flex: 0 0 auto; display: grid; place-items: center; width: 34px; height: 34px; padding: 0; border: 0; border-radius: 8px; background: var(--tint); color: inherit; font-weight: var(--w-strong); font-size: 1.1rem; cursor: pointer; }
  li:hover button { background: var(--ground); }
  button:disabled { color: var(--soft); opacity: .5; cursor: default; }
  .n, select { box-sizing: border-box; height: 34px; margin: 0; border: 1px solid var(--edge); border-radius: 8px; background: var(--ground); color: var(--ink); font: inherit; font-size: 1rem; font-weight: var(--w-strong); }
  .n { width: 3.9rem; padding: 0; text-align: center; appearance: textfield; }
  .n::-webkit-inner-spin-button, .n::-webkit-outer-spin-button { margin: 0; appearance: none; }
  select { min-width: 0; max-width: 100%; padding: 0 var(--s2); text-overflow: ellipsis; cursor: pointer; }
  .n.set, select.set { border-color: var(--warn); }
  .by { color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .by b { color: var(--ink); }
  .back { font-size: var(--small); }
  .back :global(.button) { min-height: 40px; }
  .word { grid-column: 3 / -1; display: flex; flex-wrap: wrap; gap: var(--s2); }
  .technical { margin-block-start: var(--s4); }
  h3 { margin: var(--s3) 0 var(--s1); font-size: var(--small); }
  dl { margin: 0; }
  dl div { display: grid; grid-template-columns: minmax(0, 20fr) minmax(0, 10fr); gap: var(--s3); padding: var(--s1) 0; border-block-end: 1px solid var(--line); font-size: var(--small); }
  dt, dd { overflow-wrap: anywhere; }
  dd { margin: 0; color: var(--soft); font-variant-numeric: tabular-nums; }
  @media (pointer: coarse), (max-width: 719px) {
    button { width: var(--size-tap); height: var(--size-tap); }
    .n, select { height: var(--size-tap); }
    .back :global(.button) { min-height: var(--size-tap); }
  }
  @media (max-width: 719px) {
    h2 { padding-inline: 0; }
    li { grid-template-columns: minmax(0, 1fr) auto; gap: var(--s1) var(--s2); padding: var(--s2) 0; }
    .asked { padding-inline: var(--s2); }
    .name, .value, .word { grid-column: 1 / -1; }
  }
</style>
