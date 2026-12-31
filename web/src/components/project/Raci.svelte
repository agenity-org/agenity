<!--
  Raci: who does what in a project. A row for each role, a column for the person and for each
  agent, and in it what they are for that role, in words. The daemon makes it from what the agents carry now (GET /api/v1/teams/{name}/raci), so
  it changes by itself when the lead gives a role away or gets it back.

  Props:
    matrix   the answer of the daemon
-->
<script>
  import { calledOf } from '../../lib/chats.svelte.js';
  import { w } from '../../words/index.js';
  let { matrix } = $props();

  const t = w.roles;
  const called = (who) => (who.name === 'person' ? t.you : calledOf(who.name));
</script>

<div class="wide">
  <table data-testid="raci">
    <thead>
      <tr>
        <th scope="col">{t.role}</th>
        {#each matrix.who as who (who.name)}
          <th scope="col">
            <span class="name">{called(who)}</span>
            {#if who.leads}<span class="sub">{t.leads}</span>{/if}
            {#if who.model_name || who.program_name}<span class="sub">{who.model_name || who.program_name}</span>{/if}
          </th>
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each matrix.rows as row (row.role)}
        <tr>
          <th scope="row" title={row.what}>{row.name}</th>
          {#each matrix.who as who (who.name)}
            {@const part = row.parts[who.name]}
            <td>
              {#if part}<span class="parts">{#each [...part] as p (p)}<span class="part {p}">{t.parts[p]}</span>{' '}{/each}</span>{/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .wide { position: relative; overflow-x: auto; border-block: 1px solid var(--line); }
  table { width: 100%; border-collapse: separate; border-spacing: 0; font-size: var(--small); }
  th, td { padding: var(--s2) var(--s3); border-bottom: 1px solid var(--line); text-align: center; }
  tbody tr:last-child > * { border-bottom: 0; }
  thead th { vertical-align: bottom; }
  th { font-weight: var(--w-strong); }
  th:first-child { position: sticky; inset-inline-start: 0; z-index: 1; padding-inline-start: 0; border-inline-end: 1px solid var(--line); background: var(--ground); text-align: start; }
  thead th:not(:first-child) { min-width: 5.5rem; }
  .name { display: block; overflow-wrap: break-word; }
  .sub { display: block; color: var(--soft); font-size: var(--tiny); font-weight: var(--w-text); overflow-wrap: break-word; }
  .parts { display: inline-flex; flex-wrap: wrap; justify-content: center; gap: var(--s1); }
  .part { padding: 2px var(--s2); border: 2px solid transparent; white-space: nowrap; }
  .R { background: var(--ink); color: var(--ground); font-weight: var(--w-strong); }
  .A { border-color: var(--ink); font-weight: var(--w-strong); }
  .C { background: var(--tint); }
</style>
