// KindSign: which kind of ticket this is, the same sign and colour on every page. As the page's (web/src/parts).
import { View } from 'react-native';
import parts from '../../../../web/src/words/parts.js';
import { useLook } from '../theme';
import { Icon } from './Icon';

const names = parts.kinds as Record<string, string>;
type Kind = 'story' | 'bug' | 'test' | 'text' | 'research' | 'epic';
export function KindSign({ kind = 'story' }: { kind?: string }) {
  const c = useLook(), is = (Object.hasOwn(names, kind) ? kind : 'story') as Kind, colour = { story: c.good, bug: c.red, test: c.sea, text: c.purple, research: c.warn, epic: c.ink }[is];
  return <View role="img" aria-label={names[is]}><Icon name={is} size={18} color={colour} /></View>;
}
