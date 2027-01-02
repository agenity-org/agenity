<!-- OwnPages: the person's own pages, light or dark, and the way out: behind their picture, and under More on a phone. -->
<script>
  import Icon from '../components/Icon.svelte';
  import Switch from '../parts/Switch.svelte';
  import { appearance, applyTheme } from '../lib/appearance.svelte.js';
  import { here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { who } from '../lib/who.svelte.js';
  import { w } from '../words/index.js';
  import { leave } from './does.svelte.js';

  let { onclose = () => {} } = $props();
  const f = w.frame, ICONS = { profile: 'person', subscriptions: 'starred', tell: 'bell', appearance: 'sun', voice: 'mic', devices: 'phone', about: 'info' };
  const at = $derived(here.under.place === 'me' ? here.tab : '');
</script>

<ul>
  {#each Object.entries(ICONS) as [id, icon] (id)}<li><a href={to('me', id)} aria-current={at === id ? 'page' : undefined}><Icon name={icon} size={20} /><span>{w.me.tabs[id]}</span></a></li>{/each}
</ul>
<div class="look"><Switch label={f.look} value={appearance.chosen} options={[{ id: '', label: f.asDevice }, { id: 'light', label: f.light }, { id: 'dark', label: f.dark }]} onchange={applyTheme} /></div>
{#if who()?.signOut || live.takesToken}
  <ul class="out"><li><button type="button" onclick={() => { onclose(); leave(); }}><Icon name="out" size={20} /><span>{f.signOut}</span></button></li></ul>
{/if}

<style>
  ul { margin: 0; padding: 0; list-style: none; }
  :is(a, button) { width: 100%; box-sizing: border-box; display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); padding: 6px 10px; border: 0; border-radius: var(--round); background: none; color: var(--ink); font: inherit; text-align: start; text-decoration: none; cursor: pointer; }
  a[aria-current] { background: var(--tint); font-weight: var(--w-strong); }
  @media (hover: hover) { :is(a, button):hover { background: var(--tint); } }
  .look { padding: var(--s2) 10px; }
  .out { margin-top: var(--s1); padding-top: var(--s1); border-top: 1px solid var(--line); }
  .out button { color: var(--red); }
</style>
