// Follows: notes where in the app the person is (../where.ts). It shows nothing, and stands once, in ../app/_layout.tsx: so nothing
// else is drawn again when they go elsewhere.
import { useGlobalSearchParams, usePathname } from 'expo-router';
import { useEffect } from 'react';
import { itself, useApp } from '../store';
import { isAt, type Asked } from '../where';
import { useProject } from '../project';

export function Follows() {
  const path = usePathname(), { name, team, number, whose, part } = useGlobalSearchParams<Asked>(), { project: chosen, team: shown } = useProject(), above = useApp((a) => itself(a.chats)?.name);
  const project = /^\/(home|inbox.*|agents|artifact.*)?$/.test(path) || path === '/library' && (!part || part === 'artifacts') ? chosen : shown; // these can show all of them, the other places show one
  useEffect(() => { isAt(path, { name, team, number, whose, part }, project, above); }, [path, name, team, number, whose, part, project, above]);
  return null;
}
