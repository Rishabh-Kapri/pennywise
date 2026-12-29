import { apiClient } from '@/utils/api';
import type { JobCleanup, JobCleanupSettings, JobScheduleList } from './types/schedule.types';

export const fetchJobSchedules = () => apiClient.get<JobScheduleList>('jobs/schedules');

export const saveJobCleanup = (settings: JobCleanupSettings) => apiClient.put<JobCleanup>('jobs/cleanup', settings);
