<!-- State: how far one project is, and the answers to what a person asks of it, one below the other, as a pane of Side by side (Watch). The page Home has them in its tabs. -->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import ProjectPage from '../components/project/ProjectPage.svelte';
  import OneMoment from '../components/state/OneMoment.svelte';
  import { stays } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import { newWork, showAgent, showTicket } from './does.svelte.js';
  import Head from './Head.svelte';
  const f = w.frame;
</script>

<OneMoment>
<div class="state" {@attach stays('state')}>
  <Head title={f.state} about sun={!!project.now} />
  {#if project.now}
    {#key project.now}<ProjectPage team={project.now} sessions={live.sessions} onpickagent={showAgent} onticket={(n) => showTicket(project.now, n)} />{/key}
  {:else if live.known}
    <div class="none"><Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={newWork}>{f.newWork}</Button>{/snippet}</Empty></div>
  {/if}
</div>
</OneMoment>

<style>
  .state { flex: 1; min-height: 0; overflow-y: auto; }
  .none { padding: var(--s5) var(--side); }
</style>
