<!-- Places: where the parts of the work run. -->
<script>
  import Page from '../../parts/Page.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import About from './About.svelte';
  import Where from './Where.svelte';
  let { tab = 'all', id = '' } = $props();
  const t = w.places, TABS = ['all', 'about'].map((id) => ({ id, label: t.tabs[id], href: to('places', id) }));
</script>

<Page title={t.title} tabs={TABS} {tab} data-testid="places">
  {#if tab === 'about'}<About />
  {:else}<Where {id} />
  {/if}
</Page>
