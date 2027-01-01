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

<Set>
  <div class="field">
    <div class="field-label">{f.colours}</div>
    <Schemes />
  </div>
  <div class="field">
    <div class="field-label">{f.look}</div>
    <Switch label={f.look} value={appearance.chosen} options={[{ id: '', label: f.asDevice }, { id: 'light', label: f.light }, { id: 'dark', label: f.dark }]} onchange={applyTheme} />
  </div>
  <div class="field">
    <div class="field-label" id="letters">{f.letters} <span class="fs-val">{appearance.letters}%</span></div>
    <div class="font-row">
      <Button label={f.smaller} onclick={() => applyLetters(appearance.letters - 10)}>A−</Button>
      <input type="range" min="80" max="160" step="10" aria-labelledby="letters" value={appearance.letters} oninput={(e) => applyLetters(Number(e.currentTarget.value))} />
      <Button label={f.larger} onclick={() => applyLetters(appearance.letters + 10)}>A+</Button>
    </div>
  </div>
  <div class="field">
    <div class="field-label" id="terminals">{f.lettersOfTerminals} <span class="fs-val">{appearance.size}px</span></div>
    <div class="font-row">
      <Button label={f.smallerTerminals} onclick={() => applyFont(-1)}>A−</Button>
      <input type="range" min="9" max="22" aria-labelledby="terminals" value={appearance.size} oninput={(e) => applyFont(Number(e.currentTarget.value) - appearance.size)} />
      <Button label={f.largerTerminals} onclick={() => applyFont(1)}>A+</Button>
    </div>
  </div>
</Set>
