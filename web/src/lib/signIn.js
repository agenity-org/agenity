// The subscriptions that a person signs in to, by the kind of their accounts in the register. Each
// has a program of its maker that does it, in a window, and keeps it (internal/runtime/signers.go).
import w from '../words/setup.js';

export const SIGN_INS = {
  'claude-oauth': {
    maker: 'Claude', program: 'Claude Code', agent: 'claude-code', command: 'claude auth login', brings: true, // a code from its page into the window
    ...w.signIns.claude,
  },
  chatgpt: {
    maker: 'ChatGPT', program: 'Codex', agent: 'codex', command: 'codex login',
    ...w.signIns.chatgpt,
  },
};

/** The kind of an account that names none. */
export const FIRST = 'claude-oauth';
/** The one of a kind, Claude's where none is named. */
export const signInOf = (kind) => SIGN_INS[kind] ?? SIGN_INS[FIRST];

/** The kind that an agent works with, by its program. */
export const kindOf = (s) => Object.keys(SIGN_INS).find((k) => SIGN_INS[k].agent === (s?.agent_slug || s?.agent)) ?? 'claude-oauth';

export const makerOf = (s) => signInOf(kindOf(s)).maker;
