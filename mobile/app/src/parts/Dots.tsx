// Somebody works on the answer.
import { useEffect } from 'react';
import { Text, View } from 'react-native';
import Animated, { cancelAnimation, useAnimatedStyle, useReducedMotion, useSharedValue, withDelay, withRepeat, withSequence, withTiming } from 'react-native-reanimated';
import { useLook } from '../theme';

function Dot({ after }: { after: number }) {
  const c = useLook(), still = useReducedMotion(), light = useSharedValue(0.35);
  useEffect(() => {
    if (!still) light.value = withDelay(after, withRepeat(withSequence(withTiming(1, { duration: 420 }), withTiming(0.35, { duration: 420 }), withTiming(0.35, { duration: 360 })), -1));
    return () => cancelAnimation(light);
  }, [still]);
  const style = useAnimatedStyle(() => ({ opacity: light.value }));
  return <Animated.View style={[{ width: 8, height: 8, borderRadius: 4, backgroundColor: c.quiet }, style]} />;
}
export function Dots({ label, words }: { label: string; words?: boolean }) {
  const c = useLook();
  return (
    <View style={{ flexDirection: 'row', alignItems: 'center', gap: 5, minHeight: 34, marginTop: 10 }} aria-label={label} role="status" testID="at-work">
      <Dot after={0} /><Dot after={160} /><Dot after={320} />
      {words ? <Text style={{ color: c.quiet, fontSize: 14, marginLeft: 5 }}>{label}</Text> : null}
    </View>
  );
}
