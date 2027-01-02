// The five places, by the names of the page. This bar is for the tests of the screens in a browser; a phone has the one of its
// system (TabBar.native.tsx). More is no sixth one: an iPhone would fold it away, so it lies behind the picture of the person.
import { Tabs } from 'expo-router';
import { View } from 'react-native';
import { useApp } from '../store';
import { FONT, LETTER, useLook } from '../theme';
import { w } from '../words';
import { Icon, type Sign } from './Icon';

const TABS: [keyof typeof w.tabs, Sign][] = [['home', 'home'], ['inbox', 'inbox'], ['agents', 'agents'], ['board', 'board'], ['library', 'library']];
export function TabBar() {
  const c = useLook(), forYou = useApp((a) => a.forYou), needs = useApp((a) => !!a.chats?.some((c) => c.needs));
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: c.ink, tabBarInactiveTintColor: c.soft, tabBarLabelStyle: { ...LETTER.tiny, fontFamily: FONT.strong }, tabBarBadgeStyle: { backgroundColor: c.badge, color: c.onBadge, fontFamily: FONT.strong }, tabBarStyle: { height: 64, backgroundColor: c.ground, borderTopColor: c.line }, sceneStyle: { backgroundColor: c.ground } }}>
      {TABS.map(([name, sign]) => (
        <Tabs.Screen key={name} name={name} options={{
          title: w.tabs[name], ...(name === 'inbox' && forYou ? { tabBarBadge: forYou, tabBarAccessibilityLabel: `${w.tabs.inbox}, ${w.parts.forYou(forYou)}` } : name === 'agents' && needs ? { tabBarBadge: '', tabBarAccessibilityLabel: `${w.tabs.agents}, ${w.places.needsYou}` } : {}),
          tabBarIcon: ({ focused }) => <View style={{ width: 50, height: 30, borderRadius: 15, alignItems: 'center', justifyContent: 'center', backgroundColor: focused ? c.sun : 'transparent' }}><Icon name={sign} size={22} color={focused ? c.onSun : c.soft} /></View>,
        }} />
      ))}
    </Tabs>
  );
}
