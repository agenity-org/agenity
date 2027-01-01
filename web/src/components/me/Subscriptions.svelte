<!-- Subscriptions: with what the agents of this person think. It is not how the person signs in to Agenity. -->
<script>
  import { setupChanged } from '../../lib/setup.js';
  import SetupModels from '../setup/SetupModels.svelte';
  import Set from '../settings/Set.svelte';
</script>

<Set><div class="part"><SetupModels onchange={setupChanged} /></div></Set>
