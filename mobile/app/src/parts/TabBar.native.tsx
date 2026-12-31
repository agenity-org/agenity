// The five places, in the bar of the system itself: glass on an iPhone, Material on Android. What waits for the
// person has a number on Home, and an agent that needs them a dot on Team: a badge without a text is one.
import { NativeTabs } from 'expo-router/unstable-native-tabs';
import { useApp } from '../store';
import { FONT, useLook } from '../theme';
import { w } from '../words';

export function TabBar() {
  const c = useLook(), forYou = useApp((a) => a.forYou), needs = useApp((a) => !!a.chats?.some((c) => c.needs));
  return (
    <NativeTabs tintColor={c.ink} badgeBackgroundColor={c.badge} badgeTextColor={c.onBadge} labelStyle={{ fontFamily: FONT.strong }} indicatorColor={c.sun}>
      <NativeTabs.Trigger name="home">
        <NativeTabs.Trigger.Icon sf={{ default: 'house', selected: 'house.fill' }} md="home" /><NativeTabs.Trigger.Label>{w.tabs.home}</NativeTabs.Trigger.Label>
        {forYou ? <NativeTabs.Trigger.Badge>{String(forYou)}</NativeTabs.Trigger.Badge> : null}
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="board"><NativeTabs.Trigger.Icon sf="rectangle.split.3x1" md="view_kanban" /><NativeTabs.Trigger.Label>{w.tabs.board}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
      <NativeTabs.Trigger name="talk"><NativeTabs.Trigger.Icon sf="waveform" md="graphic_eq" /><NativeTabs.Trigger.Label>{w.tabs.talk}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
      <NativeTabs.Trigger name="team" accessibilityLabel={needs ? `${w.tabs.team}, ${w.places.needsYou}` : undefined}>
        <NativeTabs.Trigger.Icon sf={{ default: 'person.2', selected: 'person.2.fill' }} md="group" /><NativeTabs.Trigger.Label>{w.tabs.team}</NativeTabs.Trigger.Label>
        {needs ? <NativeTabs.Trigger.Badge /> : null}
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="library"><NativeTabs.Trigger.Icon sf="books.vertical" md="library_books" /><NativeTabs.Trigger.Label>{w.tabs.library}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
    </NativeTabs>
  );
}
