// The subscriptions that a person signs in to, by the kind of their accounts in the register. Each
// has a program of its maker that does it, in a window, and keeps it (internal/runtime/signers.go).
export const SIGN_INS = {
  'claude-oauth': {
    maker: 'Claude', program: 'Claude Code', agent: 'claude-code', command: 'claude auth login', brings: true, // a code from its page into the window
    how: 'Open its link and sign in. If you get a code, paste it here and press Enter.',
  },
  chatgpt: {
    maker: 'ChatGPT', program: 'Codex', agent: 'codex', command: 'codex login',
    how: 'Open its link, sign in, and type the code that stands here into that page.',
    first: 'If ChatGPT refuses the code, switch on “device code” in its settings, under Security, and try again.',
  },
};

/** The one of a kind, Claude's where none is named. */
export const signInOf = (kind) => SIGN_INS[kind] ?? SIGN_INS['claude-oauth'];

/** The kind that an agent works with, by its program. */
export const kindOf = (s) => Object.keys(SIGN_INS).find((k) => SIGN_INS[k].agent === (s?.agent_slug || s?.agent)) ?? 'claude-oauth';

export const makerOf = (s) => signInOf(kindOf(s)).maker;
