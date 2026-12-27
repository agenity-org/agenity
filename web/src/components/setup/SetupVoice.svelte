<!--
  SetupVoice: who listens and speaks when a person talks with the agents.

  Props:
    onchange()   the choice is another one
-->
<script>
  import { ask } from '../../lib/setup.js';
  import './setup.css';

  // Nothing can be chosen here yet, so nobody is told of a change.
  // eslint-disable-next-line no-unused-vars
  let { onchange = () => {} } = $props();

  let voice = $state(null);
  let error = $state('');
  async function load() {
    error = '';
    try { voice = (await ask('/setup')).voice; } catch (e) { error = e?.message || String(e); }
  }
  $effect(() => { load(); });
</script>

<div class="setup" data-testid="setup-voice">
  {#if error}
    <p class="bad" role="alert">{error} <button class="link" type="button" onclick={load}>Try again</button></p>
  {:else if !voice}
    <p role="status">Loading…</p>
  {:else if voice.on}
    <p>{voice.name || 'A service of this installation'} listens and speaks. Choose "Speak instead of typing" where you write to your lead.</p>
  {:else}
    <p>Your browser listens and speaks, if it can. Choose "Speak instead of typing" where you write to your lead. Nothing has to be set up for that.</p>
  {/if}
</div>
