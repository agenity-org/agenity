<!-- Voice: what hears this person, and what reads to them. -->
<script>
  import { setupChanged } from '../../lib/setup.js';
  import SetupVoice from '../setup/SetupVoice.svelte';
  import VoiceRows from '../ws/VoiceRows.svelte';
  import Set from '../settings/Set.svelte';
  let voice = $state(); // the choice of a voice, which also keeps who listens
</script>

<Set>
  <VoiceRows listener={voice?.whoListens()} onlisten={(browser) => voice.listenWith(browser)} />
  <SetupVoice bind:this={voice} onchange={setupChanged} />
</Set>
