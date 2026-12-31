// Small: what was left of a project from its first moment to the one that is shown, as the big picture on State has it, in a
// few pixels. How far it is stands in words beside it, so whoever does not see it misses nothing. As the page's
// (web/src/components/state/Small.svelte).
//
//   left   the numbers, at even distances
import { memo } from 'react';
import { View } from 'react-native';
import Svg, { Circle, Path } from 'react-native-svg';
import { styles } from '../theme';

const WIDE = 72, HIGH = 30, EDGE = 4; // the point at the end has room there
const useStyles = styles(() => ({ all: { width: WIDE, height: HIGH } }));

export const Small = memo(function Small({ left }: { left: number[] }) {
  const s = useStyles(), most = Math.max(1, ...left);
  const x = (i: number) => ((i / (left.length - 1)) * (WIDE - EDGE)).toFixed(1), y = (n: number) => (HIGH - EDGE - (n / most) * (HIGH - 2 * EDGE)).toFixed(1);
  const line = left.map((n, i) => (i ? `H${x(i)}V${y(n)}` : `M0 ${y(n)}`)).join('');
  return (
    <View style={s.all} aria-hidden testID="small">
      <Svg width={WIDE} height={HIGH}>
        <Path d={`${line}V${HIGH - EDGE}H0Z`} fill={s.c.ink} opacity={0.14} /><Path d={line} fill="none" stroke={s.c.ink} strokeWidth={2} />
        <Circle cx={WIDE - EDGE} cy={y(left.at(-1)!)} r={3} fill={s.c.ink} />
      </Svg>
    </View>
  );
});
