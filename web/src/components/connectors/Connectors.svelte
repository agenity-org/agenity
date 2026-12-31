<!--
  Connectors: what the agents can reach outside of Agenity, told apart by kind: Git, models and voice, documents, tools. With which subscription
  an agent thinks belongs to a person, so it is set under their picture, and this page only leads there.
-->
<script>
  import Icon from '../Icon.svelte';
  import Page from '../../parts/Page.svelte';
  import Tile from '../../parts/Tile.svelte';
  import Tiles from '../../parts/Tiles.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { ask, setupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Keys from '../settings/Keys.svelte';
  import Set from '../settings/Set.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  const t = w.connectors;
  let tools = $state.raw([]), subscriptions = $state(null);
  $effect(() => {
    ask('/setup').then((s) => { tools = s.tools ?? []; }, () => {});
    ask('/claude-accounts').then((c) => { subscriptions = (c.accounts ?? []).length; }, () => {}); // without an answer the tile says no number
  });
</script>

<Page title={t.title} why={t.why} data-testid="connectors">
  <Set>
    <section class="part" aria-labelledby="connectors-git"><h2 id="connectors-git">{t.git}</h2><p class="lede">{t.gitWhy}</p><SetupGit onchange={setupChanged} /></section>
    <section class="tiles" aria-labelledby="connectors-models">
      <h2 id="connectors-models">{t.models}</h2><p class="lede">{t.modelsWhy}</p>
      <Tiles>
        <Tile title={t.subscriptions} more={subscriptions === null ? '' : t.subscriptionsOf(subscriptions)} href={to('me', 'subscriptions')}>{#snippet mark()}<Icon name="starred" size={22} />{/snippet}</Tile>
        <Tile title={t.voice} more={t.voiceWhy} href={to('me', 'voice')}>{#snippet mark()}<Icon name="mic" size={22} />{/snippet}</Tile>
      </Tiles>
    </section>
    <section class="tiles" aria-labelledby="connectors-documents">
      <h2 id="connectors-documents">{t.documents}</h2><p class="lede">{t.documentsWhy}</p>
      <Tiles><Tile title={t.files} more={t.filesWhy} href={to('library', 'sources')}>{#snippet mark()}<Icon name="library" size={22} />{/snippet}</Tile></Tiles>
    </section>
    <section class="part" aria-labelledby="connectors-tools">
      <h2 id="connectors-tools">{t.tools}</h2><p class="lede">{t.toolsWhy}</p>
      {#if tools.length}<p class="says">{t.here} {tools.join(', ')}</p>{/if}
      <Keys />
    </section>
  </Set>
</Page>

<style>
  .tiles { margin-bottom: var(--s6); }
</style>
