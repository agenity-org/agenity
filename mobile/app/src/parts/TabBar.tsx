// For the tests of the screens in a browser.
import { Tabs } from 'expo-router';
import { useApp } from '../store';
import { useLook } from '../theme';
import { Icon, type Sign } from './Icon';

const TABS: [string, string, Sign][] = [['chats', 'Chats', 'chat'], ['projects', 'Projects', 'project'], ['settings', 'Settings', 'settings']];
export function TabBar() {
  const c = useLook();
  const unread = useApp((a) => (a.chats ?? []).reduce((n, x) => n + x.unread, 0));
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: c.blue, tabBarInactiveTintColor: c.quiet, tabBarStyle: { backgroundColor: c.card, borderTopColor: c.line }, sceneStyle: { backgroundColor: c.ground } }}>
      {TABS.map(([name, title, sign]) => <Tabs.Screen key={name} name={name} options={{ title, tabBarIcon: ({ color, size }) => <Icon name={sign} size={size} color={color as string} />, ...(name === 'chats' && unread ? { tabBarBadge: unread } : {}) }} />)}
    </Tabs>
  );
}
