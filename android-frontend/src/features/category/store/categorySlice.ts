import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { apiClient } from '../../../utils/api';
import type { Category, CategoryGoal, CategoryGroup, CategoryState } from '../types';

// The API lists hidden categories under this synthetic group, whatever group they belong to.
export const HIDDEN_GROUP_ID = '00000000-0000-0000-0000-000000000000';

/** A group the user made: not a system group, not the hidden-categories group. */
export function isUserGroup(group: CategoryGroup): boolean {
  return !group.isSystem && group.id !== HIDDEN_GROUP_ID;
}

const initialState: CategoryState = {
  allCategories: [],
  allCategoryGroups: [],
  inflowAmount: 0,
  loading: 'idle',
  inflowLoading: 'idle',
  inflowLoaded: false,
  error: null
};

export const fetchInflowAmount = createAsyncThunk<number>('categories/fetchInflowAmount', async () => {
  return apiClient.get<number>('categories/inflow');
});

export const fetchAllCategories = createAsyncThunk<Category[]>('categories/fetchAllCategories', async () => {
  return apiClient.get<Category[]>('categories');
});

export const fetchCategoryById = createAsyncThunk<Category, string>('categories/fetchCategoryById', async (id) => {
  return apiClient.get<Category>(`categories/${id}`);
});

export const fetchAllCategoryGroups = createAsyncThunk<CategoryGroup[], string>('categoryGroups/fetchAllCategoryGroups', async (month) => {
  const groups = await apiClient.get<CategoryGroup[]>(`category-groups?month=${month}`);
  return groups.map((group) => ({
    ...group,
    collapsed: group.id === HIDDEN_GROUP_ID ? true : group.collapsed
  }));
});

export const moveMoney = createAsyncThunk<
  { operationId: string },
  { from: string | null; to: string | null; month: string; amountMinor: number }
>('categories/move', async (move) => apiClient.post<{ operationId: string }>('categories/move', move));

export const updateCategoryBudget = createAsyncThunk<
  { budgeted: number; categoryId: string; month: string },
  { budgeted: number; categoryId: string; month: string }
>('categories/updateCategoryBudget', async ({ budgeted, categoryId, month }) => {
  await apiClient.patch(`categories/${categoryId}/${month}`, { budgeted });
  return { budgeted, categoryId, month };
});

/** The server returns the goal as stored, with fields its type doesn't use cleared. */
export const updateCategoryGoal = createAsyncThunk<CategoryGoal, { categoryId: string; goal: CategoryGoal }>(
  'categories/updateCategoryGoal',
  async ({ categoryId, goal }) => apiClient.put<CategoryGoal>(`categories/${categoryId}/goal`, goal)
);

export const deleteCategoryGoal = createAsyncThunk<void, string>('categories/deleteCategoryGoal', async (categoryId) => {
  await apiClient.delete(`categories/${categoryId}/goal`);
});

export type CategoryChanges = Partial<Pick<Category, 'name' | 'hidden' | 'categoryGroupId'>>;

/**
 * PUT /categories/:id replaces the row (name, group, note, hidden, isSystem), so
 * the stored category goes out whole with the changes laid over it. The caller
 * reloads the groups: a move or hide changes which group lists it.
 */
export const updateCategory = createAsyncThunk<void, { category: Category; changes: CategoryChanges }>(
  'categories/updateCategory',
  async ({ category, changes }) => {
    const { activity: _a, balance: _b, received: _r, goal: _g, budgeted: _d, ...row } = { ...category, note: category.note ?? '', ...changes };
    await apiClient.put(`categories/${category.id}`, row);
  }
);

export const renameCategoryGroup = createAsyncThunk<void, { group: CategoryGroup; name: string }>(
  'categoryGroups/rename',
  async ({ group, name }) => {
    await apiClient.put(`category-groups/${group.id}`, {
      id: group.id,
      name,
      hidden: group.hidden ?? false,
      isSystem: group.isSystem
    });
  }
);

export const createCategory = createAsyncThunk<
  { id: string; name: string; categoryGroupId: string },
  { name: string; budgetId: string; categoryGroupId: string }
>('categories/createCategory', async (category) => apiClient.post('categories', category));

export const createCategoryGroup = createAsyncThunk<CategoryGroup, { name: string; budgetId: string }>(
  'categoryGroups/create',
  async (group) => apiClient.post<CategoryGroup>('category-groups', group)
);

/** The server returns the trimmed values it stored; a field left out stays. */
export const updateCategoryDetails = createAsyncThunk<
  { note?: string | null; description?: string | null },
  { categoryId: string; note?: string; description?: string }
>('categories/updateCategoryDetails', async ({ categoryId, ...details }) => {
  return apiClient.put<{ note?: string | null; description?: string | null }>(`categories/${categoryId}/details`, details);
});

/** Only drafts a description with the budget's AI model; nothing is stored until updateCategoryDetails. */
export async function suggestCategoryDescription(categoryId: string): Promise<string> {
  const res = await apiClient.post<{ description: string }>(`categories/${categoryId}/description/suggest`, {});
  return res.description;
}

/** Applies `update` to every copy of the category: the flat list and its group. */
function forEachCategoryCopy(state: CategoryState, categoryId: string, update: (category: Category) => void) {
  state.allCategories.filter((category) => category.id === categoryId).forEach(update);
  for (const group of state.allCategoryGroups) {
    group.categories.filter((category) => category.id === categoryId).forEach(update);
  }
}

const categorySlice = createSlice({
  name: 'categories',
  initialState,
  reducers: {
    toggleGroupCollapse: (state, action: PayloadAction<string>) => {
      const group = state.allCategoryGroups.find((item) => item.id === action.payload);
      if (group) group.collapsed = !group.collapsed;
    }
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchInflowAmount.pending, (state) => {
        state.inflowLoading = 'pending';
      })
      .addCase(fetchInflowAmount.fulfilled, (state, action) => {
        state.inflowLoading = 'success';
        state.inflowLoaded = true;
        state.inflowAmount = action.payload;
      })
      .addCase(fetchInflowAmount.rejected, (state, action) => {
        state.inflowLoading = 'error';
        state.error = action.error.message ?? 'Failed to load inflow';
      })
      .addCase(fetchAllCategories.fulfilled, (state, action) => {
        state.allCategories = action.payload;
      })
      .addCase(fetchCategoryById.fulfilled, (state, action) => {
        const index = state.allCategories.findIndex((category) => category.id === action.payload.id);
        if (index >= 0) state.allCategories[index] = action.payload;
        else state.allCategories.push(action.payload);
      })
      .addCase(fetchAllCategoryGroups.pending, (state, action) => {
        state.groupsRequestId = action.meta.requestId;
        state.loading = 'pending';
      })
      .addCase(fetchAllCategoryGroups.fulfilled, (state, action) => {
        if (state.groupsRequestId !== action.meta.requestId) return;
        state.groupsMonth = action.meta.arg;
        state.loading = 'success';
        state.allCategoryGroups = action.payload ?? [];
      })
      .addCase(fetchAllCategoryGroups.rejected, (state, action) => {
        if (state.groupsRequestId !== action.meta.requestId) return;
        state.loading = 'error';
        state.error = action.error.message ?? 'Failed to load categories';
      })
      .addCase(updateCategoryGoal.fulfilled, (state, action) => {
        forEachCategoryCopy(state, action.meta.arg.categoryId, (category) => {
          category.goal = action.payload;
        });
      })
      .addCase(deleteCategoryGoal.fulfilled, (state, action) => {
        forEachCategoryCopy(state, action.meta.arg, (category) => {
          category.goal = null;
        });
      })
      .addCase(renameCategoryGroup.fulfilled, (state, action) => {
        const group = state.allCategoryGroups.find((item) => item.id === action.meta.arg.group.id);
        if (group) group.name = action.meta.arg.name;
      })
      .addCase(updateCategoryDetails.fulfilled, (state, action) => {
        const { categoryId } = action.meta.arg;
        const { note, description } = action.payload;
        const apply = (category: Category) => {
          if (note != null) category.note = note;
          if (description != null) category.description = description;
        };
        forEachCategoryCopy(state, categoryId, apply);
      })
      .addCase(updateCategoryBudget.fulfilled, (state, action) => {
        const { categoryId, month, budgeted } = action.payload;
        for (const group of state.allCategoryGroups) {
          for (const category of group.categories) {
            if (category.id !== categoryId) continue;
            const previous = category.budgeted?.[month] ?? 0;
            const delta = budgeted - previous;
            group.budgeted = { ...group.budgeted, [month]: (group.budgeted?.[month] ?? 0) + delta };
            group.balance = { ...group.balance, [month]: (group.balance?.[month] ?? 0) + delta };
            category.budgeted = {
              ...(category.budgeted ?? {}),
              [month]: budgeted
            };
            category.balance = {
              ...(category.balance ?? {}),
              [month]: (category.balance?.[month] ?? 0) - previous + budgeted
            };
          }
        }
      });
  }
});

export const { toggleGroupCollapse } = categorySlice.actions;
export default categorySlice.reducer;
