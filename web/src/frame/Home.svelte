<!--
  Home: how far the project is, and what waits for this person. The component that asks and answers comes from another hand; until then
  Home says how far it is and leads on.

    nobody    there are no agents: then it says how to begin
    asks      Agenity is not set up (Begin says it)
    onstarted
-->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import Hero from '../components/state/Hero.svelte';
  import { itself } from '../lib/chats.svelte.js';
  import { go, stays, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import Head from './Head.svelte';
  import Later from './Later.svelte';

  let { nobody = false, asks = $bindable(false), onstarted = () => {} } = $props();
  const f = w.frame;
</script>

{#if nobody && !itself()}
  <Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
{:else}
  <div class="home" {@attach stays('home')}>
    <Head title={f.home} about sun={!!project.now} />
    {#if project.now}
      {#key project.now}<Hero team={project.now} onticket={(n) => go(to('ticket', String(n)))} />{/key}
      <div class="on"><Button href={to('state')}>{f.toState}</Button><Button href={to('board')}>{f.toBoard}</Button></div>
    {:else if live.known}
      <div class="none"><Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={newWork}>{f.newWork}</Button>{/snippet}</Empty></div>
    {/if}
  </div>
{/if}

<style>
  .home { flex: 1; min-height: 0; overflow-y: auto; }
  .none { padding: var(--s5) var(--side); }
  .on { display: flex; flex-wrap: wrap; gap: var(--s2); padding: var(--s5) var(--side); }
</style>
