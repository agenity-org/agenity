<!--
  Dashboardws: the page (docs/adr/0034, 0064). It holds the frame: the names at the left, or below on a phone, at the top the projects and the
  person, the page that the address names (frame/Page), the field at its bottom, and the conversation beside it once one is begun. The address is the only thing that knows where one is
  (lib/here.svelte.js). What the daemon says comes from lib/live.svelte.js.

  Ctrl+1 to 5 goes to a page, Escape closes what lies over the page, the topmost first.
-->
<script>
  import { onMount, tick } from 'svelte';
  import TicketSheet from '../board/TicketSheet.svelte';
  import PastBar from '../state/PastBar.svelte';
  import ScoreSheet from '../state/ScoreSheet.svelte';
  import Notices from '../inbox/Notices.svelte';
  import NotSent from './NotSent.svelte';
  import WsAloud from './WsAloud.svelte';
  import Door from '../../frame/Door.svelte';
  import Button from '../../parts/Button.svelte';
  import WsClosed from './WsClosed.svelte';
  import WsComeIn from './WsComeIn.svelte';
  import WsPlan from './WsPlan.svelte';
  import WsProjects from './WsProjects.svelte';
  import WsTopLine from './WsTopLine.svelte';
  import Beside from '../../frame/Beside.svelte';
  import Dialogs from '../../frame/Dialogs.svelte';
  import Field, { hasField } from '../../frame/Field.svelte';
  import Later from '../../frame/Later.svelte';
  import Names from '../../frame/Names.svelte';
  import Page from '../../frame/Page.svelte';
  import Top from '../../frame/Top.svelte';
  import { closeAll, does, newWork, added, showTicket, withOthers } from '../../frame/does.svelte.js';
  import { beside, leads, showTalk } from '../../frame/leads.svelte.js';
  import { fetchAll } from '../../frame/pieces.svelte.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { appear } from '../../lib/appearance.svelte.js';
  import { calledOf, chatOf, forYou, goesWith, itself, oneNeedsYou, unread } from '../../lib/chats.svelte.js';
  import { away, followAddress, go, here, to } from '../../lib/here.svelte.js';
  import Sheet from '../../parts/Sheet.svelte';
  import { overThePage } from '../../parts/over.svelte.js';
  import { cameIn, live, refresh, signedIn, signIn, startLive, stays } from '../../lib/live.svelte.js';
  import { choose, keeps, project, projectName } from '../../lib/project.svelte.js';
  import { PLACES } from '../../lib/address.js';
  import { says } from '../../lib/says.svelte.js';
  import { stepOfAddress } from '../../lib/setup.js';
  import { follow, seesField, size } from '../../lib/size.svelte.js';
  import { closeTicket, ticket } from '../../lib/ticket.svelte.js';
  import { w } from '../../words/index.js';
  const f = w.frame;
  $effect(() => { if (size.keyboard) tick().then(() => { const at = document.activeElement; if (at?.closest('.page')) at.scrollIntoView({ block: 'nearest' }); }); });

  leads();
  let setsUp = $state(false); // nobody has set Agenity up yet
  // Without agents a place that is about them says how to begin. Agenity itself is there to speak with also then.
  const nobody = $derived(live.none), begins = $derived(nobody && !itself());
  // What was said aloud and did not go out waits in the conversation too.
  const fresh = $derived(unread() + (aloud.boxes.length ? 0 : aloud.lines.filter((l) => l.close).length + aloud.said.filter((s) => s.unsent).length) > 0);

  // What Agents shows in red.
  const calls = $derived(oneNeedsYou());

  const atRoom = $derived(here.under.place === 'agents' && here.tab === 'room');
  const ofProject = $derived(!!PLACES[here.under.place].one || atRoom);
  // A project that the address does not name is written into it where the place is about one, so that it can be sent.
  // The room of a team in which nobody is any more can still be read.
  const isRoom = $derived(atRoom && live.teams.some((t) => (t.name || t) === here.project));
  $effect(() => { if (live.known && project.now && here.project !== project.now && ofProject && !isRoom && !ticket.now) choose(project.now, { replace: true }); });
  // Before the conversation is drawn: one that is drawn has been read.
  const whose = $derived(here.under.place === 'agents' && !atRoom ? here.under.part : ''); // the one that the page is about
  const about = $derived(isRoom ? here.project : ofProject ? project.now : whose ? live.sessions.find((s) => s.name === whose)?.team || '' : here.project);
  const talks = $derived(here.under.place === 'agents' && here.tab === 'chat' && !whose);
  $effect.pre(() => { if (beside() || hasField() || talks) goesWith(about); });
  $effect(() => { if (here.project) keeps(here.project); });
  // A reload in the middle of the setup goes on there, also over the agents that there are.
  $effect(() => { if (live.sessions.length && stepOfAddress() && here.place !== 'new') newWork(); });

  // Who opens the page without an address while nobody else is there, or has just set Agenity up, speaks with Agenity itself: Home would be empty.
  let nowhere = $state(false), wasSetUp = false;
  $effect(() => { if (setsUp) wasSetUp = true; else if (wasSetUp && itself()) { wasSetUp = false; nowhere = true; } });
  $effect(() => {
    if (!nowhere || !live.known || setsUp) return;
    if (live.sessions.length || here.place !== 'home') nowhere = false;
    else if (itself()) { nowhere = false; go(to('agents', 'chat', itself().name), { replace: true }); }
  });

  // On a phone these have a line of their own at the top, with the way back in it.
  const ownHead = $derived(here.under.place === 'watch' || (!!whose && here.tab === 'terminal'));

  // The name of the page says where one is, and whoever does not see it hears it.
  const where = $derived(atRoom ? f.room : chatOf(whose) ? calledOf(whose, true) : here.under.place === 'watch' ? f.sideBySide : f[here.under.place]);
  $effect(() => { document.title = (forYou() ? `(${forYou()}) ` : '') + [where, (ofProject ? project.now : here.project) && projectName(ofProject ? project.now : here.project), f.agenity].filter(Boolean).join(' · '); });
  // The icon of an installed page has the number too: how many questions wait for this person.
  $effect(() => { (forYou() ? navigator.setAppBadge?.(forYou()) : navigator.clearAppBadge?.())?.catch(() => {}); });

  let main = $state(), opened = false;
  // Who came by something that is gone with the place before begins at the top of the new one.
  $effect(() => { here.under; if (opened && main && (document.activeElement === document.body || !document.activeElement)) main.focus({ preventScroll: true }); opened = true; });

  function onKey(e) {
    const inTerminal = !!e.target?.closest?.('.xterm'); // there it is a key of the program
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && !inTerminal && e.key >= '1' && e.key <= '5') { e.preventDefault(); go(to(['home', 'inbox', 'agents', 'board', 'library'][e.key - 1])); return; }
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

  // The conversation with the lead goes on beside the page, or in Agents.
  async function onLeadStarted(name, team) {
    await refresh();
    if (team) choose(team, { replace: true }); // Agenity itself is in none: the page stays with its own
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
    {#if size.rail}<Names forYou={forYou()} {fresh} {calls} bare={begins && setsUp} />{/if}
    <div class="middle">
      {#if size.rail || !ownHead}<Top bare={begins && setsUp} />{/if}
      <PastBar />
      <WsTopLine silent={live.silent} since={live.since} sessions={live.sessions} memoryLow={live.memoryLow} onchanged={refresh} />
      <NotSent />
      <WsPlan sessions={live.sessions} {about} onchanged={refresh} />
      <WsProjects sessions={live.sessions} teams={live.teams} bind:open={() => does.others, withOthers} onstarted={onLeadStarted} />
      <main id="content" tabindex="-1" bind:this={main} data-place={here.under.place}>
        <Page {nobody} bind:asks={setsUp} onstarted={onLeadStarted} />
      </main>
      {#if hasField()}<Field />{/if}
      <WsAloud field={hasField()} />
    </div>
    {#if beside()}<Beside />{/if}
    {#if !size.rail}<Names phone forYou={forYou()} {fresh} {calls} bare={begins && setsUp} />{/if}
  </div>
  <p class="heard" aria-live="polite">{where}</p>
  <Notices />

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
  .writing :global(:is(nav.bar, header.top, .leaf-head, .of-place, .page.flush > .in > header, .offers)) { display: none; }
  .frame:not(.rail) :global(.xterm-helper-textarea) { font-size: 16px; }

  .toast { position: fixed; z-index: 1400; bottom: calc(76px + var(--in-bottom)); left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: var(--s3); width: max-content; max-width: calc(100vw - 2rem); box-sizing: border-box; padding: var(--s3) var(--s4); border-radius: var(--round); background: var(--ink); color: var(--ground); font-size: var(--small); font-weight: var(--w-strong); }
  @media (max-width: 719px) { .toast { bottom: calc(140px + var(--in-bottom)); } }

  .alone { position: fixed; inset: 0; box-sizing: border-box; display: grid; place-content: center; justify-items: center; gap: var(--s3); padding: max(var(--s4), var(--in-top)) max(var(--s4), var(--in-right)) max(var(--s4), var(--in-bottom)) max(var(--s4), var(--in-left)); background: var(--ground); color: var(--ink); overflow-y: auto; }
  .alone p { margin: 0; color: var(--soft); }
  .brand { font-size: 1.375rem; font-weight: var(--w-head); }
  form { display: grid; gap: var(--s3); width: 100%; }
  textarea { box-sizing: border-box; width: 100%; padding: var(--s3); border: 1px solid var(--edge); border-radius: var(--round); background: var(--ground); color: var(--ink); font: var(--small) var(--code); resize: vertical; }
  form .wrong { color: var(--red); font-weight: var(--w-strong); }
  :is(.alone, .toast) button { min-height: var(--size-tap); padding: 0 var(--s4); border: 1px solid currentColor; border-radius: var(--round); background: none; color: inherit; font: inherit; font-weight: var(--w-strong); cursor: pointer; }
</style>
