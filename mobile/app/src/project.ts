// The project that the app shows: the one that the filter above every place has (parts/Top.tsx, docs/adr/0089).
import { useHome } from './home';
import { projectsOf, useApp } from './store';

/**
 * names: all of them. project: the chosen one, '' while all of them are shown; the only one is always chosen.
 * team: the one that a place shows which can show only one, '' where there is none. known: they have been read.
 */
export function useProject() {
  const chats = useApp((a) => a.chats), { home, project: asked } = useHome();
  const names = home?.names?.filter(Boolean) ?? projectsOf(chats);
  const project = asked && names.includes(asked) ? asked : asked === undefined && home && !home.all && home.name ? home.name : names.length === 1 ? names[0] : '';
  return { names, project, team: project || names[0] || '', known: !!home || !!chats };
}
