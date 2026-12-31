<!--
  PlanSheet: all of a plan of a lead, to read. Yes and no stand under the question about it (Question.svelte), and nothing
  is answered here.

    lead     its name
    plan     as GET /api/v1/sessions has it
    used     the dollars that are used so far
    onclose
-->
<script>
  import Sheet from '../../parts/Sheet.svelte';
  import { w } from '../../words/index.js';

  let { lead, plan, used = 0, onclose } = $props();
  const t = w.home.plan;
  const partly = $derived(plan.state === 'waits' && !!plan.before && plan.before.at === plan.at); // see Plan in plan.go
  const size = (p) => t.size(p.agents?.length ? p.together : 0, p.usd);
</script>

<Sheet title={t.of(lead)} {onclose}>
  <p class="goal">{plan.goal}</p>
  <p>{plan.how}</p>
  {#if plan.agents?.length}
    <h3>{t.helps}</h3>
    <ul>
      {#each plan.agents as a}
        <li><b>{a.does}</b><span>{t.runs(a.program, a.model, a.skills ?? [])}</span></li>
      {/each}
    </ul>
    <p>{size(plan)}.</p>
  {:else}
    <p>{t.alone(lead)}{plan.usd ? ` ${size(plan)}.` : ''}</p>
  {/if}
  {#if partly}<p data-testid="until-yes">{t.untilYes(size(plan.before))}</p>{/if}
  {#if plan.usd}<p class="soft">{t.used(used)}</p>{/if}
  {#if plan.uncounted?.length}<p class="soft" data-testid="uncounted">{t.uncounted(plan.uncounted)}</p>{/if}
</Sheet>

<style>
  p { margin: 0 0 var(--s3); white-space: pre-wrap; }
  .goal { padding-inline-start: var(--s3); border-inline-start: 3px solid var(--edge); color: var(--soft); max-height: 8rem; overflow-y: auto; }
  h3 { font-size: 1.1875rem; margin: var(--s4) 0 var(--s1); }
  ul { list-style: none; margin: 0 0 var(--s3); padding: 0; }
  li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 0 var(--s4); padding: var(--s2) 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  li span, .soft { color: var(--soft); }
</style>
