import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import type { TransactionsLocationState } from '@/features/transactions/types/filter.types';
import { LoadingState } from '@/utils';
import { usePayeeActions } from '../hooks/usePayeeActions';
import { usePayeeData } from '../hooks/usePayeeData';
import { usePayeeRoute } from '../hooks/usePayeeRoute';
import type { PayeeFilter, PayeeSort } from '../payeeRows';
import type { Payee, PayeeRule } from '../types/payee.types';
import { DeleteDialog, type PendingDelete } from './DeleteDialog';
import { MergePayeesModal } from './MergePayeesModal';
import { NewPayeeDialog } from './NewPayeeDialog';
import { NoPayeeSelected } from './NoPayeeSelected';
import { PayeeDetail } from './PayeeDetail';
import { PayeeList } from './PayeeList';
import { PayeesHeader } from './PayeesHeader';
import { PayeesToolbar } from './PayeesToolbar';
import { RulesView } from './RulesView';
import parts from './PayeeParts.module.css';
import styles from './Payees.module.css';

export default function Payees() {
  const navigate = useNavigate();
  const { view, selectedId, setParams } = usePayeeRoute();
  const { allPayees, loading, error, statsById, rules, rulesLoading, categoryNameById, rulesByPayee, duplicateGroups } =
    usePayeeData();
  const actions = usePayeeActions();
  const { saving, saveRule } = actions;

  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<PayeeFilter>('all');
  const [sort, setSort] = useState<PayeeSort>('name');
  const [checkedIds, setCheckedIds] = useState<string[]>([]);
  const [merge, setMerge] = useState<{ ids: string[]; suggestedTargetId?: string } | null>(null);
  const [pendingDelete, setPendingDelete] = useState<PendingDelete | null>(null);
  const [isCreating, setIsCreating] = useState(false);

  const selectedPayee = allPayees.find((payee) => payee.id === selectedId) ?? null;

  // drop checks for payees that no longer exist (merged or deleted)
  useEffect(() => {
    setCheckedIds((prev) => {
      const next = prev.filter((id) => allPayees.some((payee) => payee.id === id));
      return next.length === prev.length ? prev : next;
    });
  }, [allPayees]);

  /** Shows a payee in the list, whatever filter was on. */
  const openPayee = (id: string | null) => {
    setFilter('all');
    setParams({ view: 'payees', payee: id });
  };

  const handleCreate = async (name: string) => {
    const created = await actions.create(name);
    if (!created) return;
    setIsCreating(false);
    openPayee(created.id ?? null);
  };

  const handleMerge = async (targetId: string, sourceIds: string[], name: string) => {
    const target = allPayees.find((payee) => payee.id === targetId);
    if (!(await actions.merge(target, targetId, sourceIds, name))) return;
    setMerge(null);
    setCheckedIds([]);
    setParams({ view: 'payees', payee: targetId });
    if (filter === 'duplicates' && duplicateGroups.length <= 1) setFilter('all');
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    if (pendingDelete.kind === 'rule') {
      if (await actions.removeRule(pendingDelete.rule)) setPendingDelete(null);
      return;
    }
    const { ids } = pendingDelete;
    const failed = await actions.remove(ids);
    if (!failed) return;
    setPendingDelete(null);
    setCheckedIds((prev) => prev.filter((id) => failed.includes(id)));
    if (ids.includes(selectedId) && !failed.includes(selectedId)) setParams({ payee: null });
  };

  const viewTransactions = (payee: Payee) => {
    const state: TransactionsLocationState = { payeeFilter: { id: payee.id!, name: payee.name } };
    navigate('/transactions', { state });
  };

  const askDeletePayees = (ids: string[]) => setPendingDelete({ kind: 'payees', ids });
  const askDeleteRule = (rule: PayeeRule) => setPendingDelete({ kind: 'rule', rule });

  return (
    <section className={`${styles.page} ${selectedPayee && view === 'payees' ? styles.hasSelection : ''}`}>
      <PayeesHeader
        payees={allPayees}
        statsById={statsById}
        ruleCount={rules.length}
        onCreate={() => setIsCreating(true)}
      />
      <PayeesToolbar
        view={view}
        onViewChange={(next) => setParams({ view: next })}
        search={search}
        onSearchChange={setSearch}
      />

      {error && allPayees.length === 0 && <div className={styles.errorState}>{error}</div>}

      {view === 'payees' ? (
        <div className={styles.contentGrid}>
          <PayeeList
            payees={allPayees}
            statsById={statsById}
            rulesByPayee={rulesByPayee}
            duplicateGroups={duplicateGroups}
            search={search}
            filter={filter}
            sort={sort}
            selectedId={selectedId}
            checkedIds={checkedIds}
            loading={loading === LoadingState.PENDING}
            onFilterChange={(next) => {
              setFilter(next);
              setCheckedIds([]);
            }}
            onSortChange={setSort}
            onSelect={(id) => setParams({ payee: id })}
            onCheckedChange={setCheckedIds}
            onMerge={(ids, suggestedTargetId) => setMerge({ ids, suggestedTargetId })}
            onDelete={askDeletePayees}
          />
          <aside className={`${parts.card} ${styles.detailPanel}`}>
            {selectedPayee ? (
              <PayeeDetail
                // A renamed payee starts afresh too, as another one would.
                key={`${selectedPayee.id}:${selectedPayee.name}`}
                payee={selectedPayee}
                stats={statsById[selectedPayee.id!]}
                rules={rulesByPayee[selectedPayee.id!] ?? []}
                allRules={rules}
                payees={allPayees}
                categoryNameById={categoryNameById}
                saving={saving}
                onBack={() => setParams({ payee: null })}
                onRename={(name) => actions.rename(selectedId, name)}
                onDelete={() => askDeletePayees([selectedPayee.id!])}
                onMerge={() => setMerge({ ids: [selectedPayee.id!], suggestedTargetId: selectedPayee.id })}
                onViewTransactions={() => viewTransactions(selectedPayee)}
                onSaveRule={saveRule}
                onDeleteRule={askDeleteRule}
              />
            ) : (
              <NoPayeeSelected duplicates={duplicateGroups.length} onReview={() => setFilter('duplicates')} />
            )}
          </aside>
        </div>
      ) : (
        <RulesView
          rules={rules}
          payees={allPayees}
          categoryNameById={categoryNameById}
          search={search}
          loading={rulesLoading === LoadingState.PENDING}
          saving={saving}
          onOpenPayee={(id) => {
            setSearch('');
            openPayee(id);
          }}
          onSaveRule={saveRule}
          onDeleteRule={askDeleteRule}
        />
      )}

      <MergePayeesModal
        isOpen={merge !== null}
        initialIds={merge?.ids ?? []}
        suggestedTargetId={merge?.suggestedTargetId}
        payees={allPayees}
        statsById={statsById}
        saving={saving}
        onClose={() => setMerge(null)}
        onConfirm={handleMerge}
      />

      <DeleteDialog
        pending={pendingDelete}
        payees={allPayees}
        statsById={statsById}
        saving={saving}
        onClose={() => setPendingDelete(null)}
        onConfirm={confirmDelete}
        onMergeInstead={(ids) => {
          setPendingDelete(null);
          setMerge({ ids });
        }}
      />

      <NewPayeeDialog
        isOpen={isCreating}
        payees={allPayees}
        saving={saving}
        onClose={() => setIsCreating(false)}
        onCreate={handleCreate}
        onOpenExisting={(id) => {
          setIsCreating(false);
          openPayee(id);
        }}
      />
    </section>
  );
}
