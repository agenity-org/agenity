// The bar of the system itself: glass on an iPhone, Material on Android. New messages are news and need nobody, so their number is not red.
import { NativeTabs } from 'expo-router/unstable-native-tabs';
import { useApp } from '../store';
import { FONT, useLook } from '../theme';
import { w } from '../words';

export function TabBar() {
  const c = useLook();
  const unread = useApp((a) => (a.chats ?? []).reduce((n, x) => n + x.unread, 0));
  return (
    <NativeTabs tintColor={c.ink} badgeBackgroundColor={c.ink} badgeTextColor={c.ground} labelStyle={{ fontFamily: FONT.strong }} indicatorColor={c.sun}>
      <NativeTabs.Trigger name="chats">
        <NativeTabs.Trigger.Icon sf={{ default: 'bubble.left', selected: 'bubble.left.fill' }} md="chat" />
        <NativeTabs.Trigger.Label>{w.tabs.chats}</NativeTabs.Trigger.Label>
        {unread ? <NativeTabs.Trigger.Badge>{String(unread)}</NativeTabs.Trigger.Badge> : null}
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="projects">
        <NativeTabs.Trigger.Icon sf={{ default: 'folder', selected: 'folder.fill' }} md="folder" />
        <NativeTabs.Trigger.Label>{w.tabs.projects}</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="settings">
        <NativeTabs.Trigger.Icon sf="slider.horizontal.3" md="tune" />
        <NativeTabs.Trigger.Label>{w.tabs.settings}</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
    </NativeTabs>
  );
}
