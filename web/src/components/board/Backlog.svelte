<!--
  Backlog: every ticket of a project in the order in which they come (docs/adr/0067): in this sprint, in the next one, after that, without points, done;
  or the same tickets by their epic, or by kind. What of them stands here is chosen in the filter at the top.
  Of each part a few rows are drawn, and more when somebody asks for them.

    repo, of   whose tickets: lib/ticket.svelte.js
    table      as GET /api/v1/kanban has it
    onopen     (number, title)
-->
<script>
  import { tick } from 'svelte';
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  import Menu from '../../parts/Menu.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { SHOWN, WHEN, chosen, partOf, under, wayOf } from '../../lib/backlog.js';
  import { intoEpic, shown } from '../../lib/board.svelte.js';
  import { offers } from '../../lib/filter.svelte.js';
  import { here, sift } from '../../lib/here.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { to as addressOf } from '../../lib/ticket.svelte.js';
  import { canOpen } from '../../lib/work.svelte.js';
  import { w as words } from '../../words/index.js';
  import EpicSheet from './EpicSheet.svelte';
  import TicketRow from './TicketRow.svelte';
  import WholeBar from './WholeBar.svelte';

  let { repo, of, table, onopen = () => {} } = $props();
  const w = words.board, KINDS = Object.keys(words.parts.kinds).filter((k) => k !== 'epic'), FEW = 12, MORE = 50;

  // ─── what is chosen ──────────────────────────────────────────────
  const by = $derived(w.orders[here.asks.by] ? here.asks.by : 'order'), show = $derived(SHOWN.includes(here.asks.show) ? here.asks.show : 'open');
  const kind = $derived(KINDS.includes(here.asks.kind) ? here.asks.kind : ''), q = $derived(here.asks.q);
  const inOne = $derived(here.asks.in), label = $derived(here.asks.label), who = $derived(here.asks.who); // the epic, a label and an account at the Git server
  const whole = $derived(table.backlog), sprint = $derived(!!table.sprint), until = $derived(table.sprint?.until ?? table.next);

  const counted = (names) => [...names.reduce((all, name) => all.set(name, (all.get(name) ?? 0) + 1), new Map())].sort(([a], [b]) => a.localeCompare(b)).map(([id, count]) => ({ id, label: id, count }));
  const labels = $derived(counted(table.cards.flatMap((c) => (c.labels ?? []).map((l) => l.name)))), people = $derived(counted(table.cards.flatMap((c) => c.assignees ?? [])));
  offers(() => [
    { id: 'show', label: w.shows, usual: 'open', value: show, options: SHOWN.map((id) => ({ id, label: w.show[id] })) },
    { id: 'kind', label: w.kind, every: w.everyKind, value: kind, options: KINDS.filter((k) => whole.kinds[k]).map((k) => ({ id: k, label: words.parts.kinds[k], count: whole.kinds[k].open })) },
    ...(table.epics.length ? [{ id: 'in', label: w.epicOf, every: w.everyEpic, ofProject: true, options: [...table.epics.map((e) => ({ id: String(e.number), label: e.name })), { id: '0', label: w.noEpic }] }] : []),
    ...(labels.length ? [{ id: 'label', label: w.label, every: w.everyLabel, ofProject: true, options: labels }] : []),
    ...(people.length ? [{ id: 'who', label: w.assigned, every: w.anybody, ofProject: true, options: people }] : []),
    { id: 'by', label: w.order, order: true, usual: 'order', value: by, options: Object.entries(w.orders).map(([id, label]) => ({ id, label })), onchange: (id) => sift({ by: id === 'order' ? '' : id, epic: '' }) },
    { id: 'q', label: w.search(whole.tickets), word: true },
  ]);

  // ─── what of it stands here ──────────────────────────────────────
  const cards = $derived(shown(repo, table).cards), names = $derived(new Map(table.epics.map((e) => [e.number, e.name]))), epicOf = (n) => names.get(n) ?? '';
  const fits = $derived(chosen(cards, { q, show, kind, epic: inOne, label, who }, epicOf)), heads = $derived(under(fits, by));
  const sifted = $derived(!!(q || kind || inOne || label || who)), asIs = $derived(!sifted && ['open', 'all'].includes(show)); // then a part is whole, and its numbers are the daemon's
  const parts = $derived.by(() => {
    if (by === 'order') return WHEN.filter((id) => heads.has(id)).map((id) => { const p = partOf(whole, id); return { id, title: w.when_(id, until), cards: heads.get(id), says: asIs ? w.many(p.tickets, id === 'unsized' ? 0 : p.points) : w.found(heads.get(id).length) }; });
    if (by === 'kind') return KINDS.filter((k) => heads.has(k)).map((k) => ({ id: k, kind: k, title: words.parts.kinds[k], cards: heads.get(k), says: asIs ? w.openOf(whole.kinds[k].open, whole.kinds[k].all) : w.found(heads.get(k).length) }));
    const epics = table.epics.filter((e) => heads.has(e.number) || (!sifted && ((show === 'open' && !e.done && !e.closed) || show === 'all')));
    return [...epics, ...(heads.has(0) ? [{ number: 0, name: w.noEpic, ...table.no_epic }] : [])].map((e) => ({ id: e.number, epic: e, title: e.name, cards: heads.get(e.number) ?? [], says: asIs ? '' : w.found(heads.get(e.number)?.length ?? 0) }));
  });
  const opened = $derived(here.asks.epic === '' ? parts[0]?.id : Number(here.asks.epic)); // one epic at a time, at first the one that comes next
  let many = $state({}); // by what is chosen and by part: so many of its rows
  const key = (id) => [by, show, kind, inOne, label, who, q, id].join(' '), rows = (id) => many[key(id)] ?? FEW;
  async function more(e, id, n) {
    const list = e.currentTarget.previousElementSibling;
    many[key(id)] = n + MORE;
    await tick();
    list.children[n]?.querySelector('a').focus(); // the keyboard goes on where it was
  }
  // With the tap stands what fills a screen. The parts below it follow after each picture one, so that the page stays free for a finger.
  let below = $state(0);
  const stand = $derived.by(() => {
    let n = 0, i = 0;
    while (i < parts.length && n < FEW) n += Math.min(parts[i++].cards.length, FEW);
    return i + below;
  });
  $effect(() => {
    if (by === 'epic' || stand >= parts.length) return;
    let after = 0;
    const next = requestAnimationFrame(() => { after = setTimeout(() => (below += 1)); });
    return () => { cancelAnimationFrame(next); clearTimeout(after); };
  });
  const elsewhere = $derived(fits.length || show === 'all' ? 0 : chosen(cards, { q, show: 'all', kind, epic: inOne, label, who }, epicOf).length);

  // ─── into another epic ───────────────────────────────────────────
  const orders = $derived(mayIn(of.project, 'work.order'));
  let held = $state(0), over = $state(-1), menu = $state(null), refused = $state(null), writes = $state(null);
  const card = (number) => cards.find((c) => c.number === number);
  async function belongs(number, epic) {
    const it = card(number);
    if (!it || (it.epic ?? 0) === epic) return;
    refused = null;
    try {
      await intoEpic(repo, number, epic);
      flash(w.inEpic(it.title, number, epicOf(epic)));
    } catch (e) { refused = { title: w.notMoved(it.title), why: e.message }; }
  }
  function takes(e, number) {
    setTimeout(() => (held = number)); // a browser ends a drag at once when the page changes while it begins
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', `#${number}`);
  }
  function drops(e, epic) { e.preventDefault(); const number = held; held = 0; over = -1; belongs(number, epic); }
  function menuOf(e, c) {
    const open = table.epics.filter((one) => !one.closed && one.number !== c.epic);
    e.preventDefault();
    const box = e.currentTarget.getBoundingClientRect();
    menu = {
      card: c, at: e.clientX ? { x: e.clientX, y: e.clientY } : { x: box.left + 12, y: box.top + 12 },
      items: [{ label: w.open, onpick: () => onopen(c.number, c.title) }, ...(open.length || c.epic ? [null] : []), ...open.map((one) => ({ label: w.into(one.name), onpick: () => belongs(c.number, one.number) })), ...(c.epic ? [{ label: w.out, onpick: () => belongs(c.number, 0) }] : [])],
    };
  }
  const waysOf = (e) => { const is = wayOf(e); return w.doneOf(is.done, is.all, is.unit); };
</script>

{#snippet list(part)}
  {@const n = rows(part.id)}
  <ul role="list">
    {#each part.cards.slice(0, n) as c (c.number)}
      <TicketRow
        card={c} href={addressOf({ ...of, number: c.number })} epic={by === 'epic' ? undefined : epicOf(c.epic)} when={by !== 'order'} {sprint} {onopen}
        draggable={orders && by === 'epic'} ondragstart={(e) => takes(e, c.number)} ondragend={() => { held = 0; over = -1; }} oncontextmenu={orders ? (e) => menuOf(e, c) : undefined}
      />
    {/each}
  </ul>
  {#if part.cards.length > n}<Button onclick={(e) => more(e, part.id, n)}>{w.moreOf(Math.min(MORE, part.cards.length - n), part.cards.length)}</Button>{/if}
{/snippet}

<div class="backlog" data-testid="backlog">
  <div class="whole-of"><WholeBar {whole} {sprint} />{#if orders && by === 'epic'}<Button sign="plus" onclick={() => (writes = {})}>{w.newEpic}</Button>{/if}</div>
  {#if refused}<Trouble title={refused.title} why={refused.why} />{/if}
  <p class="heard" role="status">{sifted ? w.found(fits.length) : ''}</p>

  {#if by === 'epic' && parts.length}
    <div class="epics">
      {#each parts as part (part.id)}
        {@const e = part.epic}{@const open = opened === e.number}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <section
          class="epic" class:over={over === e.number} aria-label={e.name} data-epic={e.number}
          ondragover={(d) => { if (!held) return; d.preventDefault(); d.dataTransfer.dropEffect = 'move'; over = e.number; }}
          ondragleave={(d) => { if (over === e.number && !d.currentTarget.contains(d.relatedTarget)) over = -1; }}
          ondrop={(d) => drops(d, e.number)}
        >
          <h2><button type="button" aria-expanded={open} onclick={() => sift({ epic: open ? '-1' : String(e.number) })}>
            {#if e.number}<KindSign kind="epic" />{:else}<span></span>{/if}
            <span class="name"><b>{e.name}</b><small>{[w.tickets(e.tickets), e.closed ? w.isClosed : '', part.says].filter(Boolean).join(', ')}</small></span>
            <span class="way"><WholeBar whole={e} small /></span>
            <span class="of">{waysOf(e)}</span>
            <span class="kinds">{#each KINDS.filter((k) => e.kinds[k]?.open) as k (k)}<span><KindSign kind={k} /> {w.say(e.kinds[k].open)}</span>{/each}</span>
            <span class="turn" class:open><Icon name="down" size={20} /></span>
          </button></h2>
          {#if open}
            <div class="in">
              {#if e.number}<div class="about">{#if e.text}<p>{e.text}</p>{/if}{#if orders}<Button quiet onclick={() => (writes = e)}>{w.changeEpic}</Button>{/if}{#if canOpen(e.url)}<Button quiet href={e.url} target="_blank" rel="noopener noreferrer">{w.atServer(table.server)}</Button>{/if}</div>{/if}
              {#if part.cards.length}{@render list(part)}{:else}<p class="none">{e.tickets ? w.noneOpenEpic : held ? w.dropInto : w.empty}</p>{/if}
            </div>
          {/if}
        </section>
      {/each}
    </div>
  {:else if by !== 'epic'}
    {#each parts.slice(0, stand) as part (part.id)}
      <section aria-labelledby="part-{part.id}" data-part={part.id}>
        <h2 class="head" id="part-{part.id}">{#if part.kind}<KindSign kind={part.kind} />{/if}<span>{part.title}</span> <small>{part.says}</small></h2>
        {@render list(part)}
      </section>
    {/each}
  {/if}

  {#if !fits.length && !(by === 'epic' && parts.length)}
    {#if show === 'open' && asIs}<Empty title={w.noneOpen}>{w.noneOpenWhy}{#snippet action()}<Button onclick={() => sift({ show: 'all' })}>{w.lookAll}</Button>{/snippet}</Empty>
    {:else if elsewhere}<Empty title={w.noneFits}>{w.fitsElsewhere(elsewhere)}{#snippet action()}<Button onclick={() => sift({ show: 'all' })}>{w.lookAll}</Button>{/snippet}</Empty>
    {:else}<Empty title={w.noneFits}>{w.noneFitsWhy}</Empty>{/if}
  {/if}
</div>
{#if menu}<Menu label={w.moves(menu.card.title)} items={menu.items} at={menu.at} onclose={() => (menu = null)} />{/if}
{#if writes}<EpicSheet {repo} epic={writes.number ? writes : null} onclose={(number) => { writes = null; if (number) sift({ epic: String(number) }); }} />{/if}

<style>
  .backlog { container: backlog / inline-size; display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  .whole-of { display: flex; align-items: center; gap: var(--s4); }
  .whole-of > :global(:first-child) { flex: 1; min-width: 0; }
  .whole-of > :global(.button) { flex: none; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--s3); padding: var(--s1) var(--s3); font-size: var(--name); font-weight: var(--w-strong); line-height: 1.4; }
  .head > :global(.kind) { align-self: center; }
  small { color: var(--soft); font-size: var(--small); font-weight: var(--w-text); font-variant-numeric: tabular-nums; }
  ul { margin: 0; padding: 0; list-style: none; }
  section > :global(.button), .in > :global(.button) { margin-top: var(--s3); }
  .epic { border-bottom: 1px solid var(--line); }
  .over { box-shadow: inset 0 0 0 var(--size-stroke) var(--ink); border-radius: var(--round-s); }
  h2 button { display: grid; grid-template-columns: 1.75rem minmax(0, 1fr) minmax(0, 1fr) 9rem minmax(0, 15rem) 1.25rem; align-items: center; gap: 0 var(--s3); width: 100%; min-height: 60px; padding: var(--s2) var(--s3); border: 0; background: none; color: inherit; font-size: var(--text); font-weight: var(--w-text); line-height: 1.35; text-align: start; cursor: pointer; }
  @media (hover: hover) { h2 button:hover { background: var(--tint); } }
  h2 button:focus-visible { outline-offset: -3px; }
  .name { min-width: 0; display: grid; overflow-wrap: anywhere; }
  .way { max-width: 20rem; }
  .way :global(.bar) { height: 12px; }
  .of { font-weight: var(--w-strong); font-variant-numeric: tabular-nums; text-align: end; }
  .kinds { display: flex; flex-wrap: wrap; gap: 0 var(--s3); color: var(--soft); font-size: var(--small); font-variant-numeric: tabular-nums; }
  .kinds > span { display: inline-flex; align-items: center; gap: 3px; }
  .turn { display: grid; transition: transform var(--quick); }
  .turn.open { transform: rotate(180deg); }
  .in { margin-inline-start: var(--s4); padding: 0 0 var(--s4) var(--s3); border-inline-start: 3px solid color-mix(in srgb, var(--sun) 28%, var(--ground)); }
  .about { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); padding-inline: var(--s3); }
  .about p { flex: 0 1 auto; max-width: 64ch; color: var(--soft); overflow-wrap: anywhere; white-space: pre-line; }
  .none { padding: var(--s2) var(--s3); color: var(--soft); }
  @container backlog (max-width: 719px) {
    .head { padding-inline: 0; }
    h2 button { grid-template-columns: 1.5rem minmax(0, 1fr) max-content 1.25rem; gap: var(--s1) var(--s2); padding-inline: 0; }
    .way { grid-area: 2 / 2 / auto / -1; max-width: none; }
    .way :global(.bar) { height: 8px; }
    .kinds { display: none; }
    .in { margin-inline-start: 0; }
    .about { padding-inline: 0; }
  }
</style>
