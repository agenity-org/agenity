<!--
  Me: the person's own pages, behind their picture at the top right. Each is a page of its own: none leads through another one.

    tab   profile, subscriptions, tell, appearance, voice or devices
-->
<script>
  import Page from '../../parts/Page.svelte';
  import { w } from '../../words/index.js';
  import WsPhones from '../ws/WsPhones.svelte';
  import Set from '../settings/Set.svelte';
  import Appearance from './Appearance.svelte';
  import Profile from './Profile.svelte';
  import Subscriptions from './Subscriptions.svelte';
  import Tell from './Tell.svelte';
  import Voice from './Voice.svelte';
  let { tab = 'profile' } = $props();
  const t = w.me;
</script>

<Page title={t.tabs[tab]} why={t.why[tab]} narrow data-testid="me-{tab}">
  {#if tab === 'subscriptions'}<Subscriptions />
  {:else if tab === 'tell'}<Tell />
  {:else if tab === 'appearance'}<Appearance />
  {:else if tab === 'voice'}<Voice />
  {:else if tab === 'devices'}<Set><WsPhones /></Set>
  {:else}<Profile />{/if}
</Page>
