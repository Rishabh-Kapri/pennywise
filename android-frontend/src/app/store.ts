import { combineReducers, configureStore } from '@reduxjs/toolkit';
import accounts from '../features/accounts/store/accountSlice';
import agent from '../features/agent/store/agentSlice';
import auth from '../features/auth/store/authSlice';
import budgets from '../features/budget/store/budgetSlice';
import categories from '../features/category/store/categorySlice';
import dashboard from '../features/dashboard/store/dashboardSlice';
import jobs from '../features/jobs/store/jobSlice';
import loans from '../features/loans/store/loanSlice';
import payees from '../features/payees/store/payeeSlice';
import predictionReview from '../features/predictionReview/store/predictionReviewSlice';
import recurring from '../features/recurring/store/recurringSlice';
import reports from '../features/reports/store/reportSlice';
import tags from '../features/tags/store/tagSlice';
import transactions from '../features/transactions/store/transactionSlice';
import { apiClient } from '../utils/api';
import { keepLastVisit, withLastVisit } from './lastVisit';
import { reuseUnchanged } from './reuseUnchanged';
import {
  budgetPersistenceMiddleware,
  budgetUpdateMiddleware,
  dataFetchMiddleware,
  dateChangeMiddleware,
  reloadMiddleware,
  widgetRefreshMiddleware
} from './middlewares';

const slices = combineReducers({
  accounts,
  agent,
  auth,
  budgets,
  categories,
  dashboard,
  jobs,
  loans,
  payees,
  predictionReview,
  recurring,
  reports,
  tags,
  transactions
});

export type RootState = ReturnType<typeof slices>;

export const store = configureStore({
  reducer: withLastVisit(reuseUnchanged(slices)),
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware({
      serializableCheck: false
    }).concat([
      dataFetchMiddleware,
      reloadMiddleware,
      dateChangeMiddleware,
      budgetUpdateMiddleware,
      budgetPersistenceMiddleware,
      widgetRefreshMiddleware
    ]),
  devTools: true
});

apiClient.setGetState(store.getState);
apiClient.setDispatch(store.dispatch);
keepLastVisit(store.getState, store.subscribe);

export type AppDispatch = typeof store.dispatch;
