import { createContext, useContext, useState } from "react";
import { EMPTY_FILTERS } from "@/features/transactions/types/filter.types";
import { LoadingState } from "@/utils/common.constants";
const accounts = ["HDFC Checking", "ICICI Credit Card", "SBI Savings"];
const initial = [
  ["BigBasket", -500, 29, "Groceries", 0, "Weekly groceries", "Home"],
  [
    "Blue Tokai Coffee",
    -340,
    29,
    "Dining out",
    1,
    "Coffee with Maya",
    "Friends",
  ],
  ["Uber", -286, 28, "Transport", 0, "Ride home", "Travel"],
  ["Netflix", -649, 27, "Subscriptions", 1, "Monthly plan", "Home"],
  ["Myntra", -1890, 23, "Shopping", 1, "Winter jacket", "Personal"],
  ["Olive Bistro", -2150, 21, "Dining out", 0, "Dinner", "Friends"],
  ["Indian Railways", -1440, 18, "Transport", 0, "Train tickets", "Travel"],
  ["Apartment rent", -24000, 3, "Rent", 0, "December rent", "Home"],
  ["Acme Studio", 85000, 1, "Income", 2, "December salary", "Work"],
  ["Uber", -320, 30, "Transport", 1, "Airport", "Travel"],
  ["BigBasket", -1340, 28, "Groceries", 0, "Pantry", "Home"],
  ["Blue Tokai Coffee", -220, 21, "Dining out", 0, "Latte", "Personal"],
].map(([payeeName, amount, day, categoryName, a, note, tag], i) => ({
  id: String(i),
  date: "2026-" + (i < 9 ? "12" : "11") + "-" + String(day).padStart(2, "0"),
  payeeName,
  payeeId: payeeName,
  categoryName,
  categoryId: categoryName,
  accountId: accounts[a],
  accountName: accounts[a],
  note,
  tagId: tag,
  inflow: Math.max(0, amount),
  outflow: Math.max(0, -amount),
  status: [1, 2].includes(i) ? "UNAPPROVED" : "APPROVED",
}));
// Sample budget groups for the inline category menu.
export const categoryGroups = [
  ["Everyday Spending", ["Groceries", "Dining out", "Shopping", "Transport"]],
  ["Monthly Bills", ["Rent"]],
  ["Quality of Life", ["Subscriptions"]],
  ["Inflow", ["Income"]],
];
const fields = ["account", "category", "payee", "tag"];
export const choices = Object.fromEntries(
  fields.map((f) => [f, [...new Set(initial.map((r) => r[f + "Id"]))].sort()]),
);
const options = (f) => choices[f].map((name) => ({ id: name, name }));
function matches(r, f, skip) {
  const tests = [];
  if (f.pendingOnly && r.status !== "UNAPPROVED") return false;
  if (f.note.trim())
    tests.push(r.note.toLowerCase().includes(f.note.trim().toLowerCase()));
  if (f.dateFrom || f.dateTo)
    tests.push(
      (!f.dateFrom || r.date >= f.dateFrom) &&
        (!f.dateTo || r.date <= f.dateTo),
    );
  for (const key of fields) {
    const ids = f[key + "Ids"];
    if (key !== skip && ids.length) tests.push(ids.includes(r[key + "Id"]));
  }
  return (
    !tests.length ||
    (f.logicMode === "AND" ? tests.every(Boolean) : tests.some(Boolean))
  );
}
const Context = createContext(null);
const budget = { id: "sample", name: "Personal budget" };
const totals = (rows) => ({
  count: rows.length,
  inflow: rows.reduce((s, r) => s + r.inflow, 0),
  outflow: rows.reduce((s, r) => s + r.outflow, 0),
});
const noop = () => {};
export function Sample({ children }) {
  const [rows, setRows] = useState(initial);
  const [filters, setFilters] = useState(EMPTY_FILTERS);
  const [editing, edit] = useState(null);
  const filtered = rows.filter((r) => matches(r, filters));
  const state = {
    budgets: { selectedBudget: budget, allBudgets: [budget] },
    auth: {},
    accounts: {
      allAccounts: accounts.map((name, i) => {
        const amounts = totals(rows.filter((r) => r.accountId === name));
        return {
          name,
          id: name,
          type: ["checking", "creditCard", "savings"][i],
          balance: [46500, 0, 12300][i] + amounts.inflow - amounts.outflow,
        };
      }),
    },
    categories: { allCategories: options("category") },
    payees: { allPayees: options("payee") },
    tags: { allTags: options("tag") },
    transactions: {
      loading: LoadingState.SUCCESS,
      rows: filtered,
      pendingApprovalCount: rows.filter((r) => r.status === "UNAPPROVED")
        .length,
    },
  };
  return (
    <Context.Provider
      value={{
        state,
        filters,
        setFilters,
        rows,
        setRows,
        filtered,
        editing,
        edit,
      }}
    >
      {children}
    </Context.Provider>
  );
}
export const useAppSelector = (selector) => selector(useContext(Context).state);
export const selectTransactionRows = (s) => s.transactions.rows;
export const selectSelectedBudget = (s) => s.budgets.selectedBudget;
export const selectAllBudgets = (s) => s.budgets.allBudgets;
export const selectAllTags = (s) => s.tags.allTags;
export const selectIsDemoUser = () => true;
export const useTransactionList = () => ({
  ...useContext(Context),
  reload: noop,
  loadMore: noop,
});
export const useFilteredTotals = () => totals(useContext(Context).filtered);
export function useTransactionFacets() {
  const { rows, filters } = useContext(Context);
  return Object.fromEntries(
    fields.map((f) => [
      f === "category" ? "categories" : f + "s",
      Object.fromEntries(
        choices[f].map((name) => [
          name,
          rows.filter((r) => r[f + "Id"] === name && matches(r, filters, f))
            .length,
        ]),
      ),
    ]),
  );
}
export function useOpenTransaction() {
  const { editing, edit } = useContext(Context);
  return {
    txn: editing,
    inlineEditingId: editing?.id,
    editInline: edit,
    select: noop,
    startAdding: noop,
  };
}
export function useTransactionSaves() {
  const { editing, setRows } = useContext(Context);
  const autoSave = (patch) =>
    setRows((rows) =>
      rows
        .map((r) => (r.id === editing.id ? { ...r, ...patch } : r))
        .sort((a, b) => b.date.localeCompare(a.date)),
    );
  return { autoSave, saveInput: (key, value) => autoSave({ [key]: value }) };
}
export function useBulkSelection(visible) {
  const { setRows } = useContext(Context);
  const [picked, set] = useState([]);
  const ids = visible.map((r) => r.id).filter((id) => picked.includes(id));
  const allTicked = ids.length > 0 && ids.length === visible.length;
  const clear = () => set([]);
  return {
    ids,
    allTicked,
    hasRows: !!visible.length,
    tickedIds: new Set(ids),
    approvableIds: visible
      .filter((r) => ids.includes(r.id) && r.status === "UNAPPROVED")
      .map((r) => r.id),
    clear,
    toggle: (id) =>
      set(ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]),
    toggleAll: () => set(allTicked ? [] : visible.map((r) => r.id)),
    approveAll: () => {
      setRows((rs) =>
        rs.map((r) => (ids.includes(r.id) ? { ...r, status: "APPROVED" } : r)),
      );
      clear();
    },
    deleteAll: () => {
      setRows((rs) => rs.filter((r) => !ids.includes(r.id)));
      clear();
    },
  };
}
export const useSidePanel = () => ({ setSidePanelContent: noop });
export const useTransactionRoute = noop;
export const useReviewInbox = () => ({ items: [], count: 0 });
export const useAlerts = () => ({
  alerts: [],
  unread: 0,
  reload: noop,
  markRead: noop,
});
export const useMyInvites = () => ({ invites: [], reload: noop });
export const useAccountProfile = () => ({ name: "Demo user", providers: [] });
export const useAppDispatch = () => noop;
export const logout = noop,
  setSelectedBudget = noop,
  updateBudgetSelection = noop;
export const Bills = () => null,
  TransactionDetailPanel = () => null,
  MobileTransactionDetail = () => null;
