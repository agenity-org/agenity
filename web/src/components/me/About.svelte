<!-- About: which Agenity this is, from where it comes, and what the keys do. -->
<script>
  import { BY_KEY } from '../../lib/address.js';
  import { live } from '../../lib/live.svelte.js';
  import { w } from '../../words/index.js';
  import Button from '../../parts/Button.svelte';
  import Set from '../settings/Set.svelte';
  const f = w.frame, more = w.more;
</script>

<Set>
  <dl>
    {#if live.version}<dt>{more.about.version}</dt><dd>{live.version.replace(/^v/, '')}</dd>{/if}
    <dt>{more.about.source}</dt><dd><Button quiet href="https://github.com/agenity-org/agenity" target="_blank" rel="noreferrer noopener">github.com/agenity-org/agenity</Button></dd>
    <dt>{more.about.news}</dt><dd><Button quiet href="https://github.com/agenity-org/agenity/releases" target="_blank" rel="noreferrer noopener">{more.about.releases}</Button></dd>
  </dl>
  <h3>{more.about.keys}</h3>
  <dl>
    <dt><kbd>Ctrl</kbd> <kbd>1</kbd> {more.about.to} <kbd>{BY_KEY.length}</kbd></dt><dd>{BY_KEY.map((place) => f[place]).join(', ')}</dd>
    <dt><kbd>Ctrl</kbd> <kbd>`</kbd></dt><dd>{more.about.next}</dd>
    <dt><kbd>Ctrl</kbd> <kbd>Alt</kbd> {more.about.andArrow}</dt><dd>{more.about.beside}</dd>
    <dt><kbd>Ctrl</kbd> <kbd>M</kbd></dt><dd>{more.about.out} <kbd>Enter</kbd> {more.about.in}</dd>
    <dt><kbd>Esc</kbd></dt><dd>{more.about.close}</dd>
  </dl>
  <p class="lede after">{more.about.why}</p>
</Set>

<style>
  dl { align-items: baseline; }
</style>
