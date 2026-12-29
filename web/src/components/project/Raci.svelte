<!--
  Raci: who does what in a project. A row for each role, a column for the person and for each
  agent. The daemon makes it from what the agents carry now (GET /api/v1/teams/{name}/raci), so
  it changes by itself when the lead gives a role away or gets it back.

  Props:
    matrix   the answer of the daemon
-->
<script>
  let { matrix } = $props();

  const PARTS = {
    R: ['R', 'does the work'],
    A: ['A', 'has the last word'],
    C: ['C', 'is asked before'],
    I: ['I', 'hears about it afterwards'],
  };
  const words = (part) => [...part].map((p) => PARTS[p][1]).join(' and ');
  const called = (who) => (who.name === 'person' ? 'You' : who.name);
</script>

<div class="wide">
  <table data-testid="raci">
    <thead>
      <tr>
        <th scope="col">Role</th>
        {#each matrix.who as who (who.name)}
          <th scope="col">
            <span class="name">{called(who)}</span>
            {#if who.leads}<span class="sub">leads</span>{/if}
            {#if who.model || who.program}<span class="sub" title={who.model || who.program}>{(who.model || who.program).split('/').pop()}</span>{/if}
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
                  <span class="only-read">{words(part)}</span>
                </span>
              {/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>
<ul class="key" aria-label="What the letters mean">
  {#each Object.values(PARTS) as [letter, says] (letter)}<li><span class="part {letter}" aria-hidden="true">{letter}</span> {says}</li>{/each}
</ul>

<style>
  .wide { overflow-x: auto; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); }
  table { border-collapse: separate; border-spacing: 0; width: 100%; font-size: 0.87rem; color: var(--calm-fg); }
  th, td { padding: 0.45rem 0.7rem; text-align: center; border-bottom: 1px solid var(--calm-border); }
  tbody tr:last-child > * { border-bottom: 0; }
  thead th { vertical-align: bottom; font-weight: 600; }
  th:first-child { position: sticky; left: 0; z-index: 1; text-align: left; font-weight: 500; background: var(--calm-surface); border-right: 1px solid var(--calm-border); }
  thead th:not(:first-child) { min-width: 5.2rem; }
  .name { display: block; overflow-wrap: break-word; }
  .sub { display: block; font-size: 0.75rem; font-weight: 400; color: var(--calm-fg-muted); overflow-wrap: break-word; }
  .parts { display: inline-flex; gap: 0.2rem; }
  .part { display: inline-grid; place-items: center; width: 1.6rem; height: 1.6rem; border-radius: 6px; font-size: 0.8rem; font-weight: 700; border: 1px solid var(--calm-border-strong); color: var(--calm-fg); }
  .part.R { background: color-mix(in srgb, var(--calm-accent) 26%, var(--calm-surface)); border-color: var(--calm-accent); }
  .part.A { border-color: var(--calm-accent); border-width: 2px; }
  .part.C, .part.I { border-color: transparent; background: var(--calm-surface-2); font-weight: 600; color: var(--calm-fg-muted); }
  .key { display: flex; flex-wrap: wrap; gap: 0.4rem 1.1rem; margin: 0.6rem 0 0; padding: 0; list-style: none; font-size: 0.82rem; color: var(--calm-fg-muted); }
  .key li { display: inline-flex; align-items: center; gap: 0.4rem; }
  .only-read { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
