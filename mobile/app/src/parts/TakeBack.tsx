// TakeBack: a decision that was made for the person, and that they take back (docs/adr/0031).
import { useState } from 'react';
import t from '../../../../web/src/words/home.js';
import { takeBack } from '../home';
import { Button } from './Button';
import { Text } from './Text';

export function TakeBack({ id }: { id: string }) {
  const [is, set] = useState<'' | 'goes' | string>('');
  if (is && is !== 'goes') return <Text of="small" role="status">{is}</Text>;
  return <Button busy={is === 'goes'} onPress={async () => { set('goes'); set((await takeBack(id)) || t.tookBack); }}>{is ? t.takesBack : t.takeBack}</Button>;
}
