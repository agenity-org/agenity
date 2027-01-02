// Bars: some things and how much of each, one under the other, all on one scale. The number stands behind its bar, so nothing
// has to be read off, and nothing depends on a colour. As the page's (web/src/components/state/Bars.svelte).
//
//   label   of what, for who does not see where it stands
//   bars    more: what one reads second. needs: it waits for this person. onPress: opens it. tail: what can be done besides
//   line    a value that all are compared with: a thin line through each row, 0 for none
//   slim    they stand in a panel of Home
import type { ReactNode } from 'react';
import { Pressable, useWindowDimensions, View } from 'react-native';
import { SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const LARGE = 1.3; // with larger letters than this the name stands over its bar
const useStyles = styles((c) => ({
  bar: { minHeight: 34, paddingVertical: 5, flexDirection: 'row', alignItems: 'center', columnGap: SPACE[2] }, tap: { minHeight: SIZE.tap }, pressed: { backgroundColor: c.tint },
  name: { width: '35%' }, track: { flex: 1, height: 22 }, says: { width: '31%' }, saysLarge: { width: '42%' }, in: { height: '100%', minWidth: 2, backgroundColor: c.ink }, slim: { height: 10 }, inSlim: { borderRadius: 5, backgroundColor: c.burn }, needs: { backgroundColor: c.red }, calls: { color: c.red },
  line: { position: 'absolute', top: -5, bottom: -5, width: 2, marginLeft: -1, backgroundColor: c.edge }, wrap: { flexWrap: 'wrap' }, whole: { width: '100%' }, under: { paddingBottom: SPACE[2], gap: SPACE[2], alignItems: 'flex-start' },
}));

export type One = { id: string | number; name: string; value: number; says: string; more?: string; needs?: boolean; onPress?(): void; tail?: ReactNode };
export function Bars({ label, bars, line = 0, slim }: { label: string; bars: One[]; line?: number; slim?: boolean }) {
  const s = useStyles(), large = useWindowDimensions().fontScale > LARGE, most = Math.max(line, ...bars.map((b) => b.value)) || 1;
  const part = (value: number) => `${(Math.max(0, value) / most) * 100}%` as const;
  return (
    <View role="list" aria-label={label}>
      {bars.map((b) => {
        const inside = (
          <>
            <View style={[s.name, large && s.whole]}><Text of="strong">{b.name}</Text></View>
            <View style={[s.track, slim && s.slim]} aria-hidden testID="bar">{b.value > 0 ? <View style={[s.in, slim && s.inSlim, b.needs && s.needs, { width: part(b.value) }]} /> : null}{line ? <View style={[s.line, { left: part(line) }]} /> : null}</View>
            <View style={[s.says, large && s.saysLarge]}><Text>{b.says}</Text></View>
          </>
        );
        return (
          <View key={b.id} role="listitem">
            {b.onPress ? <Pressable role="button" onPress={b.onPress} style={({ pressed }) => [s.bar, s.tap, large && s.wrap, pressed && s.pressed]}>{inside}</Pressable> : <View style={[s.bar, large && s.wrap]}>{inside}</View>}
            {b.more || b.tail ? <View style={s.under}>{b.more ? <Text of="small" soft={!b.needs} style={b.needs && s.calls}>{b.more}</Text> : null}{b.tail}</View> : null}
          </View>
        );
      })}
    </View>
  );
}
