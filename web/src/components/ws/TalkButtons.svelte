<!--
  TalkButtons: the microphone and the sound wave, all that a conversation aloud needs. They stand in the
  message box; where there is none, WsAloud shows the same two at the edge of the page.
  The wave begins and ends the live conversation with Agenity itself, and the microphone is turned off and
  on during it. Outside of it the microphone speaks with the agent of the chat, and ends that. With "hold to
  record" one holds it while one speaks, and a tap on it ends the conversation with that agent.

  Props:
    chat   the open one; without it the one with whom the person speaks
    rows   its messages, as the person has them in front of them
-->
<script>
  import { aloud } from "../../lib/aloud.svelte.js";
  import { chatOf, fullTitle, itself, page } from "../../lib/chats.svelte.js";
  import { w } from "../../words/index.js";
  import MicButton from "./MicButton.svelte";

  const t = w.aloud;
  let { chat = undefined, rows = null } = $props();
  const who = $derived(chat ?? chatOf(aloud.agent) ?? { name: aloud.agent });
  const speaks = $derived(!!aloud.agent && !aloud.live && aloud.agent === who.name);
  const holds = $derived(aloud.hold && (aloud.live || speaks));
  const called = $derived(who.lead ? t.aLead : who.name);
  const label = $derived(holds ? (speaks ? t.holdOrStop : t.hold)
    : (aloud.live || speaks) && aloud.off ? t.turnOn
    : aloud.live ? t.turnOff : (speaks ? t.stop : t.begin)(called));

  let button = $state();
  // Then the space bar is that of the microphone.
  $effect(() => { if (holds && !document.activeElement?.closest("[role=dialog]")) button?.focus(); });

  let down = false; // this press has recorded something, so the click at its end is none
  function press(e) {
    if (!holds || e.button !== 0) return;
    e.currentTarget.setPointerCapture?.(e.pointerId);
    down = true;
    aloud.press();
  }
  function release() { if (down) aloud.release(); }
  /** In the click: some browsers listen only then. */
  function talk(e) {
    const was = down && e.detail !== 0;
    down = false;
    if (was) return;
    // Enter, or a program that presses buttons for the person, cannot hold it: once begins, once more ends.
    if (holds) return aloud.held ? aloud.release() : aloud.press();
    if (aloud.live || (speaks && aloud.off)) return aloud.mute();
    if (speaks) return aloud.stop();
    aloud.start(who.name, rows, fullTitle(who));
  }
  /** The live conversation begins with Agenity itself, whatever chat is open. */
  function live() {
    if (aloud.live) return aloud.stop();
    const { name } = itself();
    aloud.start(name, null, name, { live: true });
    page.turnsTo(name);
  }
</script>

{#if aloud.live || speaks || !(who.itself && itself())}
  <MicButton bind:button {label} off={aloud.off && (aloud.live || speaks)} level={aloud.live || speaks ? aloud.level : 0} data-hold={holds || undefined} data-hears={(aloud.hears && (aloud.live || speaks)) || undefined}
    pressed={holds ? aloud.held : aloud.live ? aloud.off : speaks && !aloud.off} onclick={talk}
    onpointerdown={press} onpointerup={release} onpointercancel={() => { release(); down = false; }} oncontextmenu={(e) => { if (holds) e.preventDefault(); }}
    data-testid={aloud.live ? "chat-mute" : "talk-aloud"} />
{/if}
{#if itself()}
  <MicButton wave label={aloud.live ? t.endLive : t.live} word={aloud.live && chat ? t.end : ''} pressed={aloud.live} onclick={live} data-testid="talk-live" />
{/if}
