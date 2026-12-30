// The head of a tab: large, and small when one scrolls, as the system does it.
import { Stack } from 'expo-router';
import { Platform } from 'react-native';
import { FONT, useLook } from '../theme';

export function TabHead({ title, more = {} }: { title: string; more?: Record<string, string> }) {
  const c = useLook(), words = { color: c.ink, fontFamily: FONT.head }, ground = Platform.OS === 'ios' ? undefined : { backgroundColor: c.ground };
  return (
    <Stack screenOptions={{ contentStyle: { backgroundColor: c.ground }, headerShadowVisible: false, headerTintColor: c.ink, headerTitleStyle: words, headerBackTitleStyle: { fontFamily: FONT.text }, headerStyle: ground }}>
      <Stack.Screen name="index" options={{
        title, headerLargeTitleEnabled: true,
        headerLargeStyle: { backgroundColor: 'transparent' }, headerLargeTitleStyle: words, // behind a colour the iPhone hides the large title
      }} />
      {Object.entries(more).map(([name, title]) => <Stack.Screen key={name} name={name} options={{ title }} />)}
    </Stack>
  );
}
