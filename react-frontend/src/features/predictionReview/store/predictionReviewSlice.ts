import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { apiClient, LoadingState } from '@/utils';
import { addLoadingCases } from '@/utils/loadingCases';
import type { RootState } from '@/app/store';
import type {
  PredictionReviewItem,
  PredictionReviewRequest,
  PredictionReviewState,
} from '../types/predictionReview.types';

export const fetchReviewQueue = createAsyncThunk<PredictionReviewItem[], boolean | undefined>(
  'predictionReview/fetchQueue',
  async (includeReviewed = false) => {
    const reviewed = includeReviewed ? 'includeReviewed=true&' : '';
    return (await apiClient.get<PredictionReviewItem[] | null>(`predictions/review?${reviewed}limit=100`)) ?? [];
  },
);

export const reviewPrediction = createAsyncThunk<
  PredictionReviewItem,
  { id: string; request: PredictionReviewRequest }
>('predictionReview/review', ({ id, request }) =>
  apiClient.post<PredictionReviewItem, PredictionReviewRequest>(`predictions/review/${id}`, request),
);

const initialState: PredictionReviewState = {
  items: [],
  loading: LoadingState.IDLE,
  includeReviewed: false,
  submittingId: null,
  error: null,
};

const predictionReviewSlice = createSlice({
  name: 'predictionReview',
  initialState,
  reducers: {
    setIncludeReviewed: (state, action: PayloadAction<boolean>) => {
      state.includeReviewed = action.payload;
      state.loading = LoadingState.IDLE;
    },
  },
  extraReducers: (builder) => {
    addLoadingCases(builder, fetchReviewQueue, 'Failed to load review queue', (state, action) => {
      state.items = action.payload;
    });
    builder
      .addCase(reviewPrediction.pending, (state, action) => {
        state.submittingId = action.meta.arg.id;
        state.error = null;
      })
      .addCase(reviewPrediction.fulfilled, (state, action) => {
        state.submittingId = null;
        // pending-only view: a triaged row leaves the queue
        state.items = state.includeReviewed
          ? state.items.map((item) => (item.id === action.payload.id ? action.payload : item))
          : state.items.filter((item) => item.id !== action.payload.id);
      })
      .addCase(reviewPrediction.rejected, (state, action) => {
        state.submittingId = null;
        state.error = action.error.message ?? 'Failed to submit review';
      });
  },
});

export const { setIncludeReviewed } = predictionReviewSlice.actions;

export default predictionReviewSlice.reducer;

// Selectors
export const selectReviewItems = (state: RootState) => state.predictionReview.items;
export const selectReviewLoading = (state: RootState) => state.predictionReview.loading;
export const selectReviewIncludeReviewed = (state: RootState) => state.predictionReview.includeReviewed;
export const selectReviewSubmittingId = (state: RootState) => state.predictionReview.submittingId;
export const selectReviewError = (state: RootState) => state.predictionReview.error;
