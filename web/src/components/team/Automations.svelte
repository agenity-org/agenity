<!--
  Automations: what comes by the clock, with an event, or is an agent of others: what starts it, whose it is, what it does last (docs/adr/0060).

    tab     which of them: 'scheduled', 'events' or 'elsewhere'
    id      the one that is open
-->
<script>
  import Empty from '../../parts/Empty.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import Lines from './Lines.svelte';
  import { automations, isAtWork, readAutomations, tabOf } from './team.svelte.js';
  import { clockOf, startOf } from './times.js';
  let { tab, id = '' } = $props();
  const t = w.team, a = t.auto;
  const all = $derived(automations.all?.filter((one) => tabOf(one) === tab));
  const lastOf = (one) => (!one.active ? a.offline : !one.last ? a.never : [a.states[one.last.state], clockOf(one.last.ended ?? one.last.began ?? one.last.at)].filter(Boolean).join(', '));
  const SIGN = { scheduled: 'calendar', events: 'event', elsewhere: 'plug' };
  const several = $derived(all?.some((one) => !one.mine));
  const rows = $derived(all?.map((one) => ({
    id: one.id, name: one.name, sign: SIGN[tab], under: one.project?.split('/').pop() ?? '', href: to('agents', 'steps', one.id, {}), does: startOf(one), doesMore: one.does,
    runs: one.on.agent ? one.on.agent.name || one.on.agent.card : one.on.model || one.last?.on || a.usual, runsMore: several ? t.ordered(one.mine ? '' : one.owner_name) : '',
    state: lastOf(one), stateMore: one.active && one.next ? `${a.next} ${clockOf(one.next)}` : '', tone: !one.active ? '' : one.last?.state === 'failed' ? 'needs' : isAtWork(one.last) ? 'works' : '',
  })));
</script>

{#if automations.trouble && !all}<Trouble title={a.not} why={automations.trouble} onagain={readAutomations} />
{:else if !all}<Waiting what={a.the} rows={4} />
{:else if all.length}
  <Lines label={a.list[tab]} {rows} current={id} data-testid="automations" />
{:else}<Empty title={a.none[tab]}>{a.noneWhy[tab]}</Empty>{/if}
