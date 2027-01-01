<!--
  Face: who that is, in one look: a person is a circle with their letters, an agent a square with the first letter of its name. The name stands beside it.

    name     of whom
    person   it is a person
    letters  the letters of a person, where somebody knows them better
    size     in pixels
-->
<script>
  import Icon from '../components/Icon.svelte';
  import { agentColor } from '../lib/agentIdentity.js';
  let { name = '', person = false, letters = '', size = 32 } = $props();
  const first = (word) => [...(word ?? '')][0] ?? '';
  const words = $derived((person ? name.split('@')[0] : name).match(/[\p{L}\p{M}\p{N}]+/gu) ?? []);
  const shown = $derived((letters || (person ? first(words[0]) + (words.length > 1 ? first(words.at(-1)) : '') : first(words[0]))).toLocaleUpperCase());
</script>

<i class="face" class:person aria-hidden="true" style:--face="{size}px" style:color={person ? undefined : agentColor(name)}>{#if shown}{shown}{:else}<Icon name="person" size={Math.round(size * 0.6)} />{/if}</i>

<style>
  .face { flex: 0 0 auto; display: grid; place-items: center; width: var(--face); height: var(--face); border-radius: var(--round-s); background: var(--tint); font-size: calc(var(--face) * 0.4); font-style: normal; font-weight: var(--w-head); line-height: 1; }
  .person { border-radius: 50%; background: var(--sun); color: var(--on-sun); }
</style>
