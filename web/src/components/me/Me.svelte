<!--
  Me: the person's own pages, behind their picture at the top right. Each is a page of its own: none leads through another one.

    id    what is open in it, as one of the accounts
    tab   profile, accounts, tell, appearance, voice, devices or about
-->
<script>
  import Page from '../../parts/Page.svelte';
  import { w } from '../../words/index.js';
  import WsPhones from '../ws/WsPhones.svelte';
  import About from './About.svelte';
  import Accounts from './Accounts.svelte';
  import Appearance from './Appearance.svelte';
  import Profile from './Profile.svelte';
  import Tell from './Tell.svelte';
  import Voice from './Voice.svelte';
  let { tab = 'profile', id = '' } = $props();
  const t = w.me;
</script>

{#if tab === 'accounts'}<Accounts {id} />
{:else if tab === 'devices'}<WsPhones title={t.tabs.devices} />
{:else}<Page title={t.tabs[tab]} narrow data-testid="me-{tab}">
  {#if tab === 'tell'}<Tell />
  {:else if tab === 'appearance'}<Appearance />
  {:else if tab === 'voice'}<Voice />
  {:else if tab === 'about'}<About />
  {:else}<Profile />{/if}
</Page>{/if}
