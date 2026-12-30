// For the tests of the screens in a browser.
import { Tabs } from 'expo-router';
import { useApp } from '../store';
import { FONT, LETTER, useLook } from '../theme';
import { w } from '../words';
import { Icon, type Sign } from './Icon';

const TABS: ['chats' | 'projects' | 'settings', Sign][] = [['chats', 'chat'], ['projects', 'project'], ['settings', 'settings']];
export function TabBar() {
  const c = useLook();
  const unread = useApp((a) => (a.chats ?? []).reduce((n, x) => n + x.unread, 0));
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: c.ink, tabBarInactiveTintColor: c.soft, tabBarLabelStyle: { ...LETTER.tiny, fontFamily: FONT.strong }, tabBarBadgeStyle: { backgroundColor: c.ink, color: c.ground, fontFamily: FONT.strong }, tabBarStyle: { height: 64, backgroundColor: c.ground, borderTopColor: c.line }, sceneStyle: { backgroundColor: c.ground } }}>
      {TABS.map(([name, sign]) => <Tabs.Screen key={name} name={name} options={{ title: w.tabs[name], tabBarIcon: ({ color, size }) => <Icon name={sign} size={size} color={color as string} />, ...(name === 'chats' && unread ? { tabBarBadge: unread } : {}) }} />)}
    </Tabs>
  );
}
