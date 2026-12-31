<!-- Face: the round sign of an agent, the same wherever it stands: the first letter of its name, and that of the project for a lead to whom nobody gave one. Agenity itself has the sound wave: it is the one to speak with. -->
<script>
  import Icon from '../Icon.svelte';
  import { w } from '../../words/index.js';
  let { chat, size = 40 } = $props();
  const name = $derived(w.home.agent(chat.name || '', chat.lead) !== (chat.name || '') && w.home.called(chat.team) === chat.team ? chat.team : chat.name);
</script>

{#if chat.itself}
  <span class="face itself" style:--size={`${size}px`} aria-hidden="true"><Icon name="wave" size={size * 0.55} /></span>
{:else}
  <span class="face" class:lead={chat.lead} style:--size={`${size}px`} aria-hidden="true">{(name || '?')[0].toUpperCase()}</span>
{/if}

<style>
  .face { flex: 0 0 auto; display: inline-grid; place-items: center; width: var(--size); height: var(--size); border-radius: 50%; font-size: calc(var(--size) * 0.42); line-height: 1; font-weight: var(--w-head); color: var(--ink); background: var(--tint); box-shadow: inset 0 0 0 1px var(--edge); }
  .itself { color: var(--on-sun); background: var(--sun); box-shadow: none; }
  .lead { box-shadow: inset 0 0 0 2px var(--ink); }
</style>
