import { askService } from "./speech.js";
import { waysOf } from "./voice.js";

let ways = $state.raw(null);
/** How this page listens and reads, see waysOf. null before the daemon has said who does it. */
export const waysNow = () => ways;
/** Asks the daemon again: at the start of a conversation, and anew after another choice. */
export async function askWays(anew = false) { return (ways = waysOf(await askService(), anew)); }

// The conversation aloud of this page. WsAloud holds it, so it goes on while the person looks at
// another tab. The Chat and the first screen begin it.
export const aloud = $state({
  agent: "", // with whom, "" when there is none
  title: "", // what the person calls that agent
  live: false, // the quick one, which begins with Agenity itself: short pauses, and one can speak into it
  muted: false, // the microphone is off, and the conversation goes on: the answers are still read out
  listens: false, // what is possible here
  reads: false,
  /** Begins it, in a click. The messages are those the person knows already, null: all that are there. */
  start: (_agent, _messages, _title, _how) => {}, // how: { live }
  /** Agenity connects the person with somebody else: the live conversation goes on with them. */
  goesTo: (_agent) => {},
  stop: () => {},
  /** Turns the microphone off, or on again. */
  mute: () => {},
  /** Something was chosen in the settings: it goes on with that. */
  anew: () => {},
});
