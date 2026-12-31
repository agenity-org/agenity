<!--
  WidgetTerminal — xterm.js viewer for an agent's PTY. Each pane carries
  its own per-pane agent selection (so two terminal panes side-by-side
  can show two different agents). Defaults to the workspace-wide
  selectedAgent so single-terminal use still works as before.

  Font tracks the workspace --ws-font CSS var: when operator hits A+/A-
  in the top bar, the terminal re-applies fontSize and measures again;
  the pane in use pushes a resize frame over the WebSocket so the
  underlying PTY re-wraps (Claude / shell honor the SIGWINCH-equivalent).

  The keyboard: every key goes to the program, Tab and Escape too, but for one. Ctrl+M leads out,
  to a button of this pane, from where Tab goes on over the page and Enter leads back in. A terminal
  knows no difference between Ctrl+M and Enter, so no program misses it. The line below the terminal
  says so while the keyboard is in it (WCAG 2.1.2), and it is what a screen reader says there, too.
-->
<script module>
  // On a screen that one only touches the line would take room for nothing: there it comes with the
  // first key that the keyboard on the screen does not have.
  let keys = $state(typeof matchMedia === 'function' && !matchMedia('(hover: none) and (pointer: coarse)').matches);
  const seesKey = (ev) => { if (['Tab', 'Escape', 'Control', 'Alt'].includes(ev.key)) keys = true; };
</script>

<script>
  import '@xterm/xterm/css/xterm.css';
  import { onMount, onDestroy } from 'svelte';
  import { calledOf } from '../../../lib/chats.svelte.js';
  import { comingBack } from '../../../lib/comingBack.js';
  import { w } from '../../../words/index.js';
  // refused: why the page is, and what to do. at: where the terminal is that is no agent's,
  // the window of a sign-in to Claude (ClaudeAccountConnect). looks: nothing can be typed into it.
  let { selectedAgent, sessions, node, refused = '', at: elsewhere = '', looks = false } = $props();

  // Per-pane override: if node.config.agent is set, that wins; otherwise
  // fall back to the workspace-wide selectedAgent. This widget only shows an
  // agent: which one a pane is given is decided in Dashboardws (#770).
  let myAgent = $derived(node?.config?.agent || selectedAgent || '');
  let info = $derived(sessions?.find(s => s.name === myAgent));
  // '' while the agent does not run. A new one when it came back or was restarted.
  let run = $derived(info && info.live !== false ? info.id : '');
  const hint = $props.id();
  const a = w.agent, called = $derived(myAgent && !elsewhere ? calledOf(myAgent, true) : myAgent);
  let door = $state(null); // the button from where one goes in
  let held = false; // the key that led in is still down

  let term = null;
  let ws = null;
  let typeIn = null; // gives the agent what is typed; null when no connection will come
  let giveUp = null; // ends the connection for good and says why
  let ended = $state(''); // what it said
  let fitAddon = null;
  // An agent has one terminal with one size, also when a desk and a phone look at it. As
  // in tmux it is the size of whoever used it last, and every pane draws it in that size:
  // in a bigger pane the rest stays empty, in a smaller one it scrolls. A pane that only
  // looks, or connects again in the background, asks for nothing.
  let fits = null; // {rows, cols} for which this pane has room
  let has = null; // what the terminal has; null until the daemon says it
  let asked = null; // what this pane asked for last; the terminal is ours while it has that
  let inUse = false; // somebody uses this pane, or it had the terminal, and it did not ask yet
  let sized = null; // the connection over which the daemon said the size
  let followed = 0; // how far down followCursor put the pane
  let resizeObs = null;
  let termContainer;
  let attached = null; // the name and the run of the agent
  // Counts the calls of attachTo that got through. What an older call still
  // has under way (imports, a reconnect) stops when it is no longer the last,
  // and when the pane is gone.
  let turn = 0;
  let fontObs = null;
  let themeObs = null;
  // Legacy OAuth banner removed (#136 R5 redo) — the spawn wizard's
  // dedicated stage 4 owns Claude login now. Showing a banner in the
  // terminal pane was confusing operators when auto-dismiss had already
  // taken care of the OAuth flow.

  function currentWsFont() {
    try {
      const v = getComputedStyle(document.documentElement).getPropertyValue('--ws-font').trim();
      const n = parseFloat(v);
      return n > 0 ? n : 13;
    } catch { return 13; }
  }

  function applyFontAndRefit() {
    if (!term || !fitAddon) return;
    const f = currentWsFont();
    if (term.options.fontSize !== f) {
      term.options.fontSize = f;
    }
    measure();
  }

  const same = (a, b) => !!a && !!b && a.rows === b.rows && a.cols === b.cols;
  function measure() {
    const r = termContainer?.getBoundingClientRect();
    if (!term || !r || r.width < 10 || r.height < 10) return;
    termContainer.style.overflow = 'hidden'; // the bars are there for the size of another pane
    fits = fitAddon.proposeDimensions() ?? fits;
    termContainer.style.overflow = '';
    if (!has && fits) term.resize(fits.cols, fits.rows);
    settle();
    followCursor(true);
  }

  // One question at a time: the next one waits for the answer, so two panes cannot chase
  // each other.
  function settle() {
    if (document.hidden || !fits || !has || sized !== ws || ws?.readyState !== WebSocket.OPEN) return;
    if (!inUse && !same(asked, has)) return;
    if (!same(fits, has)) ws.send(JSON.stringify({ type: 'resize', rows: fits.rows, cols: fits.cols }));
    asked = fits;
    inUse = false;
  }

  // After a restart of the daemon the terminal has the size it began with. The pane that
  // had it asks again, and no other one.
  function runsAnew() { inUse ||= same(asked, has); }

  function use() {
    if (term?.hasSelection()) return; // a new size would drop what is selected
    inUse = true;
    settle();
  }

  // A pane that is lower than the terminal shows the line in which the agent writes and the
  // few below it, until the person scrolls to something else.
  function followCursor(anew) {
    if (!term || !fits || term.rows <= fits.rows || (!anew && Math.abs(termContainer.scrollTop - followed) > 1)) return;
    const line = termContainer.querySelector('.xterm-screen').offsetHeight / term.rows;
    termContainer.scrollTop = (term.buffer.active.cursorY + 6) * line - termContainer.clientHeight;
    followed = termContainer.scrollTop;
  }

  // xterm takes every finger for one that scrolls up and down. One that goes sideways moves
  // a pane that is narrower than the terminal.
  let finger = null;
  function moves(ev) {
    const now = ev.touches[0];
    if (finger && Math.abs(now.clientX - finger.clientX) > Math.abs(now.clientY - finger.clientY)) ev.stopPropagation();
  }

  // #133 / 2026-05-27 operator review #2: "colors are still burnt".
  // The surgical 14-slot tuning (c1cc9ce) STILL shifted hue/saturation
  // away from what claude-code's TUI was designed for. Final answer:
  // DO NOT override any of the 16 ANSI slots. Set ONLY background /
  // foreground / cursor / selection — every other color falls back to
  // xterm.js's stock palette, which is the same one claude-code is
  // built against in iTerm/Alacritty/xterm/etc. The result is the
  // "original colors" the operator sees in a native terminal.
  function colours() {
    const isLight = typeof document !== 'undefined' && document.documentElement.dataset.theme === 'light';
    return isLight ? {
      background:          '#fafafa',
      foreground:          '#1a1a1a',
      cursor:              '#1a1a1a',
      cursorAccent:        '#fafafa',
      selectionBackground: '#cbd5e1',
    } : {
      background:          '#0a0a0a',
      foreground:          '#f5f5f5',
      cursor:              '#f5f5f5',
      cursorAccent:        '#0a0a0a',
      selectionBackground: '#2a3540',
    };
  }

  // xterm.js measures itself again in a timer after open() and in the next frame after
  // a reset, and throws when it was disposed before that. Both run in the order in
  // which they were asked for, so ours come later.
  function closeTerminal(old) {
    old.element?.remove();
    requestAnimationFrame(() => setTimeout(() => old.dispose()));
  }

  async function attachTo(name, run) {
    // The last screen of an agent that ended stays until it runs again.
    if (attached?.name === name && (attached.run === run || !run)) return;
    if (attached?.name === name) runsAnew();
    else { inUse = true; asked = null; } // whoever opens a terminal wants to use it
    has = null;
    attached = { name, run };
    const mine = ++turn;
    const typing = termContainer?.contains(document.activeElement);
    if (ws) { ws.close(); ws = null; }
    typeIn = giveUp = null; ended = '';
    if (resizeObs) { resizeObs.disconnect(); resizeObs = null; }
    if (term) {
      // #245 reopen v2 — remove the document-level escape-hatch listener
      // we attached in this term instance's setup. Otherwise it'd leak
      // across agent switches + duplicate-log on every keystroke.
      if (term._chepherdDocKeyHandler) {
        try { document.removeEventListener('keydown', term._chepherdDocKeyHandler, true); } catch {}
      }
      closeTerminal(term);
      term = null;
    }
    if (!name) return;

    const { Terminal } = await import('@xterm/xterm');
    const { FitAddon } = await import('@xterm/addon-fit');
    const { WebLinksAddon } = await import('@xterm/addon-web-links');
    if (mine !== turn) return;
    // Mirror v0.7's known-good Terminal config exactly — operator
    // confirmed v0.6/v0.7/early-v0.8 rendered colors correctly with
    // these settings. Earlier "fixes" (convertEol:false, DejaVu font
    // stack, lineHeight/letterSpacing) drifted away from the working
    // baseline. Restored verbatim.
    term = new Terminal({ convertEol: true, fontFamily: 'ui-monospace, monospace', fontSize: currentWsFont(), theme: colours(), minimumContrastRatio: 4.5, cursorBlink: true, cols: 120, rows: 32 });
    // A link of an agent can say one address and lead to another, so xterm asks first. In the
    // other window only Claude Code writes, and its link is what the person is there for.
    if (elsewhere) term.options.linkHandler = { activate: (_, to) => { window.open(to, '_blank', 'noopener'); } };
    fitAddon = new FitAddon();
    term.loadAddon(fitAddon);
    term.loadAddon(new WebLinksAddon());
    term.open(termContainer);
    nameIt();
    if (looks) { // also no keyboard of a phone comes up for it
      term.options.disableStdin = true;
      Object.assign(term.textarea, { readOnly: true, inputMode: 'none' });
    }
    // An agent draws anew after a change of size, a long history too. When that is cleared
    // and comes back in a later frame, xterm takes the jump of the browser's scroll bar for
    // the person's and stays far up. At the lower end of the bar belongs the newest line.
    const bar = termContainer.querySelector('.xterm-viewport');
    bar.tabIndex = -1; // a browser makes what scrolls a stop of its own, without a name. Shift+PageUp scrolls it from the terminal
    bar.addEventListener('scroll', () => {
      if (mine === turn && bar.scrollTop + bar.clientHeight >= bar.scrollHeight - 1) term.scrollToBottom();
    });
    if (typing || elsewhere) term.focus();
    measure(); requestAnimationFrame(measure); setTimeout(measure, 100); setTimeout(measure, 400);
    resizeObs = new ResizeObserver(measure);
    resizeObs.observe(termContainer);

    // #357 / #677: refuse to open the WS unless the session is live AND
    // present in the runtime list. The original guard only caught
    // live===false; a session that has dropped OUT of the list entirely
    // (a stale saved-layout pane pointing at a gone agent, e.g.
    // "code-reviewer") left `sess` undefined → the guard passed → an
    // infinite 5s 404-reconnect loop. The effect calls again when it runs.
    if (!run) {
      term.write(comingBack(info));
      return;
    }

    // #151 — auto-reconnect on transient WebSocket close. Exponential
    // backoff capped at 5s, gives up after 8 attempts (~30s).
    let wsReconnectAttempts = 0;
    let everOpened = false;
    // The daemon ends every connection after a while, so that a sign-in gate in front of
    // it is asked again (attach.go). Then this connects anew and goes on at the same byte
    // of the output, and what is typed meanwhile waits. Nothing of that is on the screen.
    // What went into a connection that broke is not sent again: it may have arrived.
    let at = -1; // how much of the output of this run is on the screen
    let ready = false; // the daemon has said where its output goes on
    let waiting = '';
    let until = 0; // from then on the daemon has ended this connection for certain
    // After the laptop slept, a connection that has ended can still look open. The page
    // sees a sleep by the clock: a timer that waits for the network, too, comes late.
    let looked = Date.now();
    const look = () => {
      const now = Date.now(), slept = now - looked > 120_000; // a page in the background looks once a minute
      looked = now;
      if (ready && (slept || now > until)) { ready = false; ws.close(); openWS(); }
    };
    const clock = setInterval(() => {
      if (mine !== turn || !giveUp) clearInterval(clock);
      else if (navigator.onLine !== false) look();
    }, 5000);
    typeIn = (d) => {
      look();
      if (ready && ws.readyState === WebSocket.OPEN) ws.send(d);
      else waiting += d;
    };
    giveUp = (why) => {
      typeIn = giveUp = null;
      waiting = waiting.replace(/\x1b\[[IO]/g, ''); // that the focus changed; nobody typed it
      ended = why + (waiting ? ' What you typed last was not sent.' : '');
      ws?.close();
    };
    const openWS = () => {
      const ask = new URLSearchParams({ run, from: at < 0 ? '' : at });
      try { const token = localStorage.getItem('chepherd-token'); if (token) ask.set('token', token); } catch {}
      const socket = ws = new WebSocket(`${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/api-v08/v1/${elsewhere || `sessions/${name}`}/attach?${ask}`);
      const began = Date.now();
      let asked = false; // to connect again
      ready = false;
      socket.binaryType = 'arraybuffer';
      socket.onmessage = (ev) => {
        if (mine !== turn || !giveUp || socket !== ws) return;
        if (ev.data instanceof ArrayBuffer) {
          at += ev.data.byteLength;
          term.write(new Uint8Array(ev.data), () => { if (mine === turn) followCursor(); });
          return;
        }
        const msg = JSON.parse(ev.data);
        if (msg.type === 'again') {
          asked = true;
          ready = false;
          socket.close(); // after all that was typed
        } else if (msg.type === 'from') {
          const goesOn = msg.run === run && msg.at === at;
          if (!goesOn && at >= 0) term.write('\x1bc'); // the daemon does not have what follows; an empty screen
          if (msg.run !== run) { waiting = ''; runsAnew(); } // it was for the agent that ran before
          at = msg.at;
          until = began + msg.open;
          ready = true;
          wsReconnectAttempts = 0;
          if (waiting) socket.send(waiting);
          waiting = '';
        } else if (msg.type === 'size') {
          has = { rows: msg.rows, cols: msg.cols };
          sized = socket;
          // After the output that came before it: that was made for another size.
          term.write('', () => {
            if (mine !== turn) return;
            term.resize(msg.cols, msg.rows);
            followCursor(true);
          });
          settle();
        }
      };
      socket.addEventListener('open', () => { everOpened = true; });
      socket.addEventListener('close', () => {
        if (mine !== turn || !giveUp || socket !== ws) return; // another agent, no pane any more, or a newer connection — don't reconnect
        ready = false;
        if (asked) { openWS(); return; }
        // #677 — a close WITHOUT the socket ever opening is a handshake
        // failure (e.g. HTTP 404 — the session no longer exists), which is
        // PERMANENT: never retry it (that was the 404 reconnect loop). Only
        // auto-reconnect a connection that had successfully opened (a real
        // transient drop) AND only while the session is still live-listed.
        const stillLive = (sessions || []).some(s => s.name === name && s.live !== false);
        if (!everOpened) {
          const why = stillLive ? 'no connection to this terminal; the output of `agenity run` can say why' : 'session unavailable — it is no longer running';
          if (term) { try { term.write(`\r\n\x1b[90m[${why}]\x1b[0m\r\n`); } catch {} }
          typeIn = giveUp = null;
          return;
        }
        if (!stillLive) { typeIn = giveUp = null; return; }
        wsReconnectAttempts++;
        if (wsReconnectAttempts > 8) { giveUp('No connection to this terminal any more. Load this page again.'); return; }
        const delay = Math.min(5000, 250 * 2 ** wsReconnectAttempts);
        setTimeout(() => { if (mine === turn && giveUp) openWS(); }, delay);
      });
    };
    if (refused) signedOut(); else openWS();
    if (!looks) term.onData((d) => typeIn?.(d));
    // #142 — opt out of clipboard side-effects. Selecting text in the
    // terminal no longer silently writes to the host clipboard; user
    // must explicitly Ctrl-C/Cmd-C through the browser's native path.
    // Likewise OSC 52 ("application can write the clipboard") is now
    // ignored — claude-code or a malicious tool can no longer hijack
    // the operator's clipboard via an escape sequence.
    term.parser.registerOscHandler(52, () => true);

    // #245 — copy / paste keyboard bindings. xterm.js forwards every
    // keystroke to onData by default; Ctrl+C arrives at the PTY as
    // SIGINT regardless of selection state. Operator UX expects a
    // smart-Ctrl+C (Windows-Terminal / VSCode pattern):
    //
    //   Ctrl+C        copy-if-selection-else-SIGINT (architect Option 2)
    //   Ctrl+Shift+C  ALWAYS copy
    //   Ctrl+Insert   ALWAYS copy (legacy Linux shortcut)
    //   Ctrl+V        paste from clipboard
    //   Ctrl+Shift+V  paste from clipboard (terminal-emulator convention)
    //   Shift+Insert  paste from clipboard (legacy Linux shortcut)
    //
    // attachCustomKeyEventHandler returns false to swallow the event
    // (do NOT forward to PTY); returns true to let xterm.js handle
    // normally (so onData fires + bytes hit the PTY).
    term.attachCustomKeyEventHandler((ev) => {
      // #245 reopen v2 — VERBOSE handler-entry diagnostic.
      // Architect rejected walker's PASS as synthetic-event theater +
      // operator confirmed real Ctrl+C still doesn't copy. This logs
      // EVERY keydown that reaches the xterm handler so the operator's
      // next probe shows whether their Ctrl+C arrives at all (V3
      // event-order diagnosis) BEFORE we get to the copy decision.
      if (ev.type === 'keydown' && (ev.ctrlKey || ev.metaKey || ev.key === 'Insert')) {
        const sel = term.getSelection();
        console.log('[chepherd-term-handler] keydown key=' + ev.key + ' ctrl=' + ev.ctrlKey + ' meta=' + ev.metaKey + ' shift=' + ev.shiftKey + ' selectionLen=' + (sel ? sel.length : 0) + ' targetTag=' + (ev.target?.tagName || 'unknown'));
      }
      // Only intercept on KEY DOWN — keyup events shouldn't both copy
      // AND fire SIGINT.
      if (ev.type !== 'keydown') return true;
      if (held && ev.repeat) { ev.preventDefault(); return false; }
      held = false;
      if (ev.ctrlKey && !ev.shiftKey && !ev.altKey && !ev.metaKey && ev.keyCode === 77) {
        ev.preventDefault(); // some browsers have a use of their own for it
        door?.focus();
        return false;
      }
      if (looks && ev.key === 'Tab') return false; // nothing here needs it, so the page goes on with it
      const k = ev.key;
      const ctrl = ev.ctrlKey || ev.metaKey;
      const shift = ev.shiftKey;
      const sel = term.getSelection();
      const hasSel = !!sel && sel.length > 0;

      // Ctrl+Shift+C OR Ctrl+Insert → ALWAYS copy when there's a selection.
      // No selection = nothing to copy, fall through so the keystroke
      // reaches the PTY (harmless; no shell binding listens to these).
      if (ctrl && ((shift && (k === 'C' || k === 'c')) || k === 'Insert')) {
        console.log('[chepherd-term-handler] matched Ctrl+Shift+C / Ctrl+Insert — hasSel=' + hasSel);
        if (hasSel) { copySelectionToClipboard(sel); }
        return false;
      }
      // Ctrl+C — copy-if-selection-else-SIGINT (Option 2).
      if (ctrl && !shift && (k === 'c' || k === 'C')) {
        console.log('[chepherd-term-handler] matched Ctrl+C — hasSel=' + hasSel);
        if (hasSel) {
          copySelectionToClipboard(sel);
          // Clear selection so a subsequent Ctrl+C lands as SIGINT.
          try { term.clearSelection(); } catch {}
          return false;
        }
        // No selection — let xterm forward Ctrl+C to PTY as SIGINT.
        return true;
      }
      // Ctrl+V OR Ctrl+Shift+V OR Shift+Insert → paste.
      if ((ctrl && (k === 'v' || k === 'V')) || (shift && k === 'Insert')) {
        console.log('[chepherd-term-handler] matched Ctrl+V / Ctrl+Shift+V / Shift+Insert');
        // The browser pastes by itself, and xterm sends that: on a Mac with Cmd, elsewhere
        // with the others. For the rest the page does it.
        if (/^(Mac|iP)/.test(navigator.platform) !== ev.metaKey) { ev.preventDefault(); pasteFromClipboard(); }
        return false;
      }
      return true;
    });

    // #245 reopen v2 — document-level KEYBOARD ESCAPE HATCH. If a
    // keystroke reaches `document` with `ev.target` NOT inside this
    // terminal pane but xterm STILL has a selection, the operator's
    // real-keyboard Ctrl+C doesn't fire the handler above (focus is
    // outside xterm). Catch it at document level and route to our
    // copy path when xterm has a non-empty selection AND target isn't
    // an input/textarea (where the operator is typing for real).
    // Diagnostic-first: log every Ctrl+C at document level so the
    // operator's probe shows whether the event chain even reaches
    // here when xterm's handler doesn't fire.
    const docKeyHandler = (ev) => {
      if (ev.type !== 'keydown') return;
      if (!ev.ctrlKey && !ev.metaKey) return;
      if (ev.key !== 'c' && ev.key !== 'C' && ev.key !== 'v' && ev.key !== 'V' && ev.key !== 'Insert') return;
      const tag = ev.target?.tagName || 'unknown';
      const xtermSel = term ? term.getSelection() : '';
      const xtermHasSel = !!xtermSel && xtermSel.length > 0;
      const containedInTerminal = termContainer?.contains(ev.target);
      console.log('[chepherd-term-doc] keydown key=' + ev.key + ' ctrl=' + ev.ctrlKey + ' shift=' + ev.shiftKey + ' targetTag=' + tag + ' inTerminal=' + containedInTerminal + ' xtermSelLen=' + xtermSel.length);
      // Escape hatch: xterm has selection but focus is elsewhere AND
      // target isn't an input/textarea — operator probably wants the
      // xterm selection copied (clicked away after mouse-selecting).
      if ((ev.key === 'c' || ev.key === 'C') && !ev.shiftKey && xtermHasSel && !containedInTerminal &&
          tag !== 'INPUT' && tag !== 'TEXTAREA' && !ev.target?.isContentEditable) {
        console.log('[chepherd-term-doc] ESCAPE-HATCH: copying xterm selection from document-level handler');
        copySelectionToClipboard(xtermSel);
        ev.preventDefault();
      }
    };
    document.addEventListener('keydown', docKeyHandler, true);
    // Stash the cleanup on the term instance so attachTo()'s next-call
    // teardown can remove it (`if (term) { term.dispose(); term = null }`
    // doesn't auto-clean document listeners).
    term._chepherdDocKeyHandler = docKeyHandler;
  }

  // #245 reopen — operator reports copy still doesn't work despite
  // PR #249 shipping the smart-Ctrl+C wiring. Architect-spec'd RCA
  // candidates: V1 selection-empty / V2 navigator.clipboard rejected /
  // V3 event-order / V4 browser-block. The bug was: every code path
  // SILENTLY swallowed errors (try{}catch{}), so V2/V4 cases never
  // surfaced to the operator — they just saw "nothing happened" and
  // assumed the wiring was broken. This rewrite:
  //
  //   1. Diagnostic console.log at every checkpoint (operator can
  //      open DevTools and see which path fired + where it died).
  //   2. Toast on every failure with the actual error message —
  //      operator gets immediate feedback instead of silence.
  //   3. execCommand fallback: focus the textarea FIRST + check the
  //      return value (it returns false when the browser blocks).
  //      Pre-fix, the textarea was append→select→exec without focus,
  //      so xterm's input proxy retained focus and the wrong textarea
  //      was the copy source.
  //   4. Paste failure surfaces (was silently no-op when WS not OPEN).
  //
  // Refs #245.
  let toast = $state({ msg: '', kind: '', t: 0 });
  function showToast(msg, kind) {
    toast = { msg, kind, t: Date.now() };
    const id = toast.t;
    setTimeout(() => { if (toast.t === id) toast = { msg: '', kind: '', t: 0 }; }, 3000);
  }
  async function copySelectionToClipboard(text) {
    console.log('[chepherd-term] copy attempt — selectionLen=' + (text ? text.length : 0));
    if (!text) {
      console.warn('[chepherd-term] copy aborted — empty selection (V1)');
      return;
    }
    // Path A — modern Clipboard API.
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        console.log('[chepherd-term] copy ✓ via navigator.clipboard.writeText');
        showToast('Copied ' + text.length + ' chars', 'ok');
        return;
      } catch (e) {
        console.warn('[chepherd-term] navigator.clipboard.writeText rejected (V2):', e?.message || e);
        // Fall through to execCommand path.
      }
    } else {
      console.warn('[chepherd-term] navigator.clipboard.writeText unavailable (V4) — using execCommand fallback');
    }
    // Path B — legacy execCommand fallback. Must focus the textarea
    // BEFORE select() or xterm's input proxy retains focus and the
    // copy command lands on the wrong selection.
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.top = '0';
      ta.style.left = '0';
      ta.style.opacity = '0';
      ta.style.pointerEvents = 'none';
      ta.setAttribute('readonly', 'true');
      ta.setAttribute('tabindex', '-1');
      document.body.appendChild(ta);
      ta.focus();
      ta.select();
      ta.setSelectionRange(0, text.length);
      const ok = document.execCommand('copy');
      document.body.removeChild(ta);
      if (ok) {
        console.log('[chepherd-term] copy ✓ via document.execCommand');
        showToast('Copied ' + text.length + ' chars', 'ok');
      } else {
        console.error('[chepherd-term] document.execCommand("copy") returned false — browser blocked (V4)');
        showToast('Copy blocked by browser — check permissions', 'err');
      }
    } catch (e) {
      console.error('[chepherd-term] execCommand fallback threw:', e?.message || e);
      showToast('Copy failed: ' + (e?.message || 'unknown error'), 'err');
    }
  }
  export function paste() {
    term?.focus(); // the next key is for the program
    pasteFromClipboard();
  }
  async function pasteFromClipboard() {
    console.log('[chepherd-term] paste attempt — wsState=' + (ws ? ws.readyState : 'no-ws'));
    if (!typeIn) {
      console.warn('[chepherd-term] paste aborted — no connection');
      showToast('Paste failed: terminal not connected', 'err');
      return;
    }
    if (!navigator.clipboard || !navigator.clipboard.readText) {
      console.warn('[chepherd-term] navigator.clipboard.readText unavailable (V4)');
      showToast('Paste blocked: clipboard API unavailable', 'err');
      return;
    }
    try {
      const txt = await navigator.clipboard.readText();
      if (!txt) {
        console.log('[chepherd-term] paste no-op — clipboard empty');
        return;
      }
      if (!typeIn) throw new Error('terminal not connected');
      typeIn(txt);
      console.log('[chepherd-term] paste ✓ — sent ' + txt.length + ' chars to PTY');
      showToast('Pasted ' + txt.length + ' chars', 'ok');
    } catch (e) {
      console.error('[chepherd-term] navigator.clipboard.readText rejected (V2/V4):', e?.message || e);
      showToast('Paste failed: ' + (e?.message || 'permission denied'), 'err');
    }
  }

  // #245 — right-click context menu. Renders a tiny menu at the click
  // position; clicking outside dismisses. Items: Copy (enabled iff
  // term has a selection) + Paste (always enabled, will no-op when
  // clipboard is empty).
  let menuOpen = $state(false);
  let menuX = $state(0);
  let menuY = $state(0);
  let menuHasSelection = $state(false);
  function openCtxMenu(ev) {
    if (!term) return;
    ev.preventDefault();
    ev.stopPropagation(); // the pane has a menu of its own, and it would cover this one
    menuHasSelection = !!term.getSelection() && term.getSelection().length > 0;
    menuX = ev.clientX;
    menuY = ev.clientY;
    menuOpen = true;
  }
  function closeCtxMenu() { menuOpen = false; }
  async function menuCopy() {
    if (term) {
      const sel = term.getSelection();
      if (sel) await copySelectionToClipboard(sel);
    }
    menuOpen = false;
  }
  async function menuPaste() {
    await pasteFromClipboard();
    menuOpen = false;
  }

  // One stop for the keyboard on the way over the page: the button. Without it, the terminal itself.
  function nameIt() {
    const t = term?.textarea;
    if (!t) return;
    t.tabIndex = keys ? -1 : 0;
    t.setAttribute('aria-label', a.terminalOf(called));
    if (keys) t.setAttribute('aria-describedby', hint);
  }
  $effect(() => { keys; called; nameIt(); });
  function goIn() { held = true; term?.focus(); }

  $effect(() => { attachTo(myAgent, run); });
  // A terminal does not stay open longer than the sign-in, and does not try to come back.
  function signedOut() { giveUp?.('This terminal is closed. ' + refused); }
  $effect(() => { if (refused) signedOut(); });

  onMount(() => {
    // Watch for --ws-font changes on documentElement style attribute.
    fontObs = new MutationObserver(() => applyFontAndRefit());
    fontObs.observe(document.documentElement, { attributes: true, attributeFilter: ['style'] });
    themeObs = new MutationObserver(() => { if (term) term.options.theme = colours(); });
    themeObs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  });

  onDestroy(() => {
    turn++;
    if (ws) ws.close();
    if (resizeObs) resizeObs.disconnect();
    if (term) {
      if (term._chepherdDocKeyHandler) {
        try { document.removeEventListener('keydown', term._chepherdDocKeyHandler, true); } catch {}
      }
      closeTerminal(term);
    }
    if (fontObs) fontObs.disconnect();
    if (themeObs) themeObs.disconnect();
  });

  function pickAgent(ev) {
    const v = ev.target.value;
    if (!node) return;
    if (!node.config) node.config = {};
    node.config.agent = v;
    // Trigger re-attach
    attached = null;
  }
</script>

<!--
  No inner header — Pane.svelte's pane-header row now hosts the agent
  picker + Live/age/Ctx chips alongside the widget-pick + split/close.
  This widget renders only the xterm canvas, full height.
-->
<svelte:document onvisibilitychange={use} onkeydowncapture={seesKey} />
<div class="term-pane" class:keys data-agent={myAgent}>
  {#if keys}
    <div class="way">
      <button type="button" class="term-door" bind:this={door} onclick={goIn}>{a.goIn}<span class="heard"> {a.goInto(called)}</span></button>
      <span class="out" id={hint}>{a.goOut}</span>
    </div>
  {/if}
  <div
    class="term-body"
    tabindex="-1"
    bind:this={termContainer}
    onfocus={() => term?.focus()}
    oncontextmenu={openCtxMenu}
    onfocusin={use}
    onclickcapture={use}
    onkeydowncapture={use}
    ontouchstartcapture={(ev) => { finger = ev.touches[0]; }}
    ontouchmovecapture={moves}
  ></div>
  {#if ended}<div class="ended" role="status">{ended}</div>{/if}
  {#if menuOpen}
    <!-- #245 — full-screen invisible click-catcher dismisses the menu
         when the operator clicks anywhere outside it. -->
    <div class="ctx-backdrop" onclick={closeCtxMenu} role="presentation"></div>
    <div
      class="ctx-menu"
      style="left:{menuX}px; top:{menuY}px"
      role="menu"
      aria-label="Terminal context menu"
    >
      <button type="button" role="menuitem" onclick={menuCopy} disabled={!menuHasSelection}>
        Copy <span class="kbd">Ctrl+Shift+C</span>
      </button>
      <button type="button" role="menuitem" onclick={menuPaste}>
        Paste <span class="kbd">Ctrl+Shift+V</span>
      </button>
    </div>
  {/if}
  {#if toast.msg}
    <!-- #245 — clipboard feedback toast. Auto-dismisses after 3s.
         Operator-visible diagnostic for the silent-fail bug from PR #249. -->
    <div class="clipboard-toast" class:ok={toast.kind === 'ok'} class:err={toast.kind === 'err'} role="status" aria-live="polite">
      {toast.msg}
    </div>
  {/if}
</div>

<style>
  .term-pane { --way: 0px; display: flex; flex-direction: column; height: 100%; background: var(--bg); position: relative; }
  .keys { --way: 24px; }
  /* Below the terminal, and always as high, so that no terminal changes its size when the keyboard comes or goes.
     On the page it stands before it: the next Tab goes on behind the terminal. */
  .way { order: 1; flex: 0 0 var(--way); position: relative; overflow: hidden; padding: 0 0.4rem; color: var(--soft); font-size: var(--tiny); line-height: var(--way); white-space: nowrap; }
  .term-door { height: 100%; padding: 0 0.4rem; border: 0; background: none; color: var(--ink); font: inherit; outline-offset: -2px; }
  .term-door:not(:focus) { position: absolute; width: 1px; height: 1px; padding: 0; overflow: hidden; clip-path: inset(50%); }
  .term-pane:not(:has(.term-body:focus-within)) .out { display: none; }
  .term-body { flex: 1; padding: 0.3rem 0 0.3rem 0.4rem; min-height: 0; overflow: auto; box-sizing: content-box; }
  /* As big as the pane, and as the terminal when that is bigger, with room for its bar. */
  .term-body :global(.xterm) { min-height: 100%; min-width: max-content; }
  .term-body :global(.xterm-screen) { margin-right: 0.6rem; }
  /* Over the last lines, so that the screen keeps its size and what is on it. */
  .ended {
    position: absolute; left: 0; right: 0; bottom: var(--way);
    padding: 0.4rem 0.7rem;
    font-size: 0.8rem;
    color: var(--fg, #f5f5f5);
    background: var(--bg-elevated, #1a1a1a);
    border-top: 1px solid var(--border, #2a2a2a);
  }
  .term-body :global(.xterm-viewport) { height: 100% !important; }
  /* #245 — right-click context menu. position: fixed so menuX/menuY
     (clientX/Y from the pointer event) anchor correctly regardless of
     where the term-pane sits in the layout. */
  .ctx-backdrop {
    position: fixed; inset: 0;
    background: transparent;
    z-index: 50;
  }
  .ctx-menu {
    position: fixed;
    z-index: 51;
    min-width: 11rem;
    background: var(--bg-elevated, #1a1a1a);
    border: 1px solid var(--border, #2a2a2a);
    border-radius: 6px;
    padding: 0.25rem;
    box-shadow: 0 6px 20px rgba(0, 0, 0, 0.5);
    display: flex; flex-direction: column; gap: 0.1rem;
  }
  .ctx-menu button {
    display: flex; justify-content: space-between; align-items: center; gap: 0.7rem;
    padding: 0.45rem 0.6rem;
    background: transparent;
    border: 0;
    border-radius: 4px;
    color: var(--fg, #f5f5f5);
    font: inherit;
    font-size: 0.85rem;
    text-align: left;
    cursor: pointer;
  }
  .ctx-menu button:hover:not(:disabled) {
    background: rgba(135, 206, 235, 0.12);
  }
  .ctx-menu button:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
  /* #245 reopen — clipboard feedback toast. Auto-dismisses after 3s
     and renders top-right of the terminal pane. Operator-visible
     diagnostic for the silent-fail bug from PR #249: every clipboard
     code path used to swallow errors silently. */
  .clipboard-toast {
    position: absolute;
    top: 0.5rem;
    right: 0.7rem;
    z-index: 60;
    padding: 0.4rem 0.7rem;
    border-radius: 5px;
    font-size: 0.78rem;
    font-weight: 500;
    border: 1px solid;
    background: var(--bg-elevated, #1a1a1a);
    pointer-events: none;
    box-shadow: 0 4px 14px rgba(0, 0, 0, 0.45);
  }
  .clipboard-toast.ok  { color: var(--success, #4ade80); border-color: var(--success, #4ade80); }
  .clipboard-toast.err { color: var(--danger, #e74c3c); border-color: var(--danger, #e74c3c); }
  .kbd {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.72rem;
    color: var(--fg-muted, #888);
    background: var(--bg, #0a0a0a);
    padding: 0.1rem 0.35rem;
    border-radius: 3px;
    border: 1px solid var(--border, #2a2a2a);
  }
</style>
