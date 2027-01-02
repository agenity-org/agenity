<!--
  Me: the person's own pages, behind their picture at the top right. Each is a page of its own: none leads through another one.

    tab   profile, subscriptions, tell, appearance, voice, devices or about
-->
<script>
  import Page from '../../parts/Page.svelte';
  import { w } from '../../words/index.js';
  import WsPhones from '../ws/WsPhones.svelte';
  import Set from '../settings/Set.svelte';
  import About from './About.svelte';
  import Appearance from './Appearance.svelte';
  import Profile from './Profile.svelte';
  import Subscriptions from './Subscriptions.svelte';
  import Tell from './Tell.svelte';
  import Voice from './Voice.svelte';
  let { tab = 'profile' } = $props();
  const t = w.me;
</script>

<Page title={t.tabs[tab]} narrow data-testid="me-{tab}">
  {#if tab === 'subscriptions'}<Subscriptions /><p class="soft">{t.notForSignIn}</p>
  {:else if tab === 'tell'}<Tell />
  {:else if tab === 'appearance'}<Appearance />
  {:else if tab === 'voice'}<Voice />
  {:else if tab === 'devices'}<Set><WsPhones /></Set>
  {:else if tab === 'about'}<About />
  {:else}<Profile />{/if}
</Page>

<style>
  .soft { margin-top: var(--s4); color: var(--soft); font-size: var(--small); }
</style>
