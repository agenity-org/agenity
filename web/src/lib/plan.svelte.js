// Whose plan stands open over the page. Its sheet is in WsPlan.svelte, and the question whether the plan may hold opens it too.
import { live } from "./live.svelte.js";

let lead = $state("");
export const planOf = () => lead;
export const readPlan = (name) => { lead = name; };
/** Leads to where an agent that has used its money gets more: the line over the page (WsPlan.svelte). */
export const toMoney = (name) => document.getElementById(moneyOf(name))?.focus();
export const moneyOf = (name) => `money-${name}`;
/** The plan of this agent, when it has one that somebody can read. */
export const hasPlan = (name) => !!live.sessions.find((s) => s.name === name)?.plan?.how;
