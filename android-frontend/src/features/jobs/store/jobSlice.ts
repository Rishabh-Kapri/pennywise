import { createSlice } from '@reduxjs/toolkit';

/** Only the signal that jobs changed; the screens load their own lists. */
const jobSlice = createSlice({
  name: 'jobs',
  initialState: { liveVersion: 0 },
  reducers: {
    jobsMayHaveChanged: (state) => {
      state.liveVersion += 1;
    }
  }
});

export const { jobsMayHaveChanged } = jobSlice.actions;
export default jobSlice.reducer;
