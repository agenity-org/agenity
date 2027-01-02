// Tabs: the parts of one page, in one row that slides where there is no room for all. As the page's (web/src/parts).
//
//   label      what they are the parts of, for who does not see it
//   options    [{ id, label, count }]
//   value      the ID of the open one
//   onchange   (id)
import { useEffect, useRef, type ComponentRef } from 'react';
import { Pressable, ScrollView, View } from 'react-native';
import { feel } from '../feel';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({
  out: { marginHorizontal: SIZE.side, borderRadius: ROUND.round, backgroundColor: c.tint, alignSelf: 'flex-start', maxWidth: '100%', overflow: 'hidden' }, all: { padding: 3, gap: 2 }, side: { paddingEnd: SIZE.side * 2 },
  one: { minHeight: SIZE.tap, paddingHorizontal: SPACE[3], paddingVertical: SPACE[1], borderRadius: 9, flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, on: { backgroundColor: c.ground, boxShadow: `0 1px 3px ${c.edge}` },
}));
export type Tab<T extends string = string> = { id: T; label: string; count?: number };
export function Tabs<T extends string>({ label, options, value, onchange }: { label: string; options: Tab<T>[]; value: T; onchange(id: T): void }) {
  const s = useStyles(), row = useRef<ComponentRef<typeof ScrollView>>(null), at = useRef<Record<string, number>>({});
  const shows = (animated: boolean) => { const x = at.current[value]; if (x !== undefined) row.current?.scrollTo({ x: Math.max(0, x - SPACE[6]), animated }); };
  useEffect(() => shows(true), [value]);
  return (
    <View style={s.side}><View style={s.out}>
      <ScrollView ref={row} horizontal showsHorizontalScrollIndicator={false} onContentSizeChange={() => shows(false)} contentContainerStyle={s.all} role="tablist" aria-label={label}>
        {options.map((o) => (
          <Pressable key={o.id} role="tab" aria-selected={o.id === value} onLayout={(e) => { at.current[o.id] = e.nativeEvent.layout.x; if (o.id === value) shows(false); }} style={[s.one, o.id === value && s.on]} onPress={() => { if (o.id !== value) { feel.tap(); onchange(o.id); } }}>
            <Text of="strong" soft={o.id !== value} numberOfLines={1}>{o.label}</Text>{o.count ? <Text of="small" soft>{o.count}</Text> : null}
          </Pressable>
        ))}
      </ScrollView>
    </View></View>
  );
}
