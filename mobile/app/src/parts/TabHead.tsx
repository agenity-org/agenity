// The head of the settings: large, and small when one scrolls, as the system does it. also: what one opens from elsewhere too, so its way back
// is ours; more: what lies below one of them.
import { Stack, useRouter } from 'expo-router';
import { Platform } from 'react-native';
import { FONT, useLook } from '../theme';
import { w } from '../words';
import { Button } from './Button';

export function TabHead({ title, also = {}, more = {} }: { title: string; also?: Record<string, string>; more?: Record<string, string> }) {
  const c = useLook(), router = useRouter(), words = { color: c.ink, fontFamily: FONT.head }, ground = Platform.OS === 'ios' ? undefined : { backgroundColor: c.ground };
  return (
    <Stack screenOptions={{ contentStyle: { backgroundColor: c.ground }, headerShadowVisible: false, headerTintColor: c.ink, headerTitleStyle: words, headerBackTitleStyle: { fontFamily: FONT.text }, headerStyle: ground }}>
      {Object.entries({ index: title, ...also }).map(([name, title]) => <Stack.Screen key={name} name={name} options={{
        title, headerLargeTitleEnabled: true, headerLeft: () => <Button sign="back" label={w.head.back} onPress={() => (router.canGoBack() ? router.back() : router.replace('/more'))} />,
        headerLargeStyle: { backgroundColor: 'transparent' }, headerLargeTitleStyle: words, // behind a colour the iPhone hides the large title
      }} />)}
      {Object.entries(more).map(([name, title]) => <Stack.Screen key={name} name={name} options={{ title }} />)}
    </Stack>
  );
}
