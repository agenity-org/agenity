<!--
  Dashboardws: the page (docs/adr/0034). It holds the frame: the names at the left, or below on a phone, the place that the address names, and
  the conversation beside it where there is room. Each place is a file in src/frame, and the address is the only thing that knows where one is
  (lib/here.svelte.js). What the daemon says comes from lib/live.svelte.js.

  Ctrl+1 to 5 goes to a place, Escape closes what lies over the page, the topmost first.
-->
<script>
  import { onMount } from 'svelte';
  import TicketSheet from '../board/TicketSheet.svelte';
  import PastBar from '../state/PastBar.svelte';
  import ScoreSheet from '../state/ScoreSheet.svelte';
  import NotSent from './NotSent.svelte';
  import WsAloud from './WsAloud.svelte';
  import Door from '../../frame/Door.svelte';
  import Button from '../../parts/Button.svelte';
  import WsClosed from './WsClosed.svelte';
  import WsComeIn from './WsComeIn.svelte';
  import WsPlan from './WsPlan.svelte';
  import { isPast } from '../../lib/moment.svelte.js';
  import WsProjects from './WsProjects.svelte';
  import WsTopLine from './WsTopLine.svelte';
  import SignInsThere from './SignInsThere.svelte';
  import Beside from '../../frame/Beside.svelte';
  import Board from '../../frame/Board.svelte';
  import Dialogs from '../../frame/Dialogs.svelte';
  import Home from '../../frame/Home.svelte';
  import Later from '../../frame/Later.svelte';
  import Library from '../../frame/Library.svelte';
  import Names from '../../frame/Names.svelte';
  import Projects from '../../frame/Projects.svelte';
  import Room from '../../frame/Room.svelte';
  import State from '../../frame/State.svelte';
  import Talk from '../../frame/Talk.svelte';
  import Team from '../../frame/Team.svelte';
  import { closeAll, does, newWork, added, showTicket, withOthers } from '../../frame/does.svelte.js';
  import { beside, leads, showTalk } from '../../frame/leads.svelte.js';
  import { fetchAll } from '../../frame/pieces.svelte.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { appear } from '../../lib/appearance.svelte.js';
  import { calledOf, forYou, goesWith, itself, oneNeedsYou, unread } from '../../lib/chats.svelte.js';
  import { away, followAddress, go, here, to } from '../../lib/here.svelte.js';
  import Sheet from '../../parts/Sheet.svelte';
  import { overThePage } from '../../parts/over.svelte.js';
  import { cameIn, live, refresh, signedIn, signIn, startLive, stays } from '../../lib/live.svelte.js';
  import { choose, project, projectName } from '../../lib/project.svelte.js';
  import { says } from '../../lib/says.svelte.js';
  import { stepOfAddress } from '../../lib/setup.js';
  import { follow, seesField, size } from '../../lib/size.svelte.js';
  import { closeTicket, ticket } from '../../lib/ticket.svelte.js';
  import { w } from '../../words/index.js';
  const f = w.frame;

  leads();
  let setsUp = $state(false); // nobody has set Agenity up yet
  // Without agents a place that is about them says how to begin. Agenity itself is there to speak with also then.
  const nobody = $derived(live.none), begins = $derived(nobody && !itself());
  // What was said aloud and did not go out waits in the conversation too.
  const fresh = $derived(unread() + (aloud.boxes.length ? 0 : aloud.lines.filter((l) => l.close).length + aloud.said.filter((s) => s.unsent).length) > 0);

  // What Team shows in red.
  const calls = $derived(oneNeedsYou());

  const ofProject = ['state', 'board', 'room', 'library'];
  // A project that the address does not name is written into it where the place is about one, so that it can be sent.
  // The room of a team in which nobody is any more can still be read.
  const isRoom = $derived(here.under.place === 'room' && live.teams.some((t) => (t.name || t) === here.project));
  $effect(() => { if (live.known && project.now && here.project !== project.now && ofProject.includes(here.under.place) && !isRoom && !ticket.now) choose(project.now, { replace: true }); });
  // Before the conversation is drawn: one that is drawn has been read.
  const about = $derived(isRoom ? here.project : ofProject.includes(here.under.place) ? project.now : here.under.place === 'home' ? here.project : here.under.place === 'agent' ? live.sessions.find((s) => s.name === here.under.what)?.team || '' : '');
  $effect.pre(() => { if (beside()) goesWith(about); });
  // A reload in the middle of the setup goes on there, also over the agents that there are.
  $effect(() => { if (live.sessions.length && stepOfAddress() && here.place !== 'new') newWork(); });

  // A phone that opens without an address shows the conversation with Agenity itself when nobody else is there: Home would be empty.
  let nowhere = $state(false);
  $effect(() => {
    if (!nowhere || !live.known) return;
    if (live.sessions.length || size.rail || here.place !== 'home') nowhere = false;
    else if (itself()) { nowhere = false; go(to('talk', itself().name), { replace: true }); }
  });

  // The name of the page says where one is, and whoever does not see it hears it.
  const where = $derived(here.under.place === 'agent' ? calledOf(here.under.what, true) : here.under.place === 'watch' ? f.sideBySide : f[here.under.place]);
  $effect(() => { document.title = (forYou() ? `(${forYou()}) ` : '') + [where, ofProject.includes(here.under.place) && project.now && projectName(project.now), f.agenity].filter(Boolean).join(' · '); });
  // The icon of an installed page has the number too: how many questions wait for this person.
  $effect(() => { (forYou() ? navigator.setAppBadge?.(forYou()) : navigator.clearAppBadge?.())?.catch(() => {}); });

  let main = $state(), opened = false;
  // Who came by something that is gone with the place before begins at the top of the new one.
  $effect(() => { here.under; if (opened && main && (document.activeElement === document.body || !document.activeElement)) main.focus({ preventScroll: true }); opened = true; });

  function onKey(e) {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(e.target?.tagName || '') || e.target?.isContentEditable;
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && !typing && e.key >= '1' && e.key <= '5') { e.preventDefault(); go(to(['home', 'state', 'board', 'team', 'library'][e.key - 1])); return; }
    if (e.key !== 'Escape' || e.defaultPrevented) return;
    if (does.addTo) { added(); return; }
    if (does.agent || does.team) { closeAll(); return; }
    if (here.place === 'new') { away(); return; }
    if (aloud.speaks) aloud.quiet();
  }

  onMount(() => {
    overThePage.words = toast;
    const ends = [appear(), startLive(() => {
      nowhere = !location.hash;
      ends.push(followAddress(), follow(), fetchAll());
      ready = true;
      window.addEventListener('keydown', onKey);
      ends.push(() => window.removeEventListener('keydown', onKey));
    })];
    return () => ends.forEach((end) => end());
  });
  let ready = $state(false);

  let token = $state('');
  async function enter() { if (await signIn(token.trim())) token = ''; }

  // The conversation with the lead goes on in Talk.
  async function onLeadStarted(name, team) {
    await refresh();
    choose(team, { replace: true });
    if (here.place === 'new') go(to('home'), { replace: true });
    showTalk(name);
  }
</script>

{#snippet brand()}<b class="brand">{f.agenity}</b>{/snippet}

{#if live.takesToken === null || !ready}
  <div class="alone">
    {@render brand()}
    {#if live.waits}<p role="status">{live.waits}</p><button onclick={() => location.reload()}>{f.loadAgain}</button>{/if}
  </div>
{:else if live.comesIn}<WsComeIn link={live.comesIn} inside={signedIn()} oncame={cameIn} onstay={stays} />
{:else if live.closed}<WsClosed {...live.closed} />
{:else if live.left}
  <Door title={w.people.signedOut} data-testid="signed-out">
    <p>{w.people.signedOutWhy}</p>
    <Button full onclick={() => location.reload()}>{w.people.signIn}</Button>
  </Door>
{:else if live.needLogin}
  <Door title={f.welcome} class="login">
    <form onsubmit={(e) => { e.preventDefault(); enter(); }}>
      <p>{f.pasteToken[0]} <code>auth.printed</code>{f.pasteToken[1]}</p>
      <textarea bind:value={token} rows="3" aria-label={f.token} placeholder="eyJhbGc…" spellcheck="false" autocomplete="off"></textarea>
      {#if live.loginError}<p class="wrong" role="alert">{live.loginError}</p>{/if}
      <Button full type="submit">{f.enter}</Button>
    </form>
  </Door>
{:else}
  <div class="frame" class:rail={size.rail} class:writing={size.writes} style={size.fit} onfocusin={seesField}>
    <a class="skip" href="#content" onclick={(e) => { e.preventDefault(); main.focus(); }}>{f.skip}</a>
    {#if size.rail}<Names talk={!beside()} forYou={forYou()} {fresh} {calls} bare={begins && setsUp} />{/if}
    <div class="middle">
      <PastBar />
      <WsTopLine silent={live.silent} since={live.since} sessions={live.sessions} memoryLow={live.memoryLow} onchanged={refresh} />
      <NotSent />
      <WsPlan sessions={live.sessions} about={about || (here.under.place === 'talk' && live.sessions.find((s) => s.name === here.under.what)?.team) || ''} onchanged={refresh} />
      {#if !live.silent && !isPast()}<SignInsThere line asks={live.asksThere} onchanged={refresh} />{/if}
      <WsProjects sessions={live.sessions} teams={live.teams} bind:open={() => does.others, withOthers} onstarted={onLeadStarted} />
      <main id="content" tabindex="-1" bind:this={main} data-place={here.under.place}>
        {#if here.under.place === 'home'}<Home {nobody} bind:asks={setsUp} onstarted={onLeadStarted} />
        {:else if here.under.place === 'state'}<State />
        {:else if here.under.place === 'board'}<Board />
        {:else if here.under.place === 'talk'}<Talk {nobody} onstarted={onLeadStarted} />
        {:else if here.under.place === 'room'}<Room />
        {:else if here.under.place === 'team'}<Team {nobody} bind:asks={setsUp} onstarted={onLeadStarted} />
        {:else if here.under.place === 'agent'}<Later is="agent" />
        {:else if here.under.place === 'watch'}<Later is="watch" {nobody} bind:asks={setsUp} onstarted={onLeadStarted} />
        {:else if ['library', 'mine'].includes(here.under.place)}<Library />
        {:else if here.under.place === 'projects'}<Projects />
        {:else}<Later is="settings" section={here.under.place === 'settings' ? here.under.what : ''} />{/if}
      </main>
      <WsAloud />
    </div>
    {#if beside()}<Beside />{/if}
    {#if !size.rail}<Names phone forYou={forYou()} {fresh} {calls} bare={begins && setsUp} />{/if}
  </div>
  <p class="heard" aria-live="polite">{where}</p>

  <Dialogs />
  {#if ticket.now}{#key `${ticket.now.project} ${ticket.now.number}`}<TicketSheet {...ticket.now} title={ticket.title} onclose={closeTicket} />{/key}{/if}
  {#if here.place === 'score' && project.now}{#key here.what}<ScoreSheet team={project.now} axis={here.what} title={projectName(project.now)} onticket={(n) => showTicket(project.now, n)} onclose={away} />{/key}{/if}
  {#if here.place === 'new'}<Sheet title={f.newWork} fixed onclose={away}><Later is="begin" inside sessions={live.sessions} onstarted={onLeadStarted} /></Sheet>{/if}
  {#if overThePage.nothing}{@render toast()}{/if}
{/if}

{#snippet toast()}
  {#if live.refused || says.now}
    <div class="toast" role="status">
      <span>{live.refused || says.now}</span>
      <!-- A page on the home screen of a phone has no button of the browser to load it again. -->
      {#if live.refused}<button onclick={() => location.reload()}>{f.loadAgain}</button>{/if}
    </div>
  {/if}
{/snippet}

<style>
  /* Clip, not hidden: what is hidden can still be moved by whatever brings something into sight, and then the whole page stands too high. */
  .frame { --side: var(--size-side); position: fixed; inset: 0; display: flex; flex-direction: column; padding: var(--in-top) var(--in-right) var(--in-bottom) var(--in-left); background: var(--ground); color: var(--ink); overflow: clip; }
  .frame.writing { padding-bottom: 0; } /* there is the keyboard */
  .frame.rail { flex-direction: row; }
  @media (min-width: 760px) { .frame { --side: var(--size-sideWide); } }
  .middle { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  main { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; overflow: clip; outline: none; }
  .skip { position: absolute; z-index: 5; inset-block-start: -80px; inset-inline-start: var(--s2); padding: var(--s3) var(--s4); background: var(--ink); color: var(--ground); }
  .skip:focus { inset-block-start: max(var(--s2), var(--in-top)); }
  /* While one writes on a phone, what is left above the keyboard belongs to the conversation or the terminal. */
  .writing :global(:is(nav.bar, .leaf-head, .of-place, nav.strip, .offers)) { display: none; }
  .frame:not(.rail) :global(.xterm-helper-textarea) { font-size: 16px; }

  .toast { position: fixed; z-index: 1400; bottom: calc(76px + var(--in-bottom)); left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: var(--s3); width: max-content; max-width: calc(100vw - 2rem); box-sizing: border-box; padding: var(--s3) var(--s4); background: var(--ink); color: var(--ground); font-size: var(--small); font-weight: var(--w-strong); }
  @media (min-width: 960px) { .toast { bottom: max(var(--s4), var(--in-bottom)); } }

  .alone { position: fixed; inset: 0; box-sizing: border-box; display: grid; place-content: center; justify-items: center; gap: var(--s3); padding: max(var(--s4), var(--in-top)) max(var(--s4), var(--in-right)) max(var(--s4), var(--in-bottom)) max(var(--s4), var(--in-left)); background: var(--ground); color: var(--ink); overflow-y: auto; }
  .alone p { margin: 0; color: var(--soft); }
  .brand { font-size: 1.375rem; font-weight: var(--w-head); }
  form { display: grid; gap: var(--s3); width: 100%; }
  textarea { box-sizing: border-box; width: 100%; padding: var(--s3); border: 1px solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: var(--small) var(--code); resize: vertical; }
  form .wrong { color: var(--red); font-weight: var(--w-strong); }
  :is(.alone, .toast) button { min-height: var(--size-tap); padding: 0 var(--s4); border: 2px solid currentColor; background: none; color: inherit; font: inherit; font-weight: var(--w-strong); cursor: pointer; }
</style>
