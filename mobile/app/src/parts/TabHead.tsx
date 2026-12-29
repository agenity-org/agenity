// The head of a tab: large, and small when one scrolls, as the system does it.
import { Stack } from 'expo-router';
import { Platform } from 'react-native';
import { useLook } from '../theme';

export function TabHead({ title, more = {} }: { title: string; more?: Record<string, string> }) {
  const c = useLook();
  return (
    <Stack screenOptions={{ contentStyle: { backgroundColor: c.ground } }}>
      <Stack.Screen name="index" options={{
        title, headerLargeTitleEnabled: true, headerShadowVisible: false, headerTintColor: c.text, headerTitleStyle: { color: c.text },
        headerLargeStyle: { backgroundColor: 'transparent' }, headerLargeTitleStyle: { color: c.text }, // behind a colour the iPhone hides the large title
        headerStyle: Platform.OS === 'ios' ? undefined : { backgroundColor: c.ground },
      }} />
      {Object.entries(more).map(([name, words]) => <Stack.Screen key={name} name={name} options={{ title: words, headerShadowVisible: false, headerTintColor: c.link, headerTitleStyle: { color: c.text }, headerStyle: Platform.OS === 'ios' ? undefined : { backgroundColor: c.ground } }} />)}
    </Stack>
  );
}
