// Follows: notes where in the app the person is (../where.ts). It shows nothing, and stands once, in ../app/_layout.tsx: so nothing
// else is drawn again when they go elsewhere.
import { useGlobalSearchParams, usePathname } from 'expo-router';
import { useEffect } from 'react';
import { useHome } from '../home';
import { itself, useApp } from '../store';
import { isAt, type Asked } from '../where';
import { useProject } from './Which';

export function Follows() {
  const path = usePathname(), { name, team, number, whose } = useGlobalSearchParams<Asked>(), { home } = useHome(), { team: shown } = useProject(), above = useApp((a) => itself(a.chats)?.name);
  const project = home?.all && /^\/(home)?$/.test(path) ? '' : shown; // Home can show all of them, the other places show one
  useEffect(() => { isAt(path, { name, team, number, whose }, project, above); }, [path, name, team, number, whose, project, above]);
  return null;
}
