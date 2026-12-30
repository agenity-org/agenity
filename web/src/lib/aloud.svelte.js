import { askService } from "./speech.js";
import { waysOf } from "./voice.js";

let ways = $state.raw(null);
/** How this page listens and reads, see waysOf. null before the daemon has said who does it. */
export const waysNow = () => ways;
/** Asks the daemon again: at the start of a conversation, and anew after another choice. */
export async function askWays(anew = false) { return (ways = waysOf(await askService(), anew)); }

// The conversation aloud of this page. WsAloud holds it, so it goes on while the person looks at
// another tab. The Chat and the first screen begin it, and the message box of the Chat shows it.
export const aloud = $state({
  agent: "", // with whom, "" when there is none
  title: "", // what the person calls that agent
  live: false, // the quick one, which begins with Agenity itself: short pauses, and one can speak into it
  muted: false, // the person has turned the microphone off, and the conversation goes on: the answers are still read out
  off: false, // nobody listens: it is turned off, or does not work, or nobody has spoken for a while
  hold: false, // the person holds a button while they speak
  held: false, // and does so now
  hears: false, // they are speaking
  level: 0, // how loud it is at the microphone, 0 to 1
  speaks: false, // an answer is read out, or will be in a moment
  says: "", // what happens, in few words: the empty message box shows it
  lines: [], // what the person has to know: { text, said, again, close }
  boxes: 0, // so many message boxes are on the page
  listens: false, // what is possible here
  reads: false,
  /** Begins it, in a click. The messages are those the person knows already, null: all that are there. */
  start: (_agent, _messages, _title, _how) => {}, // how: { live }
  /** Agenity connects the person with somebody else: the live conversation goes on with them. */
  goesTo: (_agent) => {},
  /** The person has opened this chat: with the one of Agenity a live conversation comes back to it. */
  opens: (_agent) => {},
  stop: () => {},
  /** Turns the microphone off, or on again. */
  mute: () => {},
  /** Nothing more of this answer is read out. */
  quiet: () => {},
  /** The person holds the button, and lets go. */
  press: () => {},
  release: () => {},
  /** Something was chosen in the settings: it goes on with that. */
  anew: () => {},
});
