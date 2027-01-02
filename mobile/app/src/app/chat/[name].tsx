import { useLocalSearchParams, useRouter } from 'expo-router';
import { Conversation } from '../../parts/Conversation';

export default function Chat() {
  const { name, at, view } = useLocalSearchParams<{ name: string; at?: string; view?: string }>(), router = useRouter();
  return <Conversation name={name} at={at} view={view} onview={(to) => router.setParams({ view: to })} />;
}
