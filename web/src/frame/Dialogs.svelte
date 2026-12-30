<!-- Dialogs: what lies over the page because of something that a person does with an agent or a team (does.svelte.js). It stands here once. -->
<script>
  import AgentSettings from '../components/settings/AgentSettings.svelte';
  import TeamSettings from '../components/settings/TeamSettings.svelte';
  import AddAgent from '../components/ws/AddAgent.svelte';
  import AskFirst from '../components/ws/AskFirst.svelte';
  import ContinueWith from '../components/ws/ContinueWith.svelte';
  import WsItselfModel from '../components/ws/WsItselfModel.svelte';
  import { loadChats } from '../lib/chats.svelte.js';
  import { askOnto, asksOnto } from '../lib/continue.svelte.js';
  import { askModel, asksModel } from '../lib/itself.svelte.js';
  import { live, refresh } from '../lib/live.svelte.js';
  import { flash } from '../lib/says.svelte.js';
  import Menu from '../parts/Menu.svelte';
  import { addAgent, added, closeAll, closeAsking, closeMenu, does } from './does.svelte.js';
  import Over from './Over.svelte';

  const onto = $derived(live.sessions.find((s) => s.name === asksOnto()));
  const members = $derived(does.team ? live.memberships.filter((m) => (m.team || m.team_name) === does.team.team.name) : []);
  const says = (words, ...more) => { if (!words) return; flash(words); refresh(); more.forEach((call) => call()); };
</script>

{#if does.menu}{#key does.menu}<Menu label={does.menu.label} items={does.menu.items} at={does.menu} onclose={closeMenu} />{/key}{/if}
{#if does.asking}{#key does.asking}<AskFirst {...does.asking} onno={closeAsking} />{/key}{/if}
{#if onto}<ContinueWith session={onto} onclose={(words) => { askOnto(); says(words); }} />{/if}
{#if asksModel()}<WsItselfModel onclose={(words) => { askModel(false); says(words, loadChats); }} />{/if}
{#if does.addTo}<Over label="Add an agent"><AddAgent team={does.addTo} sessions={live.sessions} onclose={added} /></Over>{/if}
{#if does.agent}<AgentSettings agent={does.agent} teams={live.teams} onclose={() => { closeAll(); refresh(); }} />{/if}
{#if does.team}<TeamSettings team={does.team.team} {members} askDelete={does.team.asksDelete} onadd={addAgent} onchanged={refresh} onclose={closeAll} />{/if}
