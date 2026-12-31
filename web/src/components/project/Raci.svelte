<!--
  Raci: who does what in a project. A row for each role, a column for the person and for each
  agent. The daemon makes it from what the agents carry now (GET /api/v1/teams/{name}/raci), so
  it changes by itself when the lead gives a role away or gets it back.

  Props:
    matrix   the answer of the daemon
-->
<script>
  import { calledOf } from '../../lib/chats.svelte.js';
  import { w } from '../../words/index.js';
  let { matrix } = $props();

  const t = w.roles;
  const words = (part) => [...part].map((p) => t.parts[p]).join(t.and);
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
            {#if who.model || who.program}<span class="sub">{who.model_name || (who.model || who.program).split('/').pop()}</span>{/if}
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
              {#if part}
                <span class="parts" title={`${called(who)}: ${words(part)}`}>
                  {#each [...part] as p (p)}<span class="part {p}" aria-hidden="true">{p}</span>{/each}
                  <span class="heard">{words(part)}</span>
                </span>
              {/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>
<ul class="key" aria-label={t.key}>
  {#each Object.entries(t.parts) as [letter, says] (letter)}<li><span class="part {letter}" aria-hidden="true">{letter}</span> {says}</li>{/each}
</ul>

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
  .parts { display: inline-flex; gap: var(--s1); }
  .part { display: inline-grid; place-items: center; width: 1.8rem; height: 1.8rem; border: 1px solid transparent; font-weight: var(--w-strong); }
  .R { background: var(--ink); color: var(--ground); }
  .A { border: 2px solid var(--ink); }
  .C, .I { background: var(--tint); }
  .key { display: flex; flex-wrap: wrap; gap: var(--s2) var(--s4); margin-top: var(--s3); list-style: none; color: var(--soft); font-size: var(--small); }
  .key li { display: inline-flex; align-items: center; gap: var(--s2); }
  .key .part { color: var(--ink); }
  .key .R { color: var(--ground); }
</style>
