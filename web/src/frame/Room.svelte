<!-- Room: what the agents of a team write each other, and what the person writes among them. -->
<script>
  import TeamTranscript from '../components/TeamTranscript.svelte';
  import { go, here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { choose } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import Head from './Head.svelte';
</script>

<div class="room"><TeamTranscript only={here.under.place === 'room' ? Number(here.under.what) || 0 : 0} onall={() => go(to('room'))} team={here.project} known={live.teams} sessions={live.sessions} onteam={(name) => choose(name, { replace: true })}>
  {#snippet head(team)}<Head title={w.frame.room} back={{ to: to('talk'), name: w.frame.talk }} actions={team} />{/snippet}
</TeamTranscript></div>

<style>
  .room { flex: 1; min-height: 0; }
</style>
