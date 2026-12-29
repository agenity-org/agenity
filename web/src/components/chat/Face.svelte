<!-- Face: the round sign of whoever one talks to: the first letter of a project for its lead, that of the name for the others. Agenity itself has the sound wave: it is the one to speak with. -->
<script>
  import { agentIdentity } from '../../lib/agentIdentity.js';
  let { chat } = $props();
  const color = $derived(agentIdentity(chat.lead ? chat.team : chat.name).color);
</script>

{#if chat.itself}
  <span class="face itself" aria-hidden="true"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3" /></svg></span>
{:else}
  <span class="face" class:lead={chat.lead} style:--of={color} aria-hidden="true">{((chat.lead ? chat.team : chat.name) || '?')[0].toUpperCase()}</span>
{/if}

<style>
  .face { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; border-radius: 50%; font-size: 1rem; font-weight: 700; color: var(--calm-fg); background: color-mix(in srgb, var(--of) 26%, var(--calm-surface)); }
  .itself { color: #06121f; background: var(--calm-accent); }
  .lead { box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--of) 75%, var(--calm-surface)); }
</style>
