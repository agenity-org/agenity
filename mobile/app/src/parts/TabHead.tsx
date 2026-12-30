// The head of the settings: large, and small when one scrolls, as the system does it.
import { Stack, useRouter } from 'expo-router';
import { Platform } from 'react-native';
import { FONT, useLook } from '../theme';
import { w } from '../words';
import { Button } from './Button';

export function TabHead({ title, more = {} }: { title: string; more?: Record<string, string> }) {
  const c = useLook(), router = useRouter(), words = { color: c.ink, fontFamily: FONT.head }, ground = Platform.OS === 'ios' ? undefined : { backgroundColor: c.ground };
  return (
    <Stack screenOptions={{ contentStyle: { backgroundColor: c.ground }, headerShadowVisible: false, headerTintColor: c.ink, headerTitleStyle: words, headerBackTitleStyle: { fontFamily: FONT.text }, headerStyle: ground }}>
      <Stack.Screen name="index" options={{
        title, headerLargeTitleEnabled: true, headerLeft: () => <Button sign="back" label={w.head.back} onPress={() => (router.canGoBack() ? router.back() : router.replace('/home'))} />,
        headerLargeStyle: { backgroundColor: 'transparent' }, headerLargeTitleStyle: words, // behind a colour the iPhone hides the large title
      }} />
      {Object.entries(more).map(([name, title]) => <Stack.Screen key={name} name={name} options={{ title }} />)}
    </Stack>
  );
}
