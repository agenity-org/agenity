<!--
  WsAgentWork: an agent in a terminal pane, with the line above it that says on what it runs. A person can give its
  work to another model there, at any moment.
-->
<script>
  import { w } from '../../words/index.js';
  import WidgetTerminal from '../v08/widgets/WidgetTerminal.svelte';
  import AboveTerminal from './AboveTerminal.svelte';
  import { runsOn } from '../../lib/chats.svelte.js';
  import { askOnto, canContinue, readOnto, stepOf } from '../../lib/continue.svelte.js';

  let { name, session, sessions, node, refused = '', begins, ends } = $props(); // begins, ends: see AboveTerminal
  const can = $derived(canContinue(session));
  // On what it runs changes only with its program, or when it is told so in its terminal.
  const run = $derived(can ? [session.id, session.model, session.continues?.step].join() : '');
  let is = $state.raw(null);
  $effect(() => {
    if (!run) return;
    let here = true;
    readOnto(name).then(({ got }) => { if (here && got?.now) is = got.now; });
    return () => { here = false; };
  });
  const what = $derived(is && runsOn({ program: is.runs, model: is.name === is.runs ? '' : is.name, account: is.from }));
</script>

<div class="work">
  {#if can || begins}
    <AboveTerminal {what} now={stepOf(session) || (is?.paid ? w.agent.perUse : '')} change={can ? w.agent.goOnWith : ''} onchange={() => askOnto(name)} {begins} {ends} />
  {/if}
  <WidgetTerminal selectedAgent={name} {sessions} {node} {refused} />
</div>

<style>
  .work { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .work > :global(:last-child) { flex: 1; min-height: 0; }
</style>
