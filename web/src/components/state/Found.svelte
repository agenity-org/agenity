<!--
  Found: what the last look at the main branch of a project has found that is not safe, on the page of its score Security: each finding with its file and line,
  the worst first, and what is set aside at the end. No secret is in it: the daemon keeps none (docs/adr/0046).

    team       the project
    counted    when it was counted last: with another one the page asks again
    onticket   (number): show this ticket
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { ask } from '../../lib/setup.js';
  import { w as words } from '../../words/index.js';

  let { team, counted, onticket } = $props();
  const w = words.scores, FEW = 10;
  let is = $state.raw(null), failed = $state(''), all = $state(false);

  async function reads(team) {
    try {
      const now = await ask(`/teams/${encodeURIComponent(team)}/found`);
      [is, failed] = [now, ''];
    } catch (e) { failed = e.message; }
  }
  $effect(() => { void counted; reads(team); });
  const found = $derived([...(is?.findings ?? [])].sort((a, b) => !!a.until - !!b.until)); // the daemon has the worst first
</script>

{#if failed || is?.at}
  <h3 id="found">{w.found}</h3>
  {#if failed}<Trouble title={w.foundNot} why={failed} onagain={() => reads(team)} />
  {:else}
    <p class="soft">{w.looked(Date.parse(is.at))}</p>
    {#if !found.length}<p>{w.foundNone(Object.keys(is.gaps ?? {}).length > 0)}</p>{/if}
    <ul role="list" aria-labelledby="found" data-testid="found">
      {#each all ? found : found.slice(0, FEW) as f, i (i)}
        <li>
          <p><b>{w.grade(f.level)}{#if f.until}, {w.aside(f.until)}{/if}.</b> {f.words}</p>
          <p class="mono">{f.file}{#if f.line}:{f.line}{/if}</p>
          {#if f.repair}<p class="soft">{f.repair}</p>{/if}
          {#if f.ticket}<Button quiet onclick={() => onticket(f.ticket)}>{w.ticket(f.ticket)}</Button>{/if}
        </li>
      {/each}
    </ul>
    {#if found.length > FEW && !all}<Button onclick={() => (all = true)}>{w.all(found.length)}</Button>{/if}
  {/if}
{/if}

<style>
  h3 { margin: var(--s5) 0 var(--s2); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  p { margin: 0 0 var(--s1); }
  ul { list-style: none; margin: 0; padding: 0; }
  li { padding: var(--s3) 0; border-top: 1px solid var(--line); }
  .soft { font-size: var(--small); color: var(--soft); }
  .mono { font-size: var(--small); overflow-wrap: anywhere; }
</style>
