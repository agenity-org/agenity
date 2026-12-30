// The wave of the conversation aloud: it moves with the voice of the person, by itself while somebody answers, and is flat
// while nobody listens. Whoever wants less motion sees it still, and the words above say what goes on.
import { useEffect } from 'react';
import { View } from 'react-native';
import Animated, { cancelAnimation, Easing, useAnimatedStyle, useReducedMotion, useSharedValue, withRepeat, withTiming, type SharedValue } from 'react-native-reanimated';
import { useLook } from '../theme';
import type { Talk } from '../voice/talk';

const BARS = 15, WIDE = 8, LOW = 16, HIGH = 80;
const FORM = Array.from({ length: BARS }, (_, i) => 0.35 + 0.65 * Math.abs(Math.sin(i * 2.3 + 0.6))); // no two neighbours alike

function One({ i, color, time, own, loud, still }: { i: number; color: string; time: SharedValue<number>; own: SharedValue<number>; loud: SharedValue<number>; still: boolean }) {
  const style = useAnimatedStyle(() => {
    const swing = still ? 0.5 : 0.5 + 0.5 * Math.sin(2 * Math.PI * (time.value * (1 + (i % 3)) + i / 5)); // whole turns, so that nothing jumps at its end
    return { height: LOW + (HIGH - LOW) * FORM[i] * Math.min(1, own.value * swing + loud.value) };
  });
  return <Animated.View style={[{ width: WIDE, borderRadius: WIDE / 2, backgroundColor: color }, style]} />;
}
export function Wave({ t }: { t: Talk }) {
  const c = useLook(), still = useReducedMotion();
  const time = useSharedValue(0), own = useSharedValue(0), loud = useSharedValue(0);
  const rests = t.does === 'rests' || t.does === 'stopped' || t.does === 'begins' || (t.muted && t.does !== 'speaks');
  useEffect(() => {
    if (!still) time.value = withRepeat(withTiming(1, { duration: 1800, easing: Easing.linear }), -1);
    return () => cancelAnimation(time);
  }, [still]);
  useEffect(() => { own.value = withTiming(t.does === 'speaks' ? 1 : t.does === 'thinks' ? 0.3 : 0, { duration: 220 }); }, [t.does]);
  useEffect(() => { loud.value = withTiming(t.does === 'listens' && !rests ? t.level : 0, { duration: 110 }); }, [t.level, t.does, rests]);
  return (
    <View style={{ flexDirection: 'row', gap: 6, height: HIGH, alignItems: 'center', justifyContent: 'center' }} aria-hidden>
      {FORM.map((_, i) => <One key={i} i={i} color={rests ? c.edge : c.sun} time={time} own={own} loud={loud} still={still} />)}
    </View>
  );
}
