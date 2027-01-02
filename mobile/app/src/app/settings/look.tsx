// Appearance: light, dark, or as the phone is. How large the letters are the phone itself says, for all its apps.
import { ScrollView } from 'react-native';
import frame from '../../../../../web/src/words/frame.js';
import { liked, useLiked } from '../../liked';
import { Group } from '../../parts/Group';
import { Switch } from '../../parts/Switch';
import { BELOW } from '../../theme';
import { w } from '../../words';

const LOOKS = [{ id: '', label: w.settings.asPhone }, { id: 'light', label: frame.light }, { id: 'dark', label: frame.dark }] as const;
export default function Look() {
  const { look } = useLiked();
  return (
    <ScrollView contentInsetAdjustmentBehavior="automatic" contentContainerStyle={BELOW}>
      <Group top title={frame.look} foot={w.settings.letters}><Switch label={frame.look} options={[...LOOKS]} value={look} onchange={(look) => liked.set({ look })} /></Group>
    </ScrollView>
  );
}
