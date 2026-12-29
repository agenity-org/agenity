// What the hand feels. A phone without it does nothing.
import * as haptics from 'expo-haptics';

export const feel = {
  tap: () => { haptics.impactAsync(haptics.ImpactFeedbackStyle.Light).catch(() => {}); },
  good: () => { haptics.notificationAsync(haptics.NotificationFeedbackType.Success).catch(() => {}); },
  wrong: () => { haptics.notificationAsync(haptics.NotificationFeedbackType.Error).catch(() => {}); },
};
