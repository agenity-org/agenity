<!--
  TeamTranscript — the Team room (#659 epic #654): what the agents of a team write each other,
  beside what the person writes there. The person's conversation with one agent is the Chat.
  Shows ALL messages across team(s) with sender/recipient chips, ticket
  auto-links, color-coded team chips, expand-collapse for long bodies,
  Enter-sends compose. Single source of truth replacing A2A Inbox + Inbox.
-->
<script>
  import { agentIdentity } from '../lib/agentIdentity.js';
  import { notAnswered, timesHere } from '../lib/agentHalt.js';
  import { onMount, untrack } from 'svelte';
  import Face from './chat/Face.svelte';
  import Icon from './Icon.svelte';
  import { chatOf } from '../lib/chats.svelte.js';

  // known and sessions: the lists the workspace page keeps up to date anyway.
  // Without them Talk asks for the teams itself, once.
  // team: the one that the address of the page names, onteam: the person chose another one here. titled: its name stands above it already.
  // only: just the messages that name this ticket, until onall().
  let { team = '', known = null, sessions = [], titled = true, onteam = () => {}, only = 0, onall = () => {} } = $props();

  // The "All" aggregate scope was removed from the picker — it confused more
  // than it helped (team = the current view; recipient lives in the @mention).
  // Consumers may still pass team="all" as a prop, so resolve that to a real
  // team rather than leaving an unselectable scope. The backend ?teams=all
  // endpoint is untouched; we just stop offering it in the UI.
  //
  // Without a team from the page, Talk opens on the one the person chose
  // last, kept in this browser.
  const LAST_TEAM = 'ws-talk-team';
  let chosen = '';
  if (!team || team === 'all') {
    try { chosen = localStorage.getItem(LAST_TEAM) || ''; } catch {}
  } else {
    chosen = team;
  }
  let selectedScope = $state(chosen || 'default');
  let teams = $state([]);            // list of teams from /api/v1/teams
  let transcript = $state({ scope: '', channel: null, messages: [] });
  let composeBody = $state('');
  let composeSending = $state(false);
  let composeError = $state('');
  let lastFetchError = $state('');
  let messagesEl = $state(null);
  let composeEl = $state(null);
  let newestSeen = '';               // id of the newest message on the page
  let membersSeen = '';
  let userScrolledUp = $state(false);
  let expanded = $state({});         // {msgId: bool} for show-more bodies

  // @-autocomplete state (#664)
  let mentionOpen = $state(false);
  let mentionQuery = $state('');     // text after the @ up to the caret
  let mentionStart = $state(-1);     // index in composeBody of the '@'
  let mentionIndex = $state(0);      // highlighted item index
  let leadTargets = $state({});      // { teamName: leadHandle } populated lazily (#662)

  // Ticket-filter state (#665) — set when kanban dispatches chepherd-transcript-filter
  let ticketFilter = $state(null);   // { repo, num } or null
  $effect(() => { ticketFilter = only ? { repo: '', num: only } : null; });

  const API = '/api/v1';

  async function loadTeams() {
    try {
      const r = await fetch(`${API}/teams`);
      if (!r.ok) return;
      const j = await r.json();
      teamsAre((j.teams || []).map(t => t.name || t));
    } catch {}
  }

  // teamsAre takes the list of teams. A team that is gone is not offered any
  // more; Talk then goes to the first team with agents in it. It does so too
  // while the person has chosen nothing and the team on the page is empty,
  // but never away from a text that is being written.
  function teamsAre(names) {
    if (!names.length) return;
    // An agent can be in a team that nobody made, as in "default".
    names = [...new Set([...names, ...sessions.map((s) => s.team).filter(Boolean)])];
    if (names.join('\n') !== teams.join('\n')) teams = names;
    const has = (n) => sessions.some((s) => s.team === n);
    const here = names.includes(selectedScope);
    if (here && (chosen || composeBody || has(selectedScope))) return;
    if (!here) chosen = '';
    const next = ['default', ...names].find((n) => names.includes(n) && has(n));
    if (next || !here) selectedScope = next || names[0];
  }
  $effect(() => {
    if (!known) return;
    const names = known.map((t) => t.name || t);
    sessions;
    untrack(() => teamsAre(names));
  });

  function choose(name) {
    chosen = name;
    try { localStorage.setItem(LAST_TEAM, name); } catch {}
    onteam(name);
  }
  $effect(() => { if (team && team !== 'all') untrack(() => { if (team !== selectedScope) { chosen = team; selectedScope = team; } }); });

  async function refresh() {
    try {
      // selectedScope is always a single real team (the "all" aggregate was
      // removed from the picker in 991e700 and consumers no longer pass it).
      const scope = selectedScope;
      let merged = { scope, channel: { name: scope, members: [] }, messages: [] };
      const r = await fetch(`${API}/teams/${encodeURIComponent(scope)}/messages`);
      if (scope !== selectedScope) return; // the person went on to another team
      if (r.ok) {
        const text = await r.text();
        if (scope !== selectedScope) return;
        try {
          const j = JSON.parse(text);
          (j.messages || []).forEach(m => merged.messages.push({ ...m, team: scope }));
          if (j.channel) merged.channel = j.channel;
        } catch {}
      }
      const newest = merged.messages.at(-1)?.id || '';
      const grew = newest !== newestSeen;
      transcript = merged;
      newestSeen = newest;
      const members = [scope, ...(merged.channel?.members || [])].join('\n');
      if (members !== membersSeen) {
        // Who gets a message without a name may be another one now.
        membersSeen = members;
        leadTargets = {};
        ensureLead(scope);
      }
      if (grew && !userScrolledUp) {
        setTimeout(() => { if (messagesEl) messagesEl.scrollTop = messagesEl.scrollHeight; }, 50);
      }
      lastFetchError = '';
    } catch (e) {
      lastFetchError = e?.message || 'fetch failed';
    }
  }

  function onScroll() {
    if (!messagesEl) return;
    const atBottom = messagesEl.scrollHeight - messagesEl.scrollTop - messagesEl.clientHeight < 40;
    userScrolledUp = !atBottom;
  }

  async function send() {
    const body = composeBody.trim();
    if (!body) return;
    composeError = '';
    composeSending = true;
    try {
      const r = await fetch(`${API}/teams/${encodeURIComponent(selectedScope)}/messages`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ author: 'operator', body }),
      });
      const text = await r.text();
      if (!r.ok) {
        let msg = `HTTP ${r.status}`;
        try { msg = JSON.parse(text).error || msg; } catch { msg = text.slice(0, 80); }
        composeError = msg;
        return;
      }
      composeBody = '';
      mentionOpen = false;
      await refresh();
      const off = JSON.parse(text || '{}').stopped || [];
      if (off.length) composeError = `${off.join(', ')} ${off.length > 1 ? 'are stopped. Start them' : 'is stopped. Start it'}, then write again.`;
    } catch (e) {
      composeError = e?.message || 'send failed';
    } finally {
      composeSending = false;
    }
  }

  // Who gets the message, as the server reads it: every name that is there.
  const named = $derived([...new Set((composeBody.match(/@([a-zA-Z][a-zA-Z0-9_-]*)/g) || []).map(s => s.slice(1)))]);
  const inTeam = $derived((transcript.channel?.members || []).filter((n) => n !== 'operator')); // who is no agent
  const goesTo = $derived([...new Set(named.flatMap((n) => n === 'everyone' ? inTeam
    : n.startsWith('team-') ? sessions.filter((s) => s.team === n.slice(5)).map((s) => s.name)
    : inTeam.includes(n) || sessions.some((s) => s.name === n) ? [n] : []))]);

  // Sort + group messages (with optional ticket-filter from kanban click, #665)
  const filteredMessages = $derived.by(() => {
    const all = (transcript.messages || []).slice();
    if (!ticketFilter || !ticketFilter.num) return all;
    // Word-boundary-ish match: #N not followed by another digit
    const re = new RegExp(`#${ticketFilter.num}(?!\\d)`);
    return all.filter(m => re.test(m.body || ''));
  });
  const sortedMessages = $derived.by(() => {
    return filteredMessages
      .slice()
      .sort((a, b) => new Date(a.created_at) - new Date(b.created_at));
  });
  const groupedMessages = $derived.by(() => {
    const groups = new Map();
    for (const m of sortedMessages) {
      const day = new Date(m.created_at).toLocaleDateString();
      if (!groups.has(day)) groups.set(day, []);
      groups.get(day).push(m);
    }
    return [...groups.entries()];
  });

  // #695 — compact one-line rendering helpers.
  // timeHM: right-aligned muted HH:MM; full date on hover (title).
  function timeHM(ts) {
    if (!ts) return '';
    // #709.8 — fixed-width 24h (14:02), never locale 12h ("03:25 AM").
    return new Date(ts).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
  }
  // Consecutive same-author messages within 3 min group under one chip.
  const faceOf = (name, by) => (name === 'operator' ? { name: by || 'You' } : chatOf(name) || { name }); // by: another person

  function isGrouped(msgs, i) {
    // #709.9 (review fix) — compute the row's POSITION within its
    // consecutive same-author run and chip at every 7th position
    // (0, 7, 14…). The first cut counted backwards without stopping at
    // re-chip boundaries, so past row 6 every row chipped (a 15-message
    // run rendered 9 chips). Position-modulo gives runs of 15 exactly
    // 3 anchors.
    let pos = 0;
    let j = i;
    while (j > 0 && isGroupedShallow(msgs, j)) { pos++; j--; }
    return pos > 0 && pos % 7 !== 0;
  }
  function isGroupedShallow(msgs, i) {
    if (i === 0) return false;
    const prev = msgs[i - 1], cur = msgs[i];
    return prev && prev.author === cur.author && prev.by === cur.by &&
      (new Date(cur.created_at) - new Date(prev.created_at)) < 180000;
  }
  // Body rendering: @-mention highlight + #-ticket auto-link.
  // Per-row team_github_url (backend #665/#662 contract) drives the repo
  // for #-ticket links. Without one, or with one that is no address, #12 stays text:
  // the value is written into the page as HTML below.
  function repoForMsg(m) {
    const url = (m?.team_github_url || '').replace(/\/+$/, '');
    return /^https?:\/\/[^\s"'<>`\\]+$/.test(url) ? url : '';
  }

  function renderBody(m) {
    let html = m.body || '';
    // escape minimal HTML
    html = html.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    // @mention
    // #695 — @mentions render in the mentioned member's identity color.
    html = html.replace(/@([a-zA-Z][a-zA-Z0-9_-]*)/g, (_mm, nm) =>
      `<span class="mention" style="color: ${agentIdentity(nm).color}">@${nm}</span>`);
    // #ticket — link to GitHub. Use data-ticket attrs so the click
    // handler can intercept and dispatch chepherd-ticket-focus (#665)
    // alongside the GitHub navigation.
    const repo = repoForMsg(m);
    if (repo) html = html.replace(/#(\d+)\b/g, (_match, num) => {
      const url = `${repo}/issues/${num}`;
      return `<a class="ticket" href="${url}" target="_blank" rel="noopener" data-ticket-num="${num}" data-ticket-repo="${repo}">#${num} ↗</a>`;
    });
    return html;
  }

  // Intercept clicks inside the message body so #-ticket clicks ALSO emit
  // the chepherd-ticket-focus event (kanban listens, scrolls to card). We
  // don't preventDefault — the link still opens in a new tab — but the
  // event fires for the in-dashboard kanban link (#665).
  function onMessagesClick(e) {
    const a = e.target?.closest?.('a.ticket');
    if (!a) return;
    const num = parseInt(a.getAttribute('data-ticket-num') || '0', 10);
    const repo = a.getAttribute('data-ticket-repo') || '';
    if (!num) return;
    try {
      window.dispatchEvent(new CustomEvent('chepherd-ticket-focus', {
        detail: { repo, num },
      }));
    } catch {}
  }

  // Truncate long bodies (>2 lines / ~200 chars) — show [show more] toggle.
  function isLong(body) {
    if (!body) return false;
    return body.length > 200 || (body.match(/\n/g) || []).length >= 2;
  }
  function preview(body) {
    if (!body) return '';
    const firstNL = body.indexOf('\n');
    const cut = firstNL > 0 && firstNL < 200 ? firstNL : 200;
    return body.slice(0, cut) + (body.length > cut ? '…' : '');
  }

  // ── @-autocomplete (#664) ────────────────────────────────────────────
  // Whom a message can reach: the agents of this team, then the others.
  const mentionCandidates = $derived([...new Set([
    ...inTeam, ...(inTeam.length > 1 ? ['everyone'] : []), ...sessions.map((s) => s.name),
  ])]);

  const mentionFiltered = $derived.by(() => {
    if (!mentionOpen) return [];
    const q = (mentionQuery || '').toLowerCase();
    if (!q) return mentionCandidates.slice(0, 8);
    return mentionCandidates.filter(c => c.toLowerCase().startsWith(q)).slice(0, 8);
  });

  // Re-evaluate whether the autocomplete should be open based on the
  // caret position + current composeBody contents.
  function updateMentionState() {
    if (!composeEl) { mentionOpen = false; return; }
    const caret = composeEl.selectionStart ?? composeBody.length;
    // Walk back from caret to find the most recent '@'. Stop at whitespace
    // or a non-mention character — autocomplete only fires for fresh tokens.
    let i = caret - 1;
    while (i >= 0) {
      const ch = composeBody[i];
      if (ch === '@') break;
      if (/[\s,;]/.test(ch)) { i = -1; break; }
      // Allow letters/digits/_-
      if (!/[a-zA-Z0-9_-]/.test(ch)) { i = -1; break; }
      i--;
    }
    if (i < 0) { mentionOpen = false; return; }
    // The '@' must be at start-of-string or follow whitespace/punctuation —
    // otherwise it's an email address or similar.
    if (i > 0 && !/[\s(,;]/.test(composeBody[i - 1])) {
      mentionOpen = false; return;
    }
    mentionStart = i;
    mentionQuery = composeBody.slice(i + 1, caret);
    mentionOpen = true;
    mentionIndex = 0;
  }

  function acceptMention(handle) {
    if (mentionStart < 0 || !composeEl) return;
    const caret = composeEl.selectionStart ?? composeBody.length;
    const before = composeBody.slice(0, mentionStart);
    const after = composeBody.slice(caret);
    const insert = '@' + handle + ' ';
    composeBody = before + insert + after;
    mentionOpen = false;
    mentionQuery = '';
    mentionStart = -1;
    // Restore caret to just after the inserted token+space.
    const newCaret = (before + insert).length;
    setTimeout(() => {
      if (composeEl) {
        composeEl.focus();
        composeEl.setSelectionRange(newCaret, newCaret);
      }
    }, 0);
  }

  // Compose keys: Enter sends, Shift+Enter newline (Slack-style). When the
  // mention popup is open, ArrowUp/Down navigate, Enter/Tab accept, Esc
  // closes (intercepts the keys before they hit the textarea).
  function handleKeydown(e) {
    if (mentionOpen && mentionFiltered.length > 0) {
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        mentionIndex = (mentionIndex + 1) % mentionFiltered.length;
        return;
      }
      if (e.key === 'ArrowUp') {
        e.preventDefault();
        mentionIndex = (mentionIndex - 1 + mentionFiltered.length) % mentionFiltered.length;
        return;
      }
      if (e.key === 'Enter' || e.key === 'Tab') {
        e.preventDefault();
        acceptMention(mentionFiltered[mentionIndex]);
        return;
      }
      if (e.key === 'Escape') {
        e.preventDefault();
        mentionOpen = false;
        return;
      }
    }
    if (e.key === 'Enter' && !e.shiftKey && !e.metaKey && !e.ctrlKey) {
      e.preventDefault();
      send();
    }
  }

  function handleInput() {
    // After the textarea has updated composeBody (bind:value already fired),
    // re-evaluate the mention popup.
    updateMentionState();
  }

  function handleClickOrSelect() {
    // Caret moved without typing — close popup if we drifted off the token.
    updateMentionState();
  }

  function handleBlur() {
    // Give the popup-click a chance to fire before closing.
    setTimeout(() => { mentionOpen = false; }, 150);
  }

  // ── Default-route hint (#662) ────────────────────────────────────────
  // Lazy-fetch the team's lead handle when the scope changes; show in the
  // compose meta strip. If the backend doesn't have the endpoint yet we
  // just leave the hint empty (graceful degrade).
  async function ensureLead(teamName) {
    if (!teamName) return;
    if (leadTargets[teamName] !== undefined) return;
    leadTargets = { ...leadTargets, [teamName]: '' }; // mark in-flight
    try {
      const r = await fetch(`${API}/teams/${encodeURIComponent(teamName)}/lead`);
      if (r.ok) {
        const j = await r.json();
        const lead = j.lead || j.handle || '';
        leadTargets = { ...leadTargets, [teamName]: lead };
        return;
      }
    } catch {}
    // Fallback: scan channel members for known lead roles. We don't have
    // role metadata in the members list, so this is best-effort by handle
    // pattern — backend ticket will plug the real resolver.
    const members = (transcript.channel?.members || []);
    const candidates = ['scrum-master', 'tech-lead', 'orchestrator', 'architect'];
    let lead = '';
    for (const c of candidates) {
      const hit = members.find(m => m === c || m.endsWith('-' + c));
      if (hit) { lead = hit; break; }
    }
    if (!lead && members.length > 0) lead = members[0];
    leadTargets = { ...leadTargets, [teamName]: lead };
  }

  const defaultTarget = $derived(leadTargets[selectedScope] || '');
  // Its terminal moves: it works on an answer. Talk alone would look as if nobody had heard.
  const atWork = $derived(sessions.filter((s) => s.team === selectedScope && s.live && s.idle_seconds < 6 && s.bytes_5m > 0).map((s) => s.name));

  // ── Per-row alert-kind styling (#667) ────────────────────────────────
  function kindClass(m) {
    const k = (m && m.kind) || '';
    if (k === 'alert:failure') return 'alert-failure';
    if (k === 'alert:stuck') return 'alert-stuck';
    if (k === 'alert:question') return 'alert-question';
    if (k === 'alert:accomplishment') return 'alert-accomplishment';
    return '';
  }
  function kindLabel(m) {
    const k = (m && m.kind) || '';
    if (!k || k === 'message' || !k.startsWith('alert:')) return '';
    const bare = k.slice('alert:'.length);
    const icon =
      bare === 'failure' ? '⛔' :
      bare === 'stuck' ? '⏸' :
      bare === 'question' ? '⚠' :
      bare === 'accomplishment' ? '✅' : '•';
    return `${icon} ${bare}`;
  }

  // What became of a message, by the names in its row. A row without any says nothing.
  function became(m) {
    const all = [];
    if (m.reached_nobody) all.push({ bad: true, text: 'reached nobody: no agent was there to get it' });
    if (m.undelivered?.length) all.push({ bad: true, text: 'not delivered to ' + m.undelivered.join(', ') });
    if (m.failed?.length) all.push({ bad: true, text: 'failed at ' + m.failed.join(', ') });
    if (m.delivered?.length) all.push({ bad: false, text: 'delivered to ' + m.delivered.join(', ') });
    for (const text of notAnswered(m, sessions)) all.push({ bad: true, text });
    return all;
  }

  // #660 — live push via SSE. The per-team /stream endpoint ticks the
  // instant the transcript changes (operator post OR agent activity);
  // we refetch on tick (~50ms) instead of busy-polling every 5s. A slow
  // 15s safety poll remains to survive a dropped SSE.
  let evtSource = null;
  function subscribeStream() {
    if (evtSource) { evtSource.close(); evtSource = null; }
    let tok = '';
    try { tok = localStorage.getItem('chepherd-token') || ''; } catch {}
    const q = tok ? ('?token=' + encodeURIComponent(tok)) : '';
    try {
      evtSource = new EventSource(`${API}/teams/${encodeURIComponent(selectedScope)}/stream${q}`);
      evtSource.addEventListener('tick', () => refresh());
      // onerror: EventSource auto-reconnects; the safety poll bridges any gap.
    } catch { evtSource = null; }
  }

  onMount(() => {
    if (!known) loadTeams();
    refresh();
    subscribeStream();
    const id = setInterval(refresh, 15000); // #660 — slow safety net, not the primary path

    // Listen for kanban → transcript filter requests (#665).
    const onFilter = (ev) => {
      const d = ev.detail || {};
      if (!d.num) return;
      ev.preventDefault(); // it is taken
      ticketFilter = { repo: d.repo || '', num: d.num };
    };
    window.addEventListener('chepherd-transcript-filter', onFilter);
    // The page opens the conversation with a lead that the person has just started.
    const onTeam = (e) => { choose(e.detail); selectedScope = e.detail; };
    window.addEventListener('agenity-talk-team', onTeam);

    return () => {
      clearInterval(id);
      if (evtSource) { evtSource.close(); evtSource = null; }
      window.removeEventListener('chepherd-transcript-filter', onFilter);
      window.removeEventListener('agenity-talk-team', onTeam);
    };
  });

  // When the user changes scope via the dropdown, refresh immediately,
  // re-point the live stream at the new team, and fetch the lead-hint.
  $effect(() => {
    selectedScope;
    untrack(() => {
      refresh();
      subscribeStream();
      ensureLead(selectedScope);
    });
  });
</script>

<section class="transcript" data-testid="team-transcript">
  <header class="header">
    <div class="header-row">
      {#if titled}<h1>Team room</h1>{/if}
      <label>
        <select aria-label="Project"  bind:value={selectedScope} onchange={(e) => choose(e.currentTarget.value)} class="team-picker" data-testid="team-picker">
          {#each teams as t}
            <option value={t}>{t}</option>
          {/each}
          {#if !teams.length}
            <option value={selectedScope}>{selectedScope}</option>
          {/if}
        </select>
      </label>
      <div class="members">
        {#each (transcript.channel?.members || []).slice(0, 8) as mem}
          <span class="member-chip" title={mem === 'operator' ? 'You' : mem}><Face chat={faceOf(mem)} size={26} /></span>
        {/each}
        {#if (transcript.channel?.members || []).length > 8}
          <span class="member-chip muted">+{(transcript.channel?.members || []).length - 8}</span>
        {/if}
      </div>
    </div>
  </header>

  {#if ticketFilter && ticketFilter.num}
    <div class="filter-chip" data-testid="transcript-filter-chip">
      Only what names <strong>#{ticketFilter.num}</strong>
      <button class="x" onclick={() => { ticketFilter = null; onall(); }} aria-label="Show all messages"><Icon name="close" size={14} /></button>
    </div>
  {/if}

  <div class="messages" bind:this={messagesEl} onscroll={onScroll} onclick={onMessagesClick}>
    {#each groupedMessages as [day, msgs]}
      <div class="day-divider"><span>{day}</span></div>
      {#each msgs as m, mi (m.id)}
        <!-- #695 — one-line compact rows: [identity chip | inline content | HH:MM].
             Consecutive same-author messages (3-min window) suppress the chip;
             recipient appears inline (▸ name) ONLY when not a broadcast. -->
        {#if ['alert:shift', 'theirs'].includes(m.kind)}
          <p class="shift" data-testid="shift-line">{timesHere(m.body)}</p>
        {:else}
        <article class="msg compact {kindClass(m)}" class:grouped={isGrouped(msgs, mi)} data-testid="transcript-row" data-kind={m.kind || 'message'}>
          {#if !isGrouped(msgs, mi)}<span class="face-col"><Face chat={faceOf(m.author, m.by)} size={34} /></span>{/if}
          <span class="chip-col">
            <!-- #709.9 — chip always rendered; grouped rows reveal it on
                 hover so orphaned runs keep their author reachable. -->
            <span class="chip from" class:ghost={isGrouped(msgs, mi)} title={'@' + m.author + ' · ' + new Date(m.created_at).toLocaleString()}>{m.author === 'operator' ? m.by || 'You' : m.author}</span>
          </span>
          <span class="content-col">
            <!-- #695 row was "<author> > <team> ▸ <recipient> <body>" — the
                 team is the current view and the recipient already lives in
                 the @mention inside the body, so the breadcrumb was pure
                 redundancy. Render "<author> <body>" only; keep alert kind
                 labels, multi-recipient badge, routed-sub, and links. -->
            {#if kindLabel(m)}
              <span class="kind-label kind-{(m.kind || '').replace('alert:', '')}">{kindLabel(m)}</span>
            {/if}
            {#if m.recipients && m.recipients.length > 1}
              <span class="badge multi">multi ({m.recipients.length})</span>
            {/if}
          {#if m.routed_to_default && m.default_target}
            <span class="routed-sub" data-testid="routed-sub">↪ <span class="mention" style="color: {agentIdentity(m.default_target).color}">@{m.default_target}</span> <span class="muted">(lead)</span></span>
          {/if}
          {#if isLong(m.body) && !expanded[m.id]}
            <span class="body">
              {@html renderBody({ body: preview(m.body), team_github_url: m.team_github_url })}
              <button class="expand" onclick={() => expanded = { ...expanded, [m.id]: true }}>Show all of it</button>
            </span>
          {:else}
            <span class="body">{@html renderBody(m)}</span>
            {#if isLong(m.body) && expanded[m.id]}
              <button class="expand" onclick={() => expanded = { ...expanded, [m.id]: false }}>Show less</button>
            {/if}
          {/if}
          {#each became(m) as b}
            <span class="became" class:bad={b.bad} data-testid="became">{b.text}</span>
          {/each}
          </span>
          <span class="ts" title={new Date(m.created_at).toLocaleString()}>{timeHM(m.created_at)}</span>
        </article>
        {/if}
      {/each}
    {/each}
    {#if !transcript.messages?.length}
      <p class="empty">Nobody has written here yet.</p>
    {/if}
    {#if atWork.length && transcript.messages?.length}
      <p class="at-work" data-testid="at-work">{new Intl.ListFormat('en').format(atWork)} {atWork.length > 1 ? 'are' : 'is'} working…</p>
    {/if}
    {#if lastFetchError}
      <p class="err">last fetch: {lastFetchError}</p>
    {/if}
  </div>

  <footer class="compose">
    <div class="compose-wrap">
      <textarea
        bind:this={composeEl}
        bind:value={composeBody}
        placeholder={defaultTarget ? `Write to ${defaultTarget}, or @name for somebody else` : 'Write to the team. @name for one agent, @everyone for all'}
        onkeydown={handleKeydown}
        oninput={handleInput}
        onclick={handleClickOrSelect}
        onkeyup={handleClickOrSelect}
        onblur={handleBlur}
        disabled={composeSending}
        data-testid="transcript-compose"
      ></textarea>
      <button
        class="primary" type="button" aria-label="Send"
        onclick={send}
        disabled={composeSending || !composeBody.trim()}
        data-testid="transcript-send"
      >
        <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 19V5M6 11l6-6 6 6" /></svg>
      </button>
      {#if mentionOpen && mentionFiltered.length > 0}
        <ul class="mention-popup" data-testid="mention-popup">
          {#each mentionFiltered as cand, i}
            <li
              class:active={i === mentionIndex}
              data-testid="mention-item"
              onmousedown={(e) => { e.preventDefault(); acceptMention(cand); }}
              onmouseenter={() => mentionIndex = i}
            >@{cand}</li>
          {/each}
        </ul>
      {/if}
    </div>
    <div class="compose-meta">
      {#if goesTo.length}
        <span class="cost-preview" data-testid="goes-to">
          <span class="muted">→ {goesTo.map((n) => '@' + n).join(', ')}</span>
        </span>
      {:else if named.length && named[0] !== 'everyone'}
        <span class="cost-preview muted" data-testid="goes-to">No agent has the name @{named[0]}.</span>
      {:else if defaultTarget && inTeam.length}
        <span class="cost-preview" data-testid="default-target-hint">
          <span class="muted">→ @{defaultTarget}</span>
        </span>
      {:else}
        <span class="cost-preview muted">{inTeam.length ? '' : 'No agent is in this team yet, so nobody answers.'}</span>
      {/if}
    </div>
    {#if composeError}
      <p class="err">{composeError}</p>
    {/if}
  </footer>
</section>

<style>
  .transcript { display: flex; flex-direction: column; height: 100%; min-height: 0; background: var(--calm-surface); color: var(--calm-fg); }
  .header { flex: 0 0 auto; padding: 0.7rem 1.4rem; border-bottom: 1px solid var(--calm-border); }
  .header-row { display: flex; align-items: center; gap: 0.9rem; min-height: 36px; }
  h1 { margin: 0; font-size: 1.12rem; font-weight: 700; letter-spacing: -0.01em; white-space: nowrap; }
  .team-picker { min-height: 36px; padding: 0 0.6rem; border: 1px solid var(--calm-border); border-radius: 9px; background: var(--calm-surface); color: var(--calm-fg); font: inherit; font-size: 0.9rem; font-weight: 600; }
  .members { display: flex; flex: 1; min-width: 0; justify-content: flex-end; align-items: center; }
  .member-chip { flex: 0 0 auto; display: inline-flex; margin-left: -6px; border-radius: 50%; box-shadow: 0 0 0 2px var(--calm-surface); }
  .member-chip.muted { margin-left: 0.4rem; box-shadow: none; font-size: 0.8rem; color: var(--calm-fg-muted); }
  .filter-chip { display: flex; align-items: center; gap: 0.35rem; padding: 0.4rem 1.4rem; border-bottom: 1px solid var(--calm-border); font-size: 0.84rem; background: color-mix(in srgb, var(--calm-accent) 10%, transparent); }
  .filter-chip .x { display: inline-grid; place-items: center; width: 28px; height: 28px; border: 0; border-radius: 8px; background: transparent; color: inherit; cursor: pointer; }
  .messages { flex: 1; min-height: 0; overflow-y: auto; padding: 0.4rem 1.4rem 1rem; container-type: inline-size; }
  .day-divider { display: flex; align-items: center; gap: 0.8rem; margin: 1rem 0 0.5rem; font-size: 0.78rem; font-weight: 600; color: var(--calm-fg-muted); }
  .day-divider::before, .day-divider::after { content: ''; flex: 1; height: 1px; background: var(--calm-border); }
  .shift { margin: 0.8rem 0; text-align: center; color: var(--calm-fg-muted); font-size: 0.82rem; }

  /* One who writes: the face, the name and the time, and below it what they say. */
  .msg.compact { position: relative; display: grid; grid-template-columns: 34px max-content minmax(0, 1fr); column-gap: 0.75rem; align-items: baseline; margin-top: 0.85rem; padding: 0.1rem 0.6rem; margin-inline: -0.6rem; border-radius: 8px; }
  .msg.compact:hover { background: var(--calm-surface-2); }
  .msg.compact.grouped { margin-top: 0.1rem; }
  .face-col { grid-column: 1; grid-row: 1 / span 2; align-self: start; padding-top: 0.15rem; }
  .chip-col { grid-column: 2; grid-row: 1; min-width: 0; }
  .chip.from { font-size: 0.92rem; font-weight: 700; color: var(--calm-fg); }
  .chip.from.ghost { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .ts { grid-column: 3; grid-row: 1; font-size: 0.74rem; color: var(--calm-fg-muted); }
  .grouped .ts { grid-column: 1; grid-row: 2; visibility: hidden; font-size: 0.68rem; }
  .grouped:hover .ts { visibility: visible; }
  .content-col { grid-column: 2 / -1; grid-row: 2; min-width: 0; overflow-wrap: anywhere; font-size: 0.92rem; line-height: 1.5; }
  .body { white-space: pre-wrap; }
  .body :global(.mention), .routed-sub .mention { color: var(--calm-accent-text); font-weight: 600; }
  .body :global(.ticket) { color: var(--calm-accent-text); font-weight: 600; text-decoration: none; cursor: pointer; }
  .body :global(.ticket:hover) { text-decoration: underline; }
  .expand { display: inline-block; padding: 0; border: 0; background: transparent; color: var(--calm-accent-text); font: inherit; font-size: 0.84rem; cursor: pointer; }
  .expand:hover { text-decoration: underline; }
  .kind-label, .badge.multi { display: inline-block; margin-right: 0.4rem; padding: 0.05rem 0.5rem; border-radius: 7px; font-size: 0.76rem; font-weight: 600; background: var(--calm-chip); color: var(--calm-fg-muted); }
  .kind-label.kind-failure { background: var(--red-wash); color: var(--calm-danger-text); }
  .kind-label.kind-stuck, .kind-label.kind-question { background: var(--sun-wash); color: var(--calm-warn-text); }
  .kind-label.kind-accomplishment { background: var(--sea-wash); color: var(--calm-ok-text); }
  .routed-sub { font-size: 0.82rem; color: var(--calm-fg-muted); margin-right: 0.3rem; }
  .became { display: block; margin-top: 0.05rem; font-size: 0.76rem; color: var(--calm-fg-muted); }
  .became.bad { color: var(--calm-danger-text); font-weight: 600; }
  .at-work { margin: 0.9rem 0 0; padding-left: calc(34px + 0.75rem); font-size: 0.84rem; color: var(--calm-fg-muted); }
  .empty { margin: 3rem 0; text-align: center; color: var(--calm-fg-muted); }
  .err { margin: 0.4rem 0 0; color: var(--calm-danger-text); font-size: 0.84rem; }

  .compose { flex: 0 0 auto; padding: 0.5rem 1.4rem 1rem; }
  .compose-wrap { position: relative; display: flex; align-items: flex-end; gap: 0.4rem; padding: 0.35rem 0.4rem 0.35rem 1rem; border: 1px solid var(--calm-border-strong); border-radius: 24px; background: var(--calm-input); }
  .compose-wrap:focus-within { border-color: var(--calm-accent); }
  .compose textarea { flex: 1; min-width: 0; box-sizing: border-box; min-height: 40px; max-height: 30vh; padding: 0.55rem 0; border: 0; outline: none; resize: none; field-sizing: content; background: transparent; color: var(--calm-fg); font: inherit; font-size: 0.94rem; line-height: 1.4; }
  .compose textarea::placeholder { color: var(--calm-fg-muted); }
  .primary { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 50%; background: var(--calm-primary); color: var(--calm-on-primary); cursor: pointer; }
  .primary:disabled { background: var(--calm-chip); color: var(--calm-fg-muted); cursor: default; }
  .compose-meta { min-height: 1.1rem; margin: 0.25rem 1rem 0; font-size: 0.78rem; color: var(--calm-fg-muted); }
  .mention-popup { position: absolute; left: 0.6rem; bottom: calc(100% + 6px); z-index: 50; min-width: 12rem; max-height: 14rem; margin: 0; padding: 0.35rem; overflow-y: auto; list-style: none; border: 1px solid var(--calm-border); border-radius: 12px; background: var(--calm-surface); box-shadow: var(--calm-shadow-lg); font-size: 0.88rem; }
  .mention-popup li { padding: 0.4rem 0.65rem; border-radius: 8px; cursor: pointer; }
  .mention-popup li.active, .mention-popup li:hover { background: color-mix(in srgb, var(--calm-accent) 14%, transparent); }

  @media (max-width: 719px) {
    .header { padding: 0.45rem 0.9rem; }
    .header-row { gap: 0.6rem; }
    h1 { font-size: 1.25rem; }
    .team-picker { min-height: 40px; max-width: 36vw; font-size: 16px; }
    .messages { padding: 0 0.9rem 0.6rem; }
    .compose { padding: 0.3rem 0.6rem 0.4rem; }
    .compose textarea { font-size: 16px; }
    .mention-popup li { min-height: 44px; box-sizing: border-box; padding: 0.7rem; }
  }
</style>
