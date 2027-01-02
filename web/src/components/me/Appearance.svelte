<!-- Appearance: the colours, light or dark, and how large the letters are, in this browser. -->
<script>
  import Button from '../../parts/Button.svelte';
  import Switch from '../../parts/Switch.svelte';
  import { appearance, applyFont, applyLetters, applyTheme } from '../../lib/appearance.svelte.js';
  import { w } from '../../words/index.js';
  import Set from '../settings/Set.svelte';
  import Schemes from '../ws/Schemes.svelte';
  const f = w.frame;
</script>

{#snippet size(id, name, now, range, [smaller, larger], by)}
  <div class="setting wide">
    <span id={id}><b>{name}</b> <span class="now">{now}</span></span>
    <div class="size" role="group" aria-labelledby={id}>
      <Button label={smaller} onclick={() => by(-range.step)}>A−</Button>
      <input type="range" {...range} aria-labelledby={id} oninput={(e) => by(Number(e.currentTarget.value) - range.value)} />
      <Button label={larger} onclick={() => by(range.step)}>A+</Button>
    </div>
  </div>
{/snippet}

<Set>
  <div class="setting wide colours"><b>{f.colours}</b><Schemes /></div>
  <div class="setting wide"><b>{f.look}</b><Switch label={f.look} value={appearance.chosen} options={[{ id: '', label: f.asDevice }, { id: 'light', label: f.light }, { id: 'dark', label: f.dark }]} onchange={applyTheme} /></div>
  {@render size('letters', f.letters, `${appearance.letters}%`, { min: 80, max: 160, step: 10, value: appearance.letters }, [f.smaller, f.larger], (by) => applyLetters(appearance.letters + by))}
  {@render size('terminals', f.lettersOfTerminals, `${appearance.size}px`, { min: 9, max: 22, step: 1, value: appearance.size }, [f.smallerTerminals, f.largerTerminals], applyFont)}
</Set>

<style>
  .now { color: var(--soft); }
  .wide > :global(:last-child) { flex: 0 0 25rem; }
  .colours { padding-bottom: var(--s3); }
  .colours > :global(:last-child) { flex: 0 1 42rem; }
  .size { display: flex; align-items: center; gap: var(--s3); }
  .size input { flex: 1; min-width: 0; accent-color: var(--ink); }
  @container set (max-width: 600px) {
    :global(.set) .setting.wide { flex-direction: column; align-items: stretch; gap: var(--s2); padding-block: var(--s3); }
    .wide > :global(:last-child) { flex: none; }
  }
</style>
