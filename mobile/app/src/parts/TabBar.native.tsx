// The bar of the system itself: glass on an iPhone, Material on Android.
import { NativeTabs } from 'expo-router/unstable-native-tabs';
import { useApp } from '../store';
import { useLook } from '../theme';

export function TabBar() {
  const c = useLook();
  const unread = useApp((a) => (a.chats ?? []).reduce((n, x) => n + x.unread, 0));
  return (
    <NativeTabs tintColor={c.blue} minimizeBehavior="onScrollDown">
      <NativeTabs.Trigger name="chats">
        <NativeTabs.Trigger.Icon sf={{ default: 'bubble.left', selected: 'bubble.left.fill' }} md="chat" />
        <NativeTabs.Trigger.Label>Chats</NativeTabs.Trigger.Label>
        {unread ? <NativeTabs.Trigger.Badge>{String(unread)}</NativeTabs.Trigger.Badge> : null}
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="projects">
        <NativeTabs.Trigger.Icon sf={{ default: 'folder', selected: 'folder.fill' }} md="folder" />
        <NativeTabs.Trigger.Label>Projects</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="settings">
        <NativeTabs.Trigger.Icon sf="slider.horizontal.3" md="tune" />
        <NativeTabs.Trigger.Label>Settings</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
    </NativeTabs>
  );
}
