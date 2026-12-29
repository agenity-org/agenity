<!-- Face: the round sign of whoever one talks to: the first letter of a project for its lead, that of the name for the others. -->
<script>
  import { agentIdentity } from '../../lib/agentIdentity.js';
  let { chat } = $props();
  const color = $derived(agentIdentity(chat.lead ? chat.team : chat.name).color);
</script>

<span class="face" class:lead={chat.lead} style:--of={color} aria-hidden="true">{((chat.lead ? chat.team : chat.name) || '?')[0].toUpperCase()}</span>

<style>
  .face { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; border-radius: 50%; font-size: 1rem; font-weight: 700; color: var(--calm-fg); background: color-mix(in srgb, var(--of) 26%, var(--calm-surface)); }
  .lead { box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--of) 75%, var(--calm-surface)); }
</style>
