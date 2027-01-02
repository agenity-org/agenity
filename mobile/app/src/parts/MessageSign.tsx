// MessageSign: what kind of message it is, as a sign on its own ground, the same everywhere. As the page's (web/src/parts).
import { View } from 'react-native';
import { ROUND, styles, type Look } from '../theme';
import { w } from '../words';
import { Icon, type Sign } from './Icon';

const SIGNS: Record<string, [Sign, keyof Look, keyof Look]> = { question: ['question', 'sun', 'onSun'], approval: ['approve', 'warnWash', 'warn'], task: ['task', 'tint', 'sea'], look: ['look', 'goodWash', 'good'], answer: ['reply', 'tint', 'soft'], news: ['news', 'tint', 'soft'] };
const useStyles = styles(() => ({ all: { width: 32, height: 32, borderRadius: ROUND['round-s'], alignItems: 'center', justifyContent: 'center' } }));
export function MessageSign({ kind }: { kind: string }) {
  const s = useStyles(), [sign, ground, ink] = SIGNS[kind] ?? SIGNS.news;
  return <View style={[s.all, { backgroundColor: s.c[ground] as string }]} role="img" aria-label={(w.parts.messages as Record<string, string>)[kind]}><Icon name={sign} size={18} color={s.c[ink] as string} /></View>;
}
