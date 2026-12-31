// The five places. This bar is for the tests of the screens in a browser; a phone has the one of its system.
import { Tabs } from 'expo-router';
import { View } from 'react-native';
import { useApp } from '../store';
import { FONT, LETTER, useLook } from '../theme';
import { w } from '../words';
import { Icon, type Sign } from './Icon';

const TABS: [keyof typeof w.tabs, Sign][] = [['home', 'home'], ['board', 'board'], ['talk', 'wave'], ['team', 'agents'], ['library', 'library']];
export function TabBar() {
  const c = useLook(), forYou = useApp((a) => a.forYou), needs = useApp((a) => !!a.chats?.some((c) => c.needs));
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: c.ink, tabBarInactiveTintColor: c.soft, tabBarLabelStyle: { ...LETTER.tiny, fontFamily: FONT.strong }, tabBarBadgeStyle: { backgroundColor: c.badge, color: c.onBadge, fontFamily: FONT.strong }, tabBarStyle: { height: 64, backgroundColor: c.ground, borderTopColor: c.line }, sceneStyle: { backgroundColor: c.ground } }}>
      {TABS.map(([name, sign]) => (
        <Tabs.Screen key={name} name={name} options={{
          title: w.tabs[name], ...(name === 'home' && forYou ? { tabBarBadge: forYou, tabBarAccessibilityLabel: `${w.tabs.home}, ${w.parts.forYou(forYou)}` } : name === 'team' && needs ? { tabBarBadge: '', tabBarAccessibilityLabel: `${w.tabs.team}, ${w.places.needsYou}` } : {}),
          tabBarIcon: ({ color, size }) => (name === 'talk' ? <View style={{ width: 50, height: 32, borderRadius: 16, alignItems: 'center', justifyContent: 'center', backgroundColor: c.sun }}><Icon name={sign} size={size} color={c.onSun} /></View> : <Icon name={sign} size={size} color={color as string} />),
        }} />
      ))}
    </Tabs>
  );
}
