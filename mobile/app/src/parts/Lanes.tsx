// Lanes: the columns of the board beside each other, one of them in sight with the edges of its neighbours. It begins at what is in
// work, or else where the tickets are.
//
//   lanes   [{ id, title, says, work, inside }]. work: here lies what is in work. some: something lies here
import { useDeferredValue, useRef, type ComponentRef, type ReactNode } from 'react';
import { ScrollView, useWindowDimensions, View } from 'react-native';
import { SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

export type Lane = { id: string; title: string; says: string; heard?: string; work: boolean; some: boolean; inside: ReactNode };
const useStyles = styles((c) => ({
  all: { paddingHorizontal: SIZE.side, gap: SPACE[3], alignItems: 'flex-start' }, lane: { backgroundColor: c.tint, padding: SPACE[3], gap: SPACE[2] }, head: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'baseline', gap: SPACE[2] },
}));
export function Lanes({ lanes }: { lanes: Lane[] }) {
  const s = useStyles(), screen = useWindowDimensions().width, wide = Math.min(340, Math.round(screen * 0.78)), row = useRef<ComponentRef<typeof ScrollView>>(null), first = useRef(true);
  const some = lanes.findIndex((c) => c.some), work = lanes.findIndex((c) => c.work), begin = lanes[work]?.some || some < 0 ? Math.max(0, work) : some;
  const shown = useDeferredValue(lanes, lanes.slice(0, begin + 2)); // those that one sees first stand first
  const begins = () => { if (first.current) { first.current = false; row.current?.scrollTo({ x: Math.max(0, begin * (wide + SPACE[3]) - (screen - wide) / 2 + SIZE.side), animated: false }); } };
  return (
    <ScrollView ref={row} horizontal onContentSizeChange={begins} snapToInterval={wide + SPACE[3]} decelerationRate="fast" contentContainerStyle={s.all} testID="board">
      {shown.map((c) => (
        <View key={c.id} role="region" aria-label={c.heard ?? c.title} style={[s.lane, { width: wide }]} testID="lane">
          <View style={s.head}><Text of="name" role="heading">{c.title}</Text><Text of="small" soft>{c.says}</Text></View>
          {c.inside}
        </View>
      ))}
    </ScrollView>
  );
}
