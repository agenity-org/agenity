// Somebody works on the answer.
import { useEffect } from 'react';
import { View } from 'react-native';
import Animated, { cancelAnimation, useAnimatedStyle, useReducedMotion, useSharedValue, withDelay, withRepeat, withSequence, withTiming } from 'react-native-reanimated';
import { SPACE, styles, useLook } from '../theme';
import { Text } from './Text';

const useStyles = styles(() => ({ all: { flexDirection: 'row', alignItems: 'center', gap: 5, minHeight: 34, marginTop: SPACE[2] }, words: { marginStart: 5 } }));
function Dot({ after }: { after: number }) {
  const c = useLook(), still = useReducedMotion(), light = useSharedValue(0.35);
  useEffect(() => {
    if (!still) light.value = withDelay(after, withRepeat(withSequence(withTiming(1, { duration: 420 }), withTiming(0.35, { duration: 420 }), withTiming(0.35, { duration: 360 })), -1));
    return () => cancelAnimation(light);
  }, [still]);
  const style = useAnimatedStyle(() => ({ opacity: light.value }));
  return <Animated.View style={[{ width: 8, height: 8, borderRadius: 4, backgroundColor: c.sea }, style]} />;
}
export function Dots({ label }: { label: string }) {
  const s = useStyles();
  return <View style={s.all} role="status" testID="at-work"><Dot after={0} /><Dot after={160} /><Dot after={320} /><Text of="small" soft style={s.words}>{label}</Text></View>;
}
