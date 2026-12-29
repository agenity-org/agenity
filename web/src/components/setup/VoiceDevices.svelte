<!--
  VoiceDevices: the microphone and the speaker of a conversation aloud, with a bar that shows
  whether the microphone hears something. It opens the microphone in a click, and lets go of it
  when it is closed.

  Props:
    listener   who turns speech into text, "" for the browser
    speaker    who reads out, "" for the browser
  close() lets go of the microphone
-->
<script>
  import { onDestroy } from "svelte";
  import { canChooseSpeaker, canHearChosen } from "../../lib/devices.js";
  import { canRecord, lookAt, mayPlay } from "../../lib/speech.js";
  import DeviceChoice from "../ws/DeviceChoice.svelte";
  import MicLevel from "../ws/MicLevel.svelte";

  let { listener = "", speaker = "" } = $props();
  let on = $state(false), name = $state(""), level = $state(0), trouble = $state("");
  let stop = null;

  function open() {
    stop?.();
    trouble = name = ""; level = 0; on = true;
    mayPlay(); // in this click, else the browser measures nothing
    stop = lookAt({
      onMicrophone: (n) => { name = n || "the microphone"; },
      onLevel: (l) => { level = l; },
      onTrouble: (why) => { trouble = why; name = ""; stop = null; },
    });
  }
  export function close() { stop?.(); stop = null; on = false; }
  onDestroy(close);
</script>

{#if canRecord()}
  <div class="devices" data-testid="voice-devices">
    {#if !on}
      <button type="button" onclick={open}>Microphone and speaker</button>
    {:else}
      {#if listener || canHearChosen()}<DeviceChoice kind="audioinput" look={name} onchange={open} />
      {:else}<small>Your browser always listens with the standard microphone. You choose that one in the settings of your computer.</small>{/if}
      {#if name}
        <p>Say something: the bar moves when {name} hears you.</p>
        {#key name}<p><MicLevel {level} {name} /></p>{/key}
      {/if}
      {#if trouble}<p class="bad" role="alert">{trouble} <button type="button" onclick={open}>Try again</button></p>{/if}
      {#if speaker && canChooseSpeaker()}<DeviceChoice kind="audiooutput" look={name} />
      {:else}<small>{speaker ? "This browser" : "Your browser"} always speaks through the standard speaker. You choose that one in the settings of your computer.</small>{/if}
      <button type="button" onclick={close}>Done</button>
    {/if}
  </div>
{/if}

<style>
  .devices { display: grid; gap: 0.5rem; justify-items: start; width: 100%; }
  p { margin: 0; color: inherit; }
  small { display: block; font-size: 0.85rem; color: var(--calm-fg-muted); }
  .bad { color: var(--calm-danger-text, #e74c3c); }
  button { min-height: 32px; padding: 0.2rem 0; border: 0; background: none; color: var(--calm-accent-2-text, #87ceeb); font: inherit; text-decoration: underline; cursor: pointer; }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
</style>
