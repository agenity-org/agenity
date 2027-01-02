<!-- Tell: what reaches this person when they do not look at the Inbox, and the way to the phones that ring. -->
<script>
  import Button from '../../parts/Button.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import Tells from '../inbox/Tells.svelte';
  import Set from '../settings/Set.svelte';
</script>

<Set>
  <Tells><Button href={to('me', 'devices')}>{w.me.tell.phones}</Button></Tells>
</Set>
