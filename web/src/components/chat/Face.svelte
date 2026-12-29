<!-- Face: the round sign of an agent, the same wherever it stands: the first letter of a project for its lead, that of the name for the others. Agenity itself has the sound wave: it is the one to speak with. -->
<script>
  import { agentIdentity } from '../../lib/agentIdentity.js';
  let { chat, size = 40 } = $props();
  const color = $derived(agentIdentity(chat.lead ? chat.team : chat.name).color);
</script>

{#if chat.itself}
  <span class="face itself" style:--size={`${size}px`} aria-hidden="true"><svg viewBox="0 0 24 24" width={size * 0.55} height={size * 0.55} fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3" /></svg></span>
{:else}
  <span class="face" class:lead={chat.lead} style:--of={color} style:--size={`${size}px`} aria-hidden="true">{((chat.lead ? chat.team : chat.name) || '?')[0].toUpperCase()}</span>
{/if}

<style>
  .face { flex: 0 0 auto; display: inline-grid; place-items: center; width: var(--size); height: var(--size); border-radius: 50%; font-size: calc(var(--size) * 0.42); line-height: 1; font-weight: 700; color: var(--calm-fg); background: color-mix(in srgb, var(--of) 26%, var(--calm-surface)); }
  .itself { color: var(--calm-on-primary); background: var(--calm-primary); }
  .lead { box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--of) 75%, var(--calm-surface)); }
</style>
