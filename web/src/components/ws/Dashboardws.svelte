<!--
  Dashboardws: the page. On the left (on a phone: below) the bar with the views, beside it the view that is open.

  A view is a named tree of panes that the person can change: split, resize, collapse, close, save as an
  arrangement. The views, their order and the one that is open stay in this browser (localStorage).
  Chat, Project, Team room and Board are for every day; Agents, Terminal and Changes stand behind a line.
  Ctrl+1 to 9 goes to a view, Ctrl+` to the next one, Escape closes what is open, the topmost first.

  The page asks the daemon for the agents and hears news over /api/v1/events/stream; the panes get both from here.
-->
<script>
  import { onMount, tick } from 'svelte';
  import '@xterm/xterm/css/xterm.css';
  import WsPane from './WsPane.svelte';
  import WsRail from './WsRail.svelte';
  import Icon from '../Icon.svelte';
  import PhoneTabs from './PhoneTabs.svelte';
  import PastBar from '../state/PastBar.svelte';
  import TicketSheet from '../board/TicketSheet.svelte';
  import { closeTicket, ticket } from '../../lib/ticket.svelte.js';
  import WsTopLine from './WsTopLine.svelte';
  import WsPlan from './WsPlan.svelte';
  import WsComeIn from './WsComeIn.svelte';
  import WsClosed from './WsClosed.svelte';
  import WsAloud from './WsAloud.svelte';
  import WsItself from './WsItself.svelte';
  import WsItselfModel from './WsItselfModel.svelte';
  import ContinueWith from './ContinueWith.svelte';
  import { askOnto, asksOnto, canContinue } from '../../lib/continue.svelte.js';
  import { ITSELF, askModel, asksModel, isItself, seenItself } from '../../lib/itself.svelte.js';
  import Begin from '../setup/Begin.svelte';
  import { stepOfAddress } from '../../lib/setup.js';
  import WsSettings from './WsSettings.svelte';
  import WsProjects from './WsProjects.svelte';
  import AgentSettings from '../v08/AgentSettings.svelte';
  import TeamSettings from '../v08/TeamSettings.svelte';
  import AddAgent from './AddAgent.svelte';
  import { agentIdentity } from '../../lib/agentIdentity.js';
  import * as T from './layoutWs.js';
  import AskFirst from './AskFirst.svelte';
  import { lifecycle, question, callAgent, doing, done, keyboardTo } from '../../lib/lifecycle.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { choose, forYou, itself, loadChats, page, unread } from '../../lib/chats.svelte.js';
  import { cameIn, hasSession, live, refresh, signedIn, signIn, signOut, startLive, stays } from '../../lib/live.svelte.js';
  import { appear, appearance, applyFont, applyTheme, toggleTheme } from '../../lib/appearance.svelte.js';
  import { flash, says } from '../../lib/says.svelte.js';
  import { follow, seesField, size } from '../../lib/size.svelte.js';
  import { makeDesks } from './desks.svelte.js';

  const desks = makeDesks();
  const { selectAgent } = desks;
  let activeWs = $derived(desks.active);

  // ---- chrome / overlays ----
  let showSettings = $state(''); // the section with which they open, '' when they are closed
  let showProjects = $state(false);
  let setsUp = $state(false); // nobody has set Agenity up yet
  let showStart = $state(false); // the conversation with a new lead, over the panes
  let addTo = $state('');              // the team that gets one more agent, '' = none
  let menuOpen = $state(false);  // the one of the bar
  let smallRail = $state((() => { try { return localStorage.getItem('ws-rail') === 'small'; } catch { return false; } })());

  // ---- agent / team editors (reused v08, opened from context menus) ----
  let editAgent = $state(null);        // session object | null
  let editTeam = $state(null);         // team object | null
  let editTeamDelete = $state(false);  // its window opens on the question "delete?"

  let ctxMenu = $state(null);          // { x, y, items:[{label, danger?, onpick}] } | null

  // What was said aloud and did not go out waits in the Chat too.
  const fresh = $derived(unread() + (aloud.boxes.length ? 0 : aloud.lines.filter((l) => l.close).length + aloud.said.filter((s) => s.unsent).length) > 0);
  const having = (pane) => desks.list.filter((w) => T.hasPane(w, pane)).map((w) => w.id);
  // The number stands at Home, or at the Chat for a person who has taken Home away.
  const news = $derived(forYou() ? Object.fromEntries((having('home').length ? having('home') : having('chat')).map((id) => [id, forYou()])) : {});
  // The tab of the browser and the icon of an installed page say it too.
  let plainTitle = '';
  $effect(() => {
    plainTitle ||= document.title;
    document.title = forYou() ? `(${forYou()}) ${plainTitle}` : plainTitle;
    (forYou() ? navigator.setAppBadge?.(forYou()) : navigator.clearAppBadge?.())?.catch(() => {});
  });

  function toggleMenu(e) {
    e.stopPropagation();
    const opens = !menuOpen;
    closeAllMenus();
    menuOpen = opens;
    if (opens) { desks.cancelSaveView(); desks.loadNames(); }
  }

  // ---------------- agent / team editors (reuse v08 modals) ----------------
  function openAgentSettings(name) {
    const s = live.sessions.find((x) => x.name === name);
    if (!s) { flash(`No session “${name}”`); return; }
    closeAllMenus();
    editTeam = null;
    editAgent = s;
  }
  // addAgentTo opens the sheet for one more agent in a team.
  function addAgentTo(teamName) {
    closeAllMenus();
    editTeam = null;
    addTo = teamName;
  }
  function openTeamSettings(teamName, askDelete = false) {
    const t = live.teams.find((x) => (x.name || x) === teamName) || { name: teamName, topology: 'hub' };
    closeAllMenus();
    editAgent = null;
    editTeamDelete = askDelete;
    editTeam = t;
  }
  let editTeamMembers = $derived(
    editTeam ? live.memberships.filter((m) => (m.team || m.team_name) === editTeam.name) : []
  );

  // ---------------- context menus (#6) ----------------
  function openWsMenu(w, x, y) {
    closeAllMenus();
    const idx = desks.list.findIndex((x2) => x2.id === w.id);
    ctxMenu = {
      x, y,
      items: [
        { label: 'Rename', onpick: () => desks.startRename(w.id) },
        { label: 'Duplicate', onpick: () => desks.duplicate(w.id) },
        { label: 'Move up', disabled: idx <= 0, onpick: () => desks.move(w.id, -1) },
        { label: 'Move down', disabled: idx >= desks.list.length - 1, onpick: () => desks.move(w.id, 1) },
        { label: 'Add a pane', onpick: () => { desks.select(w.id); desks.onSplit(T.leaves(w.layout)[0].id, 'h'); } },
        { label: 'Delete', danger: true, disabled: desks.list.length <= 1, onpick: () => desks.remove(w.id) },
      ],
    };
  }
  function openPaneMenu(leafId, x, y) {
    closeAllMenus();
    desks.setFocusedLeaf(leafId);
    const isMax = desks.maximizedLeaf === leafId;
    const canCollapse = !!T.parentOf(desks.layout(), leafId);
    const canClose = T.countLeaves(desks.layout()) > 1;
    ctxMenu = {
      x, y,
      items: [
        { label: 'Split right', onpick: () => desks.onSplit(leafId, 'h') },
        { label: 'Split down', onpick: () => desks.onSplit(leafId, 'v') },
        { label: canCollapse ? 'Collapse / expand' : 'Collapse (needs a split)', disabled: !canCollapse, onpick: () => desks.onCollapseLeaf(leafId) },
        { label: isMax ? 'Restore pane' : 'Maximize pane', onpick: () => desks.onMaximizeLeaf(leafId) },
        { label: 'Close pane', danger: true, disabled: !canClose, onpick: () => desks.onCloseLeaf(leafId) },
      ],
    };
  }
  // Right-click an AGENT row (in any Sessions pane): what can be done with the agent,
  // the same as in its Details (lib/lifecycle.js), and its settings.
  let asking = $state(null);    // { title, text, yes, danger?, onyes }: a question that stands open

  async function agentLifecycle(name, kind, anyway = false) {
    if (kind !== 'stop' && kind !== 'delete') keyboardTo(name);
    flash(doing(kind, name), { stays: true });
    const ask = (q) => { asking = { ...q, onyes: () => { asking = null; agentLifecycle(name, kind, true); } }; };
    flash((await callAgent(name, kind, { anyway, ask })) || done(kind, name));
    refresh();
  }

  // Agenity itself cannot be stopped or deleted here: the person would have nobody to speak with.
  function openItselfMenu(x, y) {
    ctxMenu = {
      x, y,
      items: [
        { label: 'Open the terminal', onpick: () => selectAgent(ITSELF) },
        { label: 'Open the chat', onpick: () => page.showsChat(ITSELF) },
        { label: 'Change the model', onpick: () => askModel() },
        { label: 'Start again', disabled: seenItself()?.paid, onpick: () => agentLifecycle(ITSELF, 'restart') },
      ],
    };
  }
  function openAgentMenu(name, x, y) {
    closeAllMenus();
    if (isItself(name)) { openItselfMenu(x, y); return; }
    const s = live.sessions.find((x2) => x2.name === name);
    const pick = (kind) => {
      const q = question(kind, s);
      if (q) asking = { ...q, onyes: () => { asking = null; agentLifecycle(name, kind); } };
      else agentLifecycle(name, kind);
    };
    ctxMenu = {
      x, y,
      items: [
        { label: 'Continue with …', disabled: !canContinue(s), onpick: () => askOnto(name) },
        ...lifecycle(s).map((it) => ({ ...it, onpick: () => pick(it.kind) })),
        { label: 'Agent settings', onpick: () => openAgentSettings(name) },
        ...(s?.team ? [{ label: 'Team settings', onpick: () => openTeamSettings(s.team) }] : []),
      ],
    };
  }
  // Right-click a TEAM label (in any Sessions pane) → Team settings (#11).
  function openTeamMenu(teamName, x, y) {
    closeAllMenus();
    ctxMenu = {
      x, y,
      items: [
        { label: 'Add an agent', onpick: () => addAgentTo(teamName) },
        { label: 'Team settings', onpick: () => openTeamSettings(teamName) },
        ...(teamName !== 'default' && live.teams.some((t) => (t.name || t) === teamName)
          ? [{ label: 'Delete team', danger: true, onpick: () => openTeamSettings(teamName, true) }] : []),
      ],
    };
  }
  function pickCtx(item) {
    if (item.disabled) return;
    ctxMenu = null;
    item.onpick();
  }
  function closeAllMenus() { menuOpen = false; ctxMenu = null; }

  // What lies over the page scrolls by itself: there the field comes back into sight.
  $effect(() => {
    if (size.fit || size.keyboard) tick().then(() => { const field = document.activeElement; if (field?.matches('.wizard-overlay :is(input, textarea)')) field.scrollIntoView({ block: 'center' }); });
  });

  // ---------------- keyboard (#switch + #6) ----------------
  function onKey(e) {
    // Workspace switching shortcuts (Ctrl, not when typing in an input).
    const typing = e.target && /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName || '') || e.target?.isContentEditable;
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !typing) {
      if (e.key >= '1' && e.key <= '9') { e.preventDefault(); desks.selectByIndex(Number(e.key) - 1); return; }
      if (e.key === '`') { e.preventDefault(); desks.cycle(1); return; }
      if (e.key === 'Tab') { e.preventDefault(); desks.cycle(e.shiftKey ? -1 : 1); return; }
    }
    // #5 — Ctrl+Alt+Arrow moves focus to the SPATIAL neighbour pane in that
    // direction within the active workspace. Distinct keychord from the
    // Ctrl+1..9 / Ctrl+` workspace switching above (those exclude Alt).
    if ((e.ctrlKey || e.metaKey) && e.altKey && !typing) {
      const dir = { ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down' }[e.key];
      if (dir) { e.preventDefault(); desks.focusNeighborPane(dir); return; }
    }
    if (e.key !== 'Escape') return;
    // ESC priority order: menus → modals → rename → maximize.
    if (ctxMenu) { ctxMenu = null; return; }
    if (editAgent) { editAgent = null; return; }
    if (editTeam) { editTeam = null; return; }
    if (addTo) { onAdded(); return; }
    if (showStart) { showStart = false; return; }
    if (showSettings) { showSettings = ''; return; }
    if (desks.saving) { desks.cancelSaveView(); return; }
    if (menuOpen) { closeAllMenus(); return; }
    if (aloud.speaks) { aloud.quiet(); return; }
    if (desks.renaming) { desks.cancelRename(); return; }
    if (desks.maximizedLeaf) { desks.setMaxLeaf(''); return; }
  }
  // Any click reaching the window closes the open popups. The toggle buttons +
  // the items inside the menus all stopPropagation, so a click that bubbles
  // this far is necessarily OUTSIDE them → dismiss the context menu AND the
  // user / overflow menus (ESC is handled separately in onKey).
  function onGlobalClick() {
    if (ctxMenu) ctxMenu = null;
    // Don't auto-close the Views menu while its inline save-name input is
    // active (clicks inside it stopPropagation, but a focus/blur shouldn't
    // wipe a half-typed name); only the menu's own controls close it.
    if (menuOpen && !desks.saving) menuOpen = false;
  }

  // Without agents the panes for them are empty: then the page says how to begin.
  // Agenity itself is there to speak with also then.
  let nobody = $derived(live.none && !!activeWs && !(seenItself() && desks.showsItself(activeWs.layout)) && !(itself() && T.leaves(activeWs.layout).every((l) => ['home', 'chat'].includes(l.widget)))
    && T.leaves(activeWs.layout).some((l) => ['home', 'chat', 'terminal', 'transcript', 'changes'].includes(l.widget)));
  // A reload in the middle of the setup goes on there, also over the agents that there are.
  $effect(() => { if (live.sessions.length && !nobody && stepOfAddress()) showStart = true; });
  onMount(() => {
    const ends = [appear(), startLive(() => {
      // From a sign-in at a Git server that began in the settings (lib/git.js).
      const url = new URL(location.href);
      if (url.searchParams.get('settings') === 'accounts') { showSettings = 'accounts'; url.searchParams.delete('settings'); history.replaceState(null, '', url.toString()); }
      ends.push(follow());
      desks.begin();
      window.addEventListener('keydown', onKey);
      window.addEventListener('click', onGlobalClick);
    }), () => { window.removeEventListener('keydown', onKey); window.removeEventListener('click', onGlobalClick); }];
    return () => ends.forEach((end) => end());
  });

  let loginInput = $state('');
  let leaves = $state(false); // the menu asks whether they really want to sign out
  async function doLogin() {
    if (!(await signIn(loginInput.trim()))) return;
    loginInput = '';
    desks.signedInNow();
  }

  // name: the agent that was started. A phone shows it at once, a desktop has its pane.
  function onAdded(name = '') { addTo = ''; desks.showsFirst(name); refresh(); }
  // The conversation with the lead goes on in the Chat.
  async function onLeadStarted(name, team) {
    await refresh();
    showStart = false;
    try { localStorage.setItem('ws-talk-team', team); } catch {} // the Team room opens on it too
    window.dispatchEvent(new CustomEvent('agenity-talk-team', { detail: team }));
    choose(name);
    if (!desks.showChat()) desks.showsFirst(name);
  }
</script>

<div class="ws-root" class:narrow={size.narrow} class:tight={size.tight} class:writing={size.writes} style={size.fit} onfocusin={seesField}>
  {#if live.takesToken === null}
    <div class="boot">
      <span class="first-mark"><i><Icon name="wave" size={18} /></i>Agenity</span>
      {#if live.waits}<p role="status">{live.waits}</p><button class="again" onclick={() => location.reload()}>Load again</button>{/if}
    </div>
  {:else if live.comesIn}
    <WsComeIn link={live.comesIn} inside={signedIn()} oncame={cameIn} onstay={stays} />
  {:else if live.closed}
    <WsClosed {...live.closed} />
  {:else if live.needLogin}
    <div class="login">
      <div class="login-card">
        <div class="first-mark"><i><Icon name="wave" size={18} /></i>Agenity</div>
        <h1>Welcome back</h1>
        <p>Paste the sign-in token. It is in the file <code>auth.printed</code>; Agenity says at each start where that is. Did somebody let you in? Then ask them for a new link.</p>
        <textarea bind:value={loginInput} rows="3" placeholder="eyJhbGc…" spellcheck="false" autocomplete="off"></textarea>
        {#if live.loginError}<div class="login-err">{live.loginError}</div>{/if}
        <button class="login-btn" onclick={doLogin}>Enter</button>
      </div>
    </div>
  {:else}
    {#snippet menu(others)}
      <div class="user-menu" role="menu" tabindex="-1" onclick={(e) => { if (desks.saving || leaves) e.stopPropagation(); }} onkeydown={() => {}}>
        {#each others as w (w.id)}<button class="um-item" class:now={w.id === desks.activeId} role="menuitem" onclick={() => desks.select(w.id)}><Icon name={T.kindOf(w)} />{w.name}</button>{/each}
        {#if size.tight}
          <div class="um-sep"></div>
          <button class="um-item" role="menuitem" onclick={() => (showStart = true)}><Icon name="plus" />New work</button>
          <button class="um-item" role="menuitem" onclick={() => (showSettings = 'appearance')}><Icon name="settings" />Settings</button>
        {/if}
        <button class="um-item" role="menuitem" onclick={() => (showProjects = true)}><Icon name="agents" />Projects with others</button>
        <button class="um-item" role="menuitem" onclick={toggleTheme}><Icon name={appearance.theme === 'dark' ? 'sun' : 'moon'} />{appearance.theme === 'dark' ? 'Light' : 'Dark'} theme</button>
        <div class="um-sep"></div>
        <div class="um-head">Arrangements</div>
        {#each desks.saved as v (v)}
          <div class="view-row">
            <button class="um-item view-load" role="menuitem" disabled={desks.busy} onclick={() => desks.loadSavedView(v)} title={`Load “${v}”`}><Icon name="view" />{v}</button>
            <button
              class="view-star" class:is-default={desks.opensWith === v} type="button" aria-pressed={desks.opensWith === v}
              title={desks.opensWith === v ? 'Agenity opens with it. Press to end that.' : 'Open Agenity with it'}
              aria-label={desks.opensWith === v ? `No longer open with ${v}` : `Open with ${v}`}
              onclick={(e) => { e.stopPropagation(); desks.setDefaultView(v); }}
            ><Icon name="star" size={16} /></button>
          </div>
        {/each}
        {#if desks.saving}
          <div class="view-save-row">
            <input
              class="view-save-input" type="text" placeholder="Name" aria-label="Name of the arrangement" bind:value={desks.saveName}
              onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); desks.commitSaveView(); } else if (e.key === 'Escape') { e.preventDefault(); desks.cancelSaveView(); } }}
            />
            <button class="view-save-go" type="button" disabled={desks.busy} onclick={desks.commitSaveView}>Save</button>
          </div>
        {:else}
          <button class="um-item" role="menuitem" onclick={(e) => { e.stopPropagation(); desks.beginSaveView(); }}><Icon name="plus" />Save this one</button>
        {/if}
        <button class="um-item" role="menuitem" onclick={desks.usualViews}><Icon name="reload" />The usual views</button>
        {#if live.takesToken}<div class="um-sep"></div>
          {#if leaves}<p class="um-says">You need a new link to come in again.</p>
            <button class="um-item danger" role="menuitem" onclick={() => { menuOpen = leaves = false; signOut(); }}><Icon name="out" />Sign out all the same</button>
            <button class="um-item" role="menuitem" onclick={() => (leaves = false)}><Icon name="back" />Stay</button>
          {:else}<button class="um-item danger" role="menuitem" onclick={(e) => { if (hasSession()) { e.stopPropagation(); leaves = true; } else { menuOpen = false; signOut(); } }}><Icon name="out" />Sign out</button>{/if}
        {/if}
        {#if live.version}<div class="um-foot">Agenity {live.version}</div>{/if}
      </div>
    {/snippet}
    {#snippet rail()}
      <WsRail
        workspaces={desks.list}
        {news} fresh={fresh ? Object.fromEntries(having('chat').map((id) => [id, true])) : {}}
        activeId={desks.activeId} renamingId={desks.renaming} bind:renameVal={desks.newName}
        phone={size.tight} small={!size.tight && (size.narrow || smallRail)} canGrow={!size.narrow}
        bare={nobody && setsUp && !itself()} {menuOpen} {menu}
        onselect={desks.select}
        onadd={desks.add}
        onnew={() => (showStart = true)}
        onsettings={() => (showSettings = 'appearance')}
        onmenu={toggleMenu}
        onsmall={() => { smallRail = !smallRail; try { localStorage.setItem('ws-rail', smallRail ? 'small' : ''); } catch {} }}
        onstartrename={desks.startRename}
        oncommitrename={desks.commitRename}
        oncancelrename={desks.cancelRename}
        onreorder={desks.reorder}
        onctxmenu={openWsMenu}
      />
    {/snippet}
    {#if !size.tight}{@render rail()}{/if}
    <div class="page">
    <PastBar />
    <WsTopLine silent={live.silent} sessions={live.sessions} memoryLow={live.memoryLow} onchanged={refresh} />
    <WsPlan sessions={live.sessions} onchanged={refresh} />
    <WsProjects sessions={live.sessions} teams={live.teams} bind:open={showProjects} onstarted={onLeadStarted} />

    <!-- ===================== BODY — ONE GENERIC SPLIT-TREE ===================== -->
    <!-- No fixed roster/inspector regions. The whole desktop is a single
         recursive tree of generic, resizable, content-changeable panes. -->
    <main class="center">
      <div class="canvas-body">
        {#if nobody}
          {#if !setsUp && (T.hasPane(activeWs, 'sessions') || T.hasPane(activeWs, 'terminal'))}<div class="above"><WsItself onpick={selectAgent} onmenu={openAgentMenu} /></div>{/if}
          {#if !showStart}<Begin sessions={live.sessions} onstarted={onLeadStarted} bind:asks={setsUp} />{/if}
        {:else if desks.phoneLeaf}
          {#if desks.phoneLeaf.widget !== 'chat' || T.leaves(activeWs.layout).length > 1}<PhoneTabs layout={activeWs.layout} activeLeafId={desks.phoneLeaf.id} roster={seenItself() ? [ITSELF, ...desks.roster] : desks.roster} onpane={desks.phonePane} onagent={selectAgent} />{/if}
        {:else if desks.selector}
          <!-- More agents than panes: a click shows one that has none. -->
          <div class="agent-selector" role="toolbar" aria-label="Choose which agents fill the terminal panes" data-testid="ws-agent-selector">
            <span class="as-lede">{desks.visible.length} of {desks.roster.length} agents have a pane. Click a name to see it.</span>
            <div class="as-chips">
              {#each desks.roster as name (name)}
                {@const on = desks.visible.includes(name)}
                {@const id = agentIdentity(name)}
                <button
                  class="as-chip {on ? 'on' : ''}"
                  aria-pressed={on}
                  data-testid="ws-agent-chip"
                  data-agent={name}
                  data-on={on}
                  title={on ? name : `${name} has no pane now. Click to show it.`}
                  onclick={() => selectAgent(name)}
                >
                  <span class="as-dot" style={`background:${id.color}`}></span>
                  <span class="as-name">{name}</span>
                </button>
              {/each}
            </div>
          </div>
        {/if}
        {#if activeWs && !nobody}
          {#key activeWs.id + '/' + live.rebuilds + '/' + (desks.phoneLeaf?.id || '')}
            <div class="stage-grid">
              <WsPane
                node={desks.phoneLeaf ? desks.phoneLeaf : desks.maximizedLeaf && T.findLeaf(activeWs.layout, desks.maximizedLeaf) ? T.findLeaf(activeWs.layout, desks.maximizedLeaf) : activeWs.layout}
                sessions={live.shown} teams={live.teams} memberships={live.memberships} events={live.events} peers={desks.peers} tasks={desks.tasks} focusedSession={desks.focusedSession} selectedAgent={desks.selected} refused={live.refused}
                focusedLeafId={desks.focusedLeaf}
                onfocusleaf={desks.onFocusLeaf}
                onsetratio={desks.onSetRatio}
                onsetfixed={desks.onSetFixed}
                onsetagent={desks.onSetAgent}
                onsetwidget={desks.onSetWidget}
                onleafctxmenu={openPaneMenu}
                onpickagent={selectAgent}
                onopenagentnew={desks.openAgentInNewPane}
                onagentctxmenu={openAgentMenu}
                onteamctxmenu={openTeamMenu}
                canClose={T.countLeaves(activeWs.layout) > 1}
              />
            </div>
          {/key}
        {/if}
      </div>
    </main>
    <WsAloud />
    </div>
    {#if size.tight}{@render rail()}{/if}

    <!-- ===================== CONTEXT MENU ===================== -->
    {#if ctxMenu}
      <div class="ctx-menu" role="menu" style={`left:min(${ctxMenu.x}px, calc(100vw - 13rem)); top:min(${ctxMenu.y}px, calc(100vh - ${ctxMenu.items.length * 2.4 + 1}rem))`}>
        {#each ctxMenu.items as it}
          <button class="ctx-item {it.danger ? 'danger' : ''}" role="menuitem" disabled={it.disabled} onclick={(e) => { e.stopPropagation(); pickCtx(it); }}>{it.label}</button>
        {/each}
      </div>
    {/if}

    {#if ticket.now}{#key `${ticket.now.project} ${ticket.now.number}`}<TicketSheet {...ticket.now} title={ticket.title} onclose={closeTicket} />{/key}{/if}
    {#if asking}<AskFirst {...asking} onno={() => (asking = null)} />{/if}
    {#if asksOnto() && live.sessions.some((s) => s.name === asksOnto())}
      <ContinueWith session={live.sessions.find((s) => s.name === asksOnto())} onclose={(words) => { askOnto(); if (words) { flash(words); refresh(); } }} />
    {/if}
    {#if asksModel()}<WsItselfModel onclose={(words) => { askModel(false); if (words) { flash(words); refresh(); loadChats(); } }} />{/if}

    {#if live.refused || says.now}
      <div class="toast" role="status">
        <span>{live.refused || says.now}</span>
        <!-- A page on the home screen of a phone has no button of the browser to load it again. -->
        {#if live.refused}<button class="again" onclick={() => location.reload()}>Load again</button>{/if}
      </div>
    {/if}

    {#if showSettings}
      <WsSettings theme={appearance.theme} fontSize={appearance.size} teams={live.teams} version={live.version} team={desks.focusedSession?.team} ontheme={applyTheme} onfont={applyFont} begin={showSettings} onclose={() => (showSettings = '')} />
    {/if}

    {#if showStart}
      <div class="wizard-overlay" role="dialog" aria-label="New work" style={size.fit}>
        <Begin sessions={live.sessions} onstarted={onLeadStarted} onclose={() => (showStart = false)} />
      </div>
    {/if}
    {#if addTo}
      <div class="wizard-overlay" role="dialog" aria-label="Add an agent" style={size.fit}><AddAgent team={addTo} sessions={live.sessions} onclose={onAdded} /></div>
    {/if}

    <!-- #11 reuse v08 editors, opened from agent/team right-click menus -->
    {#if editAgent}
      <AgentSettings agent={editAgent} teams={live.teams} onClose={() => { editAgent = null; refresh(); }} />
    {/if}
    {#if editTeam}
      <TeamSettings team={editTeam} members={editTeamMembers} askDelete={editTeamDelete} onAddAgent={addAgentTo} onClose={() => (editTeam = null)} onChanged={refresh} />
    {/if}
  {/if}
</div>

<style>
  .ws-root {
    --ws-side-w: clamp(220px, 22vw, 300px);

    position: fixed; inset: 0;
    display: flex;
    background: var(--ground); overflow: hidden;
  }

  .page { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }

  /* #10 — user / overflow menus fully tokened so they match light AND dark. */
  .user-menu, .ctx-menu { position: absolute; z-index: 80; min-width: 11rem; background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 12px; padding: 0.35rem; box-shadow: var(--calm-shadow-lg); display: flex; flex-direction: column; gap: 0.1rem; }
  .user-menu .um-item, .ctx-menu .ctx-item { display: flex; align-items: center; gap: 0.6rem; padding: 0.5rem 0.6rem; border-radius: 8px; background: transparent; border: 0; color: var(--calm-fg); font: inherit; font-size: 0.86rem; text-align: left; cursor: pointer; width: 100%; }
  .user-menu .um-item:hover, .ctx-menu .ctx-item:hover:not(:disabled) { background: var(--calm-chip-hover); }
  .user-menu .um-item.danger, .ctx-menu .ctx-item.danger { color: var(--calm-danger); }
  .user-menu .um-item.danger:hover { background: var(--red-wash); }
  .um-sep { height: 1px; background: var(--calm-border); margin: 0.25rem 0.2rem; }
  .ctx-menu .ctx-item:disabled { opacity: 0.4; cursor: not-allowed; }

  .user-menu { bottom: calc(100% + 6px); left: 0; width: 15rem; max-height: 75vh; overflow-y: auto; }
  .um-item.now { background: color-mix(in srgb, var(--calm-accent) 14%, transparent); }
  .um-item :global(.icon) { color: var(--calm-fg-muted); }
  .um-item.danger :global(.icon) { color: inherit; }
  .um-says { margin: 0; padding: 0.35rem 0.6rem 0.2rem; font-size: 0.8rem; color: var(--calm-fg-muted); }
  .um-foot { padding: 0.45rem 0.6rem 0.25rem; font-size: 0.72rem; color: var(--calm-fg-muted); }
  .view-save-row { display: flex; align-items: center; gap: 0.35rem; padding: 0.25rem 0.3rem 0.4rem; }
  .view-save-input { flex: 1; min-width: 0; padding: 0.35rem 0.5rem; background: var(--calm-input); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 6px; font: inherit; font-size: 0.8rem; }
  .view-save-input:focus { outline: none; border-color: var(--calm-accent); }
  .view-save-go { flex: 0 0 auto; padding: 0.35rem 0.6rem; background: var(--calm-primary); color: var(--calm-on-primary); border: 0; border-radius: 6px; font-size: 0.78rem; font-weight: 700; cursor: pointer; }
  .view-save-go:hover:not(:disabled) { filter: brightness(1.06); }
  .view-save-go:disabled { opacity: 0.5; cursor: progress; }
  /* Saved-view row: load button + a star to mark the startup default (#3). */
  .view-row { display: flex; align-items: center; gap: 0.1rem; }
  .view-row .view-load { flex: 1; min-width: 0; }
  .view-star { flex: 0 0 auto; width: 28px; height: 28px; display: inline-flex; align-items: center; justify-content: center; background: transparent; border: 0; border-radius: 6px; color: var(--calm-fg-muted); cursor: pointer; font-size: 0.95rem; line-height: 1; }
  .view-star:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .view-star.is-default { color: var(--calm-accent); }
  .user-menu .um-item:disabled { opacity: 0.5; cursor: progress; }
  .um-head { font-size: 0.74rem; color: var(--calm-fg-muted); font-weight: 600; padding: 0.35rem 0.6rem 0.2rem; }

  /* ===================== BODY — ONE GENERIC TREE ===================== */
  .center { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .canvas-body { flex: 1; min-height: 0; min-width: 0; overflow: hidden; position: relative; background: var(--calm-bg); display: flex; flex-direction: column; }
  .above { flex: 0 0 auto; box-sizing: border-box; width: 100%; max-width: 42rem; margin: 1rem auto 0; padding: 0 1rem; }
  .stage-grid { flex: 1; width: 100%; min-height: 0; min-width: 0; }

  /* AUTO-SELECTOR (roster > 4): a compact strip above the ≤4-pane grid that
     lets the operator swap which agents fill the panes. Every agent reachable. */
  .agent-selector { flex: 0 0 auto; display: flex; align-items: center; gap: 0.4rem; padding: 0.3rem 0.4rem 0.4rem; min-width: 0; }
  .as-lede { flex: 0 0 auto; font-size: 0.7rem; font-weight: 600; color: var(--calm-fg-muted); padding: 0.1rem 0.4rem; border: 1px solid var(--calm-border); border-radius: 999px; white-space: nowrap; }
  .as-chips { display: flex; align-items: center; gap: 0.3rem; overflow-x: auto; min-width: 0; padding-bottom: 0.1rem; }
  .as-chip { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 0.35rem; max-width: 14rem; padding: 0.2rem 0.55rem; font-size: 0.74rem; line-height: 1.2; color: var(--calm-fg-muted); background: var(--calm-chip); border: 1px solid var(--calm-border); border-radius: 999px; cursor: pointer; transition: background 0.14s ease, border-color 0.14s ease, color 0.14s ease; }
  .as-chip:hover { background: var(--calm-chip-hover); }
  .as-chip.on { color: var(--calm-fg); background: var(--calm-surface-2); border-color: var(--calm-border-strong); box-shadow: var(--calm-shadow-sm); }
  .as-dot { flex: 0 0 auto; width: 8px; height: 8px; border-radius: 50%; opacity: 0.45; }
  .as-chip.on .as-dot { opacity: 1; }
  .as-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  /* ===================== CONTEXT MENU ===================== */
  .ctx-menu { position: fixed; z-index: 1300; min-width: 12rem; }

  /* ===================== TOAST / BOOT / LOGIN / WIZARD ===================== */
  .toast { display: flex; align-items: center; gap: 0.75rem; position: fixed; bottom: 1.1rem; left: 50%; transform: translateX(-50%); width: max-content; max-width: calc(100vw - 2rem); background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 8px; padding: 0.45rem 1rem; font-size: 0.82rem; font-weight: 600; box-shadow: var(--calm-shadow-lg); z-index: 1400; }
  .again { flex: none; min-height: 2.25rem; padding: 0 0.8rem; border: 1px solid var(--calm-border-strong); border-radius: 6px; background: transparent; color: var(--calm-fg); font: inherit; cursor: pointer; }
  .again:hover { border-color: var(--calm-accent); }
  .boot { position: fixed; inset: 0; display: grid; place-content: center; justify-items: center; gap: 0.7rem; background: var(--calm-bg); }
  .boot p { color: var(--calm-fg-muted); font-size: 0.88rem; margin: 0; padding: 0 1rem; text-align: center; }
  .first-mark { display: inline-flex; align-items: center; gap: 0.6rem; font-weight: 700; font-size: 1.25rem; letter-spacing: -0.015em; color: var(--calm-fg); }
  .first-mark i { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 10px; color: var(--calm-on-primary); background: var(--calm-primary); }
  .login { position: fixed; inset: 0; display: grid; place-items: center; background: var(--calm-bg); padding: 1rem; }
  .login-card { width: 100%; max-width: 30rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 10px; padding: 2rem; display: flex; flex-direction: column; gap: 0.7rem; box-shadow: var(--calm-shadow-lg); }
  .login-card h1 { font-size: 1.5rem; margin: 0; }
  .login-card p { color: var(--calm-fg-muted); font-size: 0.88rem; margin: 0; }
  .login-card textarea { width: 100%; box-sizing: border-box; padding: 0.6rem 0.7rem; background: var(--calm-input); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 6px; font-family: ui-monospace, monospace; font-size: 0.82rem; resize: vertical; }
  .login-card textarea:focus { outline: none; border-color: var(--calm-accent); }
  .login-err { color: var(--calm-danger); font-size: 0.84rem; }
  .login-btn { padding: 0.6rem; border: 0; border-radius: 8px; cursor: pointer; background: var(--calm-primary); color: var(--calm-on-primary); font-weight: 700; font-size: 0.92rem; }
  .login-btn:hover { filter: brightness(1.06); }
  .wizard-overlay { position: fixed; inset: 0; z-index: 1200; background: color-mix(in srgb, #0b1220 42%, transparent); display: flex; align-items: center; justify-content: center; padding: 2vh 2vw; container: wizard / size; }

  @media (max-width: 719px) { .wizard-overlay { padding: 0; } }

  /* A phone: one pane fills the page, everything one taps is 40 px or more,
     and a menu comes up from below. */
  .ws-root.tight { flex-direction: column; }
  .writing :global(nav.bar), .writing :global(.leaf-head) { display: none; }
  .tight .user-menu { left: 8px; right: 8px; width: auto; }
  .tight .um-item, .tight .view-save-input, .tight .view-save-go { min-height: 44px; }
  .tight .view-save-input { font-size: 16px; }
  .tight .ctx-menu { left: 8px !important; right: 8px; top: auto !important; bottom: 8px; max-height: 80vh; overflow-y: auto; }
  .tight .ctx-item { min-height: 44px; font-size: 0.95rem; }
  .tight :global(.xterm-helper-textarea) { font-size: 16px; }
</style>
