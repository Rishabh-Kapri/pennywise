import { useMemo, useState } from 'react';
import { View } from 'react-native';
import { useSharedValue } from 'react-native-reanimated';
import { Activity, CalendarClock, Inbox, type LucideIcon } from 'lucide-react-native';
import { useRoute, type RouteProp } from '@react-navigation/native';
import { layout } from '../../../components/layout';
import { SlidingTabs } from '../../../components/SlidingTabs';
import type { RootStackParamList } from '../../../navigation/types';
import { ActivityView } from '../components/ActivityView';
import { ReviewSheet } from '../components/ReviewSheet';
import { ReviewView } from '../components/ReviewView';
import { ScheduleView } from '../components/ScheduleView';
import { useRerunOptions } from '../hooks/useRerunOptions';
import { useReviewInbox } from '../hooks/useReviewInbox';
import { REVIEW_LIMIT } from '../reviewApi';
import { groupByReason, nextAfter } from '../reviewList';
import type { InboundMessage } from '../types';

type JobsView = 'review' | 'activity' | 'schedules';

const VIEWS: { id: JobsView; label: string; icon: LucideIcon }[] = [
  { id: 'review', label: 'Review', icon: Inbox },
  { id: 'activity', label: 'Activity', icon: Activity },
  { id: 'schedules', label: 'Schedules', icon: CalendarClock }
];

/**
 * Review: the messages waiting for a person. Activity: what happened to every
 * message. Schedules: the jobs that run on a timer.
 */
export function JobsScreen() {
  const route = useRoute<RouteProp<RootStackParamList, 'Jobs'>>();
  const [view, setView] = useState<JobsView>(route.params?.view ?? 'review');
  // Kept here, so the tabs' pill slides on when the view under it changes.
  const position = useSharedValue(VIEWS.findIndex((tab) => tab.id === view));
  const [openId, setOpenId] = useState<string | null>(null);
  const inbox = useReviewInbox(REVIEW_LIMIT);
  const options = useRerunOptions();

  const groups = useMemo(() => groupByReason(inbox.items), [inbox.items]);
  const ordered = useMemo(() => groups.flatMap((group) => group.messages), [groups]);
  // Gone from the list means settled elsewhere, so the sheet closes with it.
  const open = ordered.find((message) => message.id === openId);
  // From Activity one message was asked for, not the list.
  const next = open && view === 'review' ? nextAfter(ordered, open.id) : null;

  const settled = (message: InboundMessage) => {
    setOpenId(next?.id ?? null);
    inbox.settle([message]);
    void inbox.reload();
  };

  const tabs = (
    <SlidingTabs
      tabs={VIEWS.map((tab) => (tab.id === 'review' ? { ...tab, count: inbox.count } : tab))}
      value={view}
      position={position}
      onChange={setView}
    />
  );

  return (
    <View style={layout.fill}>
      {view === 'review' ? (
        <ReviewView tabs={tabs} inbox={inbox} groups={groups} options={options} onOpen={(message) => setOpenId(message.id)} />
      ) : view === 'activity' ? (
        <ActivityView tabs={tabs} waiting={inbox.items} onOpenMessage={(message) => setOpenId(message.id)} />
      ) : (
        <ScheduleView tabs={tabs} />
      )}
      {open ? (
        <ReviewSheet
          message={open}
          position={view === 'review' ? `${ordered.indexOf(open) + 1} of ${ordered.length}` : ''}
          hasNext={next !== null}
          options={options}
          onClose={() => setOpenId(null)}
          onSkip={() => setOpenId(next?.id ?? null)}
          onSettled={settled}
          onFailed={() => void inbox.reload()}
        />
      ) : null}
    </View>
  );
}
