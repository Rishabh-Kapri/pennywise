import { createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { isReceiptJob, isStatementJob } from '../jobTree';

/** Only the signal that jobs changed; the screens load their own lists. */
const jobSlice = createSlice({
  name: 'jobs',
  initialState: { liveVersion: 0, statementVersion: 0, receiptVersion: 0 },
  reducers: {
    /** One job changed. A statement being read counts its pages this way. */
    jobUpdated: (state, action: PayloadAction<{ type?: string }>) => {
      state.liveVersion += 1;
      if (isStatementJob(action.payload.type)) state.statementVersion += 1;
      if (isReceiptJob(action.payload.type)) state.receiptVersion += 1;
    },
    /** Updates may have been missed. */
    jobsMayHaveChanged: (state) => {
      state.liveVersion += 1;
      state.statementVersion += 1;
      state.receiptVersion += 1;
    }
  }
});

export const { jobUpdated, jobsMayHaveChanged } = jobSlice.actions;
export default jobSlice.reducer;
