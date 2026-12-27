// The conversation aloud of this page. WsAloud holds it, so it goes on while the person looks at
// another tab. Talk and the first screen begin it.
export const aloud = $state({
  team: "", // with whom, "" when there is none
  listens: false, // what is possible here
  reads: false,
  /** Begins it, in a click. The messages are those the person knows already, null: all that are there. */
  start: (_team, _messages) => {},
});
