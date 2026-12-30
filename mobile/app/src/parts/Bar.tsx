// Bar: how much of something is used or done. The numbers always stand beside it: the bar alone says nothing exact.
// As the page's (web/src/parts).
//
//   label   of what: "Memory"
//   part    0 to 1
//   says    the number in words: "1.1 of 4 GB"
//   more    what follows from it
//   needs   it is so full that this person has to do something: red
import { View } from 'react-native';
import { SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({
  bar: { gap: SPACE[1], paddingVertical: SPACE[2] }, top: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', columnGap: SPACE[3] },
  track: { height: 12, backgroundColor: c.tint, borderWidth: 1, borderColor: c.line, overflow: 'hidden' }, in: { height: '100%', backgroundColor: c.ink }, needs: { backgroundColor: c.red },
}));
export function Bar({ label, part, says, more, needs }: { label: string; part: number; says: string; more?: string; needs?: boolean }) {
  const s = useStyles(), percent = Math.round(Math.min(1, Math.max(0, part || 0)) * 100);
  return (
    <View style={s.bar}>
      <View style={s.top}><Text of="strong">{label}</Text><Text>{says}</Text></View>
      <View style={s.track} role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent} aria-valuetext={says}><View style={[s.in, needs && s.needs, { width: `${percent}%` }]} /></View>
      {more ? <Text of="small" soft>{more}</Text> : null}
    </View>
  );
}
