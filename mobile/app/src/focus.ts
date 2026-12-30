// Whether a screen is the one in front. The places stay behind each other, and what is not seen does not follow the finger.
import { useFocusEffect } from 'expo-router';
import { useCallback, useState } from 'react';

export function useFocused() {
  const [is, set] = useState(true);
  useFocusEffect(useCallback(() => { set(true); return () => set(false); }, []));
  return is;
}
