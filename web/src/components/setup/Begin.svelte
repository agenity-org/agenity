<!--
  Begin: new work. The page of the lead stands here when a lead can begin. Before that it is the
  setup, which asks for what is missing. When it is finished and Agenity itself can run, the
  page goes on in the chat with it (Dashboardws, nobody). An installation that has all of it, by an update or
  from its own settings, is finished at the first look: nobody has to go through the steps for Agenity itself to run.

  From there the person can bring a project that runs already (Bring); the address says so, and a reload stays there.

  Props: those of LeadStart; `asks` says that the setup is open, and stays so until the person has finished it
-->
<script>
  import { onMount } from 'svelte';
  import Bring from '../bring/Bring.svelte';
  import LeadStart from '../ws/LeadStart.svelte';
  import SetupWizard from './SetupWizard.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { loadChats } from '../../lib/chats.svelte.js';
  import { line } from '../../lib/line.svelte.js';
  import { ask, onSetupChanged, stepOfAddress } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { sessions = [], onstarted = () => {}, inside = false, asks = $bindable(false) } = $props();

  let setup = $state(null);
  let silent = $state(false); // the daemon did not say it: then the lead's page says what is wrong
  async function look() {
    try {
      const now = await ask('/setup');
      asks = asks || !now.done || (!now.finished && !!stepOfAddress());
      if (!asks && !now.finished) await ask('/setup', 'PUT', { finished: true }).then(loadChats).catch(() => {});
      setup = now;
      silent = false;
    } catch {
      silent = !setup;
    }
  }
  onMount(() => { look(); return onSetupChanged(look); });

  const BRINGS = 'bring';
  let brings = $state(new URL(location.href).searchParams.has(BRINGS));
  function bring(yes) {
    brings = yes;
    const url = new URL(location.href);
    if (yes) url.searchParams.set(BRINGS, '1'); else url.searchParams.delete(BRINGS);
    history.replaceState(history.state, '', url);
  }
</script>

<!-- On a sheet the sheet scrolls. As a page it does so itself: nothing around it would, and the button to go on lies below a small screen. -->
<div class:whole={!inside}>
  {#if setup && asks}
    <SetupWizard {setup} {inside} onfinish={async () => { await loadChats(); asks = false; setup = null; look(); }} />
  {:else if brings && setup}
    <Bring {sessions} onstarted={(...who) => { bring(false); onstarted(...who); }} onback={() => bring(false)} {inside} />
  {:else if setup || silent || (line.cut && sessions.length)}<!-- without a line one can write down already what there is to do -->
    <LeadStart {sessions} {onstarted} {inside} onbring={setup ? () => bring(true) : undefined} />
  {:else}<div class="looks"><Waiting what={w.begin.whatIsThere} /></div>
  {/if}
</div>

<style>
  .whole { flex: 1; min-height: 0; overflow-y: auto; }
  .whole > .looks { padding: var(--s5) var(--side, var(--size-side)); }
</style>
