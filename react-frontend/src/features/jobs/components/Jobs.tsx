import { MotionConfig } from 'framer-motion';
import { useSearchParams } from 'react-router-dom';
import { useJobActivity } from '../hooks/useJobActivity';
import { JobActivity } from './JobActivity';
import { PipelineView } from './PipelineView';
import { ReviewView } from './ReviewView';
import { ScheduleView } from './ScheduleView';
import styles from './Jobs.module.css';

const VIEWS = [
  { id: 'activity', label: 'Activity' },
  { id: 'review', label: 'Review' },
  { id: 'pipeline', label: 'Pipelines' },
  { id: 'schedules', label: 'Schedules' },
] as const;

type View = (typeof VIEWS)[number]['id'];

export default function Jobs() {
  const [searchParams, setSearchParams] = useSearchParams();
  const view: View = VIEWS.find(({ id }) => id === searchParams.get('view'))?.id ?? 'activity';
  // Held here, so the list keeps its filters while another view shows.
  const activity = useJobActivity();

  const changeView = (next: View) =>
    setSearchParams(
      (params) => {
        if (next === 'activity') params.delete('view');
        else params.set('view', next);
        return params;
      },
      { replace: true },
    );

  return (
    <MotionConfig reducedMotion="user">
      <div className={styles.page}>
        <div className={styles.views} role="tablist" aria-label="Jobs view">
          {VIEWS.map(({ id, label }) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={view === id}
              className={`${styles.view} ${view === id ? styles.viewOn : ''}`}
              onClick={() => changeView(id)}
            >
              {label}
            </button>
          ))}
        </div>

        {view === 'activity' && <JobActivity activity={activity} />}
        {view === 'review' && <ReviewView />}
        {view === 'pipeline' && <PipelineView />}
        {view === 'schedules' && <ScheduleView />}
      </div>
    </MotionConfig>
  );
}
