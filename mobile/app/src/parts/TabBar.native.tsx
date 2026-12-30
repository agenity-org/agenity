// The five places, in the bar of the system itself: glass on an iPhone, Material on Android. Only what waits for the person has a number.
import { NativeTabs } from 'expo-router/unstable-native-tabs';
import { useApp } from '../store';
import { FONT, useLook } from '../theme';
import { w } from '../words';

export function TabBar() {
  const c = useLook(), forYou = useApp((a) => a.forYou);
  return (
    <NativeTabs tintColor={c.ink} badgeBackgroundColor={c.badge} badgeTextColor={c.onBadge} labelStyle={{ fontFamily: FONT.strong }} indicatorColor={c.sun}>
      <NativeTabs.Trigger name="home">
        <NativeTabs.Trigger.Icon sf={{ default: 'house', selected: 'house.fill' }} md="home" /><NativeTabs.Trigger.Label>{w.tabs.home}</NativeTabs.Trigger.Label>
        {forYou ? <NativeTabs.Trigger.Badge>{String(forYou)}</NativeTabs.Trigger.Badge> : null}
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="state"><NativeTabs.Trigger.Icon sf="chart.xyaxis.line" md="show_chart" /><NativeTabs.Trigger.Label>{w.tabs.state}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
      <NativeTabs.Trigger name="talk"><NativeTabs.Trigger.Icon sf="waveform" md="graphic_eq" /><NativeTabs.Trigger.Label>{w.tabs.talk}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
      <NativeTabs.Trigger name="board"><NativeTabs.Trigger.Icon sf="rectangle.split.3x1" md="view_kanban" /><NativeTabs.Trigger.Label>{w.tabs.board}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
      <NativeTabs.Trigger name="library"><NativeTabs.Trigger.Icon sf="books.vertical" md="library_books" /><NativeTabs.Trigger.Label>{w.tabs.library}</NativeTabs.Trigger.Label></NativeTabs.Trigger>
    </NativeTabs>
  );
}
