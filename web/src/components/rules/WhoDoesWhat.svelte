<!--
  WhoDoesWhat: a row for each kind of work, a column for the person and for each role, in a project for each of its agents. A cell says with a letter
  which part that one has; the words of the letters stand beside them. Exactly one in a row has the last word: who takes it from somebody gives it to
  somebody else. The arrow keys go through the cells, Enter opens one, and there the letter itself finds the part.

    table     as the daemon says it: { columns, rows }
    project   '' for all of them
    may       this person may change it
    busy      a change is on its way
    ongive(work, who, part, last)
    onback(work, who)   as it was before somebody changed it here
    no, does(path, method, body)   see Rules: for what is read a second time
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Menu from '../../parts/Menu.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { projectName } from '../../lib/project.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { w } from '../../words/index.js';
  import { calledIn, PERSON } from './called.js';
  import Twice from './Twice.svelte';
  let { table, project = '', may = false, busy = false, no = '', ongive, onback, does } = $props();
  const t = w.rules, LEGEND = ['R', 'A', 'C', 'I'], CHOICES = ['R', 'A', 'AR', 'C', 'I', ''];
  const last = (part) => part.includes('A'), partOf = (row, id) => row.cells[id]?.part ?? '';

  // One stop of the Tab key for the whole table. Left of the first cell stands the head of its row, where that can be opened.
  let at = $state([0, 0]), grid = $state();
  const r = $derived(Math.min(at[0], table.rows.length - 1)), c = $derived(Math.min(at[1], table.columns.length - 1));
  function onkeydown(e) {
    const end = table.columns.length - 1, next = { ArrowUp: [r - 1, c], ArrowDown: [r + 1, c], ArrowLeft: [r, c - 1], ArrowRight: [r, c + 1], Home: [e.ctrlKey ? 0 : r, 0], End: [e.ctrlKey ? table.rows.length - 1 : r, end] }[e.key];
    if (!next) return;
    e.preventDefault();
    grid.querySelector(`[data-at="${next.join('-')}"]`)?.focus();
  }

  let open = $state.raw(null), gives = $state.raw(null); // the cell with its menu, and the one that gives the last word away
  function show(e, row, column) { const b = e.currentTarget.getBoundingClientRect(); open = { row: row.id, column: column.id, at: { x: b.left, y: b.bottom + 4 } }; }
  const rowOf = (is) => table.rows.find((x) => x.id === is?.row), columnOf = (is) => table.columns.find((x) => x.id === is?.column);
  const items = $derived.by(() => {
    const row = rowOf(open), column = columnOf(open);
    if (!row || !column) return null;
    const is = partOf(row, column.id), set = row.cells[column.id]?.set;
    return [
      { label: t.ofCell(row.name, calledIn(column)), disabled: true }, null,
      ...CHOICES.map((part) => {
        const stays = row.persons && last(part) !== (column.id === PERSON); // there the last word is the person's
        return { label: t.parts[part], face: part || '·', checked: part === is, disabled: stays, more: stays && last(part) ? t.yours : '', onpick: () => pick(row, column, part) };
      }),
      ...(set ? [null, { label: t.back, more: t.parts[row.cells[column.id].base], icon: 'reply', onpick: () => onback(row.id, column.id) }] : []),
    ];
  });
  function pick(row, column, part) {
    const is = partOf(row, column.id);
    if (part === is) return;
    if (last(is) && !last(part)) gives = { row: row.id, column: column.id, part };
    else ongive(row.id, column.id, part);
  }
  function to(who) { const { row, column, part } = gives; gives = null; ongive(row, column, part, who); }
</script>

{#snippet tile(part)}<i class="tile">{#if part === '·' || !part}<b>·</b>{:else}{#each [...part] as p (p)}<b class={p}>{p}</b>{/each}{/if}</i>{/snippet}
{#snippet face(part)}<span aria-hidden="true">{@render tile(part)}</span>{/snippet}
{#snippet legend()}<dl>{#each LEGEND as p (p)}<div><dt>{@render tile(p)}</dt><dd>{t.parts[p]}</dd></div>{/each}</dl>{/snippet}

{#if !size.rail}{@render legend()}{/if}
<div class="wide">
  <table role={may ? 'grid' : undefined} aria-label={t.tabs.who} aria-busy={busy} bind:this={grid} data-testid="who-does-what">
    <thead>
      <tr>
        <th scope="col"><strong>{t.tabs.who}</strong><small>{t.holds(project && projectName(project))}</small>{#if size.rail}{@render legend()}{/if}</th>
        {#each table.columns as column (column.id)}
          <th scope="col" title={column.roles?.length ? column.roles.join(', ') : undefined}>{calledIn(column)}{#if column.agent}<small>{t.carries(column.roles ?? [], column.leads)}</small>{/if}</th>
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each table.rows as row, i (row.id)}
        <tr data-work={row.id}>
          <th scope="row">{#if row.id === 'read' && table.costly}<Twice name={row.name} lists={table.costly} {project} {may} {no} {does} {...may && { 'data-at': `${i}--1`, tabindex: i === r && c === -1 ? 0 : -1, onfocus: () => { at = [i, -1]; }, onkeydown }} />{:else}{row.name}{/if}</th>
          {#each table.columns as column, j (column.id)}
            {@const part = partOf(row, column.id)}{@const set = row.cells[column.id]?.set}{@const says = t.cell(row.name, calledIn(column), t.parts[part], set)}
            <td class:open={open?.row === row.id && open.column === column.id}>
              {#if may}<button type="button" aria-haspopup="menu" aria-label={says} title={t.parts[part]} data-at="{i}-{j}" tabindex={i === r && j === c ? 0 : -1} onfocus={() => { at = [i, j]; }} {onkeydown} onclick={(e) => show(e, row, column)}>{@render tile(part)}</button>
              {:else}<span class="heard">{says}</span><span class="cell" aria-hidden="true" title={t.parts[part]}>{@render tile(part)}</span>{/if}
              {#if set}<i class="dot"></i>{/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

{#if open && items}<Menu label={items[0].label} {items} {face} at={open.at} onclose={() => { open = null; }} />{/if}
{#if gives && rowOf(gives)}
  <Sheet small title={t.whoThen} kicker={rowOf(gives).name} onclose={() => { gives = null; }}>
    <ul class="then">{#each table.columns.filter((x) => x.id !== gives.column) as column (column.id)}<li><Button onclick={() => to(column.id)}>{calledIn(column)}</Button></li>{/each}</ul>
  </Sheet>
{/if}

<style>
  .wide { position: relative; width: fit-content; max-width: 100%; overflow-x: auto; scroll-padding-inline-start: var(--first); --first: 17rem; }
  table { border-collapse: separate; border-spacing: 0; }
  th, td { padding: 0; border-block-end: 1px solid var(--line); text-align: center; }
  tbody tr:last-child > * { border-block-end: 0; }
  th:first-child { position: sticky; inset-inline-start: 0; z-index: 1; box-sizing: border-box; width: var(--first); min-width: var(--first); padding-inline-end: var(--s3); background: var(--ground); text-align: start; }
  thead th { vertical-align: bottom; padding-block-end: var(--s2); font-size: var(--small); font-weight: var(--w-strong); line-height: 1.2; }
  thead th:not(:first-child) { min-width: 4.35rem; max-width: 8rem; padding-inline: 3px; overflow-wrap: break-word; }
  tbody th { font-weight: var(--w-text); }
  tbody tr:hover > th { font-weight: var(--w-strong); }
  strong { display: block; font-size: var(--text); }
  small { display: block; color: var(--soft); font-size: var(--tiny); font-weight: var(--w-text); }
  td { position: relative; }
  button, .cell { display: grid; place-items: center; width: 100%; min-width: var(--size-tap); height: var(--size-tap); padding: 0; border: 0; background: none; }
  button { cursor: pointer; }
  button:focus-visible { outline-offset: -2px; }
  @media (hover: hover) { button:hover { background: var(--tint); } }
  .open { background: var(--tint); }
  .tile { display: inline-flex; overflow: hidden; border-radius: var(--round-s); font-style: normal; }
  .tile b { display: grid; place-items: center; min-width: 30px; height: 30px; color: var(--soft); font-size: var(--small); }
  .tile b:not(:only-child) { min-width: 24px; }
  .tile .R { background: var(--sun); color: var(--on-sun); }
  .tile .A { background: var(--ink); color: var(--ground); }
  .tile .C { border-radius: var(--round-s); background: var(--sun-wash); color: var(--ink); box-shadow: inset 0 0 0 1px var(--sun); }
  .tile .I { background: var(--tint); color: var(--ink); }
  .dot { position: absolute; inset-block-start: 5px; inset-inline-end: 5px; width: 8px; height: 8px; border-radius: 50%; background: var(--warn); pointer-events: none; }
  dl { display: grid; grid-template-columns: auto auto; justify-content: start; gap: 2px var(--s3); margin: var(--s2) 0 0; font-weight: var(--w-text); }
  dl div { display: flex; align-items: center; gap: 6px; }
  dd { font-size: var(--tiny); }
  dl .tile b { min-width: 20px; height: 20px; font-size: var(--tiny); }
  .then { display: grid; gap: var(--s2); margin: 0; padding: 0; list-style: none; }
  .then :global(.button) { width: 100%; justify-content: start; }
  @media (max-width: 959px) { .wide { --first: 8.5rem; } dl { margin: 0 0 var(--s3); } thead th:not(:first-child) { min-width: 4.25rem; } }
  @media (forced-colors: active) { .tile { outline: 1px solid; } }
</style>
