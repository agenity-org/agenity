// Waiting: the answer is on its way. An answer within 300 ms needs no word, so nothing flickers. After that it says what is
// looked up, and after five seconds that this is longer than usual. It holds the place of so many rows, so that the screen
// does not jump when they come. As the page's (web/src/parts).
//
//   what    "your chats"
//   rows    how many
import { useEffect, useState } from 'react';
import { View } from 'react-native';
import Animated, { cancelAnimation, useAnimatedStyle, useReducedMotion, useSharedValue, withRepeat, withTiming } from 'react-native-reanimated';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Text } from './Text';

const SEEN = 300;
export const LONG = 5000; // then somebody wants to know why
const useStyles = styles((c) => ({ all: { gap: SPACE[2] }, row: { height: SIZE.tap, backgroundColor: c.tint } }));
export function Waiting({ what, rows = 3 }: { what: string; rows?: number }) {
  const s = useStyles(), still = useReducedMotion(), light = useSharedValue(1);
  const [since, setSince] = useState(0); // 0 at once, 1 one sees it, 2 it is long
  useEffect(() => {
    const a = setTimeout(() => setSince(1), SEEN), b = setTimeout(() => setSince(2), LONG);
    return () => { clearTimeout(a); clearTimeout(b); };
  }, []);
  useEffect(() => {
    if (!still) light.value = withRepeat(withTiming(0.45, { duration: 900 }), -1, true);
    return () => cancelAnimation(light);
  }, [still]);
  const breath = useAnimatedStyle(() => ({ opacity: light.value }));
  return (
    <View style={[s.all, !since && { opacity: 0 }]} aria-hidden={!since}>
      <Text soft role="status">{since ? w.parts.loading(what) : ''}{since > 1 ? ` ${w.parts.slow}` : ''}</Text>
      <Animated.View style={[s.all, breath]} aria-hidden>{Array.from({ length: rows }, (_, i) => <View key={i} style={s.row} />)}</Animated.View>
    </View>
  );
}
