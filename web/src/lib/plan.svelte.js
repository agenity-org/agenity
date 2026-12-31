// Whose plan stands open over the page. Its sheet is in WsPlan.svelte, and the question whether the plan may hold opens it too.
import { live } from "./live.svelte.js";

let lead = $state("");
export const planOf = () => lead;
export const readPlan = (name) => { lead = name; };
/** The plan of this agent, when it has one that somebody can read. */
export const hasPlan = (name) => !!live.sessions.find((s) => s.name === name)?.plan?.how;
