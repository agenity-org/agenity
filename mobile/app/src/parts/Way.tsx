// How much work is left, over the time: down is good.
import { useState } from 'react';
import { View } from 'react-native';
import Svg, { Circle, Line, Path } from 'react-native-svg';
import { ticks } from '../../../../web/src/lib/progress.js';
import { SPACE, styles } from '../theme';
import { w } from '../words';
import type { Worked } from '../work';
import { Text } from './Text';

const HIGH = 132, LEFT = 34, TOP = 10;
const useStyles = styles(() => ({ axis: { position: 'absolute', left: 0 }, times: { flexDirection: 'row', justifyContent: 'space-between', paddingLeft: LEFT, marginTop: SPACE[1] } }));

export function Way({ p }: { p: Worked }) {
  const s = useStyles();
  const [wide, setWide] = useState(0);
  const end = Date.now(), begin = p.left[0].at, long = Math.max(1, end - begin);
  const marks = ticks(Math.max(...p.left.map((x) => x.left))) as number[], most = marks.at(-1)!;
  const x = (at: number) => LEFT + ((at - begin) / long) * (wide - LEFT - 8), y = (n: number) => TOP + (1 - n / most) * (HIGH - TOP - 2);
  // A step at each change: what is left stays the same until then.
  let path = `M${x(begin)} ${y(p.left[0].left)}`;
  for (const step of p.left.slice(1)) path += `H${x(step.at)}V${y(step.left)}`;
  path += `H${x(end)}`;
  const day = (at: number) => new Date(at).toLocaleDateString([], { day: 'numeric', month: 'short' });
  return (
    <View onLayout={(e) => setWide(e.nativeEvent.layout.width)} aria-label={w.project.left(p.left.at(-1)!.left, p.unit, p.all)} role="img">
      <View style={{ height: HIGH + 4 }}>
        {wide ? (
          <>
            <Svg width={wide} height={HIGH + 4}>
              {marks.map((n) => <Line key={n} x1={LEFT} x2={wide} y1={y(n)} y2={y(n)} stroke={s.c.line} strokeWidth={1} />)}
              <Path d={path} stroke={s.c.ink} strokeWidth={2} fill="none" strokeLinejoin="round" />
              <Circle cx={x(end)} cy={y(p.left.at(-1)!.left)} r={5} fill={s.c.ink} stroke={s.c.ground} strokeWidth={2} />
            </Svg>
            {marks.map((n) => <Text key={n} of="tiny" soft maxFontSizeMultiplier={1.3} style={[s.axis, { top: y(n) - 10 }]}>{n}</Text>)}
          </>
        ) : null}
      </View>
      <View style={s.times}><Text of="tiny" soft>{day(begin)}</Text><Text of="tiny" soft>{w.project.today}</Text></View>
    </View>
  );
}
