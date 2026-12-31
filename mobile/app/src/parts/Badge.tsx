// Badge: how many things wait for this person, and nothing else: no news, no progress. None: no badge. As the page's (web/src/parts).
import { View } from 'react-native';
import { styles } from '../theme';
import { w } from '../words';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { minWidth: 21, minHeight: 21, paddingHorizontal: 5, borderRadius: 11, alignItems: 'center', justifyContent: 'center', alignSelf: 'center', backgroundColor: c.badge },
  n: { color: c.onBadge, textAlign: 'center' }, dot: { width: 11, height: 11, borderRadius: 6, backgroundColor: c.badge },
}));
export function Badge({ count = 0 }: { count?: number }) {
  const s = useStyles();
  return count > 0 ? <View style={s.all} role="img" aria-label={w.parts.forYou(count)}><Text of="tiny" style={s.n}>{count > 99 ? '99+' : count}</Text></View> : null;
}
/** Something needs this person that is no question and has no number. What it is stands beside it, or in the name of what has the dot. */
export const Dot = () => <View style={useStyles().dot} aria-hidden />;
