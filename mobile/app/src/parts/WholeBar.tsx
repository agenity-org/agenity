// WholeBar: how far a whole is, and what the rest of it is made of: done, in this sprint, with points, and without an estimate. As the
// page's (web/src/components/board).
//
//   whole    { tickets, points, parts }
//   sprint   a sprint runs, so its part is called that
//   small    the bar alone, beside words that say the same
import { View } from 'react-native';
import { Defs, Pattern, Rect, Svg } from 'react-native-svg';
import { useId } from 'react';
import w from '../../../../web/src/words/board.js';
import { wayOf, type Whole } from '../table';
import { SPACE, styles, type Look } from '../theme';
import { Text } from './Text';

const useStyles = styles(() => ({
  all: { gap: SPACE[2] }, says: { flexDirection: 'row', flexWrap: 'wrap' }, bar: { height: 18, flexDirection: 'row', gap: 2, borderRadius: 6, overflow: 'hidden' }, small: { height: 8, borderRadius: 4 }, part: { minWidth: 3, flexBasis: 0 },
  names: { flexDirection: 'row', flexWrap: 'wrap', columnGap: SPACE[4], rowGap: SPACE[1] }, one: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, sign: { width: 12, height: 12, borderRadius: 3, overflow: 'hidden' }, strong: { flexShrink: 1 },
}));
const colourOf = (c: Look, id: string) => ({ done: c.sun, now: c.sunNow, ready: c.sunReady } as Record<string, string>)[id] ?? c.stripe[1];

/** A guess is hatched: it is told from the others without its colour. */
function Hatched() {
  const s = useStyles(), id = useId().replace(/\W/g, '');
  return <Svg width="100%" height="100%"><Defs><Pattern id={id} width={8} height={8} patternUnits="userSpaceOnUse" patternTransform="rotate(-45)"><Rect width={8} height={8} fill={s.c.stripe[1]} /><Rect width={4} height={8} fill={s.c.stripe[0]} /></Pattern></Defs><Rect width="100%" height="100%" fill={`url(#${id})`} /></Svg>;
}

export function WholeBar({ whole, sprint, small }: { whole: Whole; sprint?: boolean; small?: boolean }) {
  const s = useStyles(), is = wayOf(whole), parts = is.parts.filter(([, n]) => n > 0);
  const name = (id: string) => (id === 'now' && !sprint ? w.partsAlone.now : id === 'ready' && is.unit === 'ticket' ? w.partsAlone.ready : (w.parts as Record<string, string>)[id]);
  const bar = <View style={[s.bar, small && s.small]} aria-hidden testID="whole-bar">{parts.map(([id, n]) => <View key={id} style={[s.part, { flexGrow: n, backgroundColor: colourOf(s.c, id) }]}>{id === 'unsized' ? <Hatched /> : null}</View>)}</View>;
  if (small) return bar;
  return (
    <View style={s.all} testID="whole">
      <Text>{w.progress(is.done, is.all, is.unit).map((part, i) => (i % 2 ? ` ${part} ` : <Text key={i} of="name">{part}</Text>))}</Text>
      {bar}
      <View role="list" style={s.names}>{parts.map(([id, n]) => <View key={id} role="listitem" style={s.one}><View style={[s.sign, { backgroundColor: colourOf(s.c, id) }]} aria-hidden>{id === 'unsized' ? <Hatched /> : null}</View><Text of="small" style={s.strong}>{name(id)} <Text of="strong">{w.say(n)}</Text></Text></View>)}</View>
    </View>
  );
}
