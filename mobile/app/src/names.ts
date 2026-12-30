import { fnv1a } from '../../../web/src/lib/agentIdentity.js';
import { called } from './tongue';

// "Deutsch (Österreich)" for "de-AT", in the language itself, so that everybody finds their own.
export function languageName(code: string, inThe = code) {
  try {
    const name = called(code, inThe);
    if (name && name !== code) return name[0].toLocaleUpperCase(inThe) + name.slice(1);
  } catch { /* this phone knows no names */ }
  return code;
}
/** That of the phone, when none is chosen. */
export const phoneLanguage = () => { try { return Intl.DateTimeFormat().resolvedOptions().locale; } catch { return 'en-US'; } };

const PROGRAMS: Record<string, string> = { 'claude-code': 'Claude Code', opencode: 'OpenCode', 'qwen-code': 'Qwen Code', 'gemini-cli': 'Gemini CLI', copilot: 'GitHub Copilot', aider: 'Aider', 'cursor-agent': 'Cursor' };
/** What an agent runs on, for a person: "Claude Opus 5.6" for "claude-opus-5-6", and the program where no model is known. */
export function runsOn(model = '', program = '') {
  const id = model.split('/').pop() ?? '';
  const claude = /^claude-([a-z]+)-(\d+)(?:-(\d)(?!\d))?/.exec(id);
  if (claude) return `Claude ${claude[1][0].toUpperCase()}${claude[1].slice(1)} ${claude[2]}${claude[3] ? '.' + claude[3] : ''}`;
  return id || PROGRAMS[program] || program;
}

/** The colour of a name, the same as on the page. */
export const nameColor = (name: string, colors: string[]) => colors[fnv1a(name) % colors.length];
