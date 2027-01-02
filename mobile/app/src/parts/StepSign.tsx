// StepSign: how one step of a ticket is, as a sign (docs/adr/0082). `is` is one of the words of web/src/lib/backlog.js, standsAt; what
// it says stands beside it in words, so nobody has to know the sign. As the page's (web/src/components/board).
import { View } from 'react-native';
import { ROUND, SIZE, styles } from '../theme';
import { Icon, type Sign } from './Icon';

const BIG = 28, SIGN: Record<string, Sign> = { passed: 'check', failed: 'close', runs: 'reload', asks: 'question', unseen: 'question' };
const useStyles = styles((c) => ({
  cell: { width: BIG, height: BIG, borderRadius: ROUND.round * 2, alignItems: 'center', justifyContent: 'center' }, ring: { borderWidth: SIZE.stroke, borderColor: c.sun },
  passed: { backgroundColor: c.sun }, now: { borderWidth: 3, borderColor: c.sun }, failed: { borderWidth: SIZE.stroke, borderColor: c.warn }, asks: { backgroundColor: c.red },
  dot: { width: 10, height: 10, borderRadius: 5, backgroundColor: c.sun }, small: { width: 8, height: 8, borderRadius: 4, backgroundColor: c.edge }, line: { width: 12, height: 2, backgroundColor: c.edge },
}));
export function StepSign({ is }: { is: string }) {
  const s = useStyles(), sign = SIGN[is], colour = is === 'passed' ? s.c.onSun : is === 'asks' ? s.c.ground : is === 'failed' ? s.c.warn : is === 'unseen' ? s.c.soft : s.c.ink;
  const inside = sign ? <Icon name={sign} size={16} color={colour} /> : is === 'now' ? <View style={s.dot} /> : ['skipped', 'spared'].includes(is) ? <View style={s.line} /> : ['waits', 'lacks'].includes(is) ? null : <View style={s.small} />;
  return <View aria-hidden style={[s.cell, ['runs', 'waits'].includes(is) && s.ring, is === 'passed' && s.passed, is === 'now' && s.now, is === 'failed' && s.failed, is === 'asks' && s.asks]}>{inside}</View>;
}
