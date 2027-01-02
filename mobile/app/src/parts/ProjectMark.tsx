// ProjectMark: the small square in the colour of a project, as the page's (web/src/parts). Its name always stands beside it.
import { useMemo } from 'react';
import { View } from 'react-native';
import { coloursOf } from '../../../../web/src/lib/agentIdentity.js';
import { useProject } from '../project';
import { useLook } from '../theme';

export function ProjectMark({ name = '' }: { name?: string }) {
  const c = useLook(), { names } = useProject(), key = names.join('\n'), colours = useMemo(() => coloursOf(names), [key]), is = colours.get(name);
  return <View style={{ width: 12, height: 12, borderRadius: 4, backgroundColor: is === undefined ? c.edge : c.names[is] }} aria-hidden />;
}
