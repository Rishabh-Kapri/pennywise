import { formatCount } from '@/utils/format';
import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { Brain, MagnifyingGlass } from '@phosphor-icons/react';
import { useCallback, useEffect, useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { useSearchParams } from 'react-router-dom';
import { Button, Input, Pill, Segmented } from '@/components/common';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { apiClient, errorMessage, toast } from '@/utils';
import { basisText, learnedSections, placeText, type Learned } from './learned';
import { TryItOut } from './TryItOut';
import styles from './WhatPennywiseLearned.module.css';

function LearnedRow({ item, canEdit, onChanged }: { item: Learned; canEdit: boolean; onChanged: () => Promise<void> }) {
  const [open, setOpen] = useState(false);
  const [forgetting, setForgetting] = useState(false);
  const [busy, setBusy] = useState(false);
  const filed = item.kind === 'merchant' || item.kind === 'category';

  const close = () => {
    setOpen(false);
    setForgetting(false);
  };
  const run = async (action: () => Promise<unknown>, failure: string) => {
    setBusy(true);
    try {
      await action();
      close();
    } catch (err) {
      toast.error(failure, { description: errorMessage(err, 'Try again.') });
    }
    await onChanged();
    setBusy(false);
  };
  const correct = (categoryId: string | null) =>
    run(() => apiClient.put(`memory/${item.id}`, { categoryId }), 'Could not change this');

  return (
    <li className={styles.row}>
      <span className={styles.rowText}>
        <span className={styles.name}>{item.name}</span>
        <span className={styles.muted}>{basisText(item)}</span>
      </span>
      {filed && <span className={item.state === 'settled' ? styles.place : styles.unsettled}>{placeText(item)}</span>}
      {canEdit && (
        <Button variant="ghost" size="sm" aria-expanded={open} aria-label={`${open ? 'Close' : 'Change'} ${item.name}`} onClick={() => (open ? close() : setOpen(true))}>
          {open ? 'Close' : 'Change'}
        </Button>
      )}
      {open && (
        <div className={styles.edit}>
          {forgetting ? (
            <>
              <span className={styles.muted}>Forget {item.name} and every choice behind it?</span>
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => setForgetting(false)}>
                Keep
              </Button>
              <Button
                variant="dangerGhost"
                size="sm"
                disabled={busy}
                onClick={() => void run(() => apiClient.delete(`memory/${item.id}`), 'Could not forget this')}
              >
                Forget
              </Button>
            </>
          ) : (
            <>
              {filed && (
                <div className={styles.picker}>
                  <CategoryDropdown
                    variant="form"
                    required
                    placeholder="Choose a category"
                    value={item.state === 'settled' ? (item.places[0]?.name ?? '') : ''}
                    onClick={(id) => id && !busy && void correct(id)}
                  />
                </div>
              )}
              {item.kind === 'merchant' && item.state !== 'depends' && (
                <Button variant="secondary" size="sm" disabled={busy} onClick={() => void correct(null)}>
                  It depends
                </Button>
              )}
              <Button variant="dangerGhost" size="sm" disabled={busy} onClick={() => setForgetting(true)}>
                Forget
              </Button>
            </>
          )}
        </div>
      )}
    </li>
  );
}

function BudgetMemory({ canEdit }: { canEdit: boolean }) {
  const [learned, setLearned] = useState<Learned[]>();
  const [failed, setFailed] = useState(false);
  const [search, setSearch] = useState('');

  const load = useCallback(
    () =>
      apiClient
        .get<Learned[]>('memory')
        .then((list) => {
          setLearned(list);
          setFailed(false);
        })
        .catch(() => setFailed(true)),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);

  const sections = learnedSections(learned ?? [], search);
  return (
    <div className={styles.page}>
      <p className={styles.muted}>
        Pennywise uses this to suggest categories. It comes from the choices people make in this budget, and changing it
        here doesn't move past payments.
      </p>
      {failed && (
        <p className={styles.muted} role="alert">
          Could not load what Pennywise learned.{' '}
          <Button variant="ghost" size="sm" onClick={() => void load()}>
            Try again
          </Button>
        </p>
      )}
      {learned && learned.length > 0 && (
        <Input
          type="search"
          aria-label="Search what Pennywise learned"
          placeholder="Search a payee, thing or category"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
      )}
      {!failed && learned && sections.length === 0 && (
        learned.length === 0 ? (
          <SettingsEmpty icon={Brain} title="Nothing yet">
            Approve or correct a few payments and what they teach shows up here.
          </SettingsEmpty>
        ) : (
          <SettingsEmpty icon={MagnifyingGlass} title={`Nothing matches “${search.trim()}”.`} />
        )
      )}
      {sections.map(({ title, items }) => (
        <section key={title} className={styles.section} aria-label={title}>
          <h3>{title} <Pill>{formatCount(items.length)}</Pill></h3>
          <ul className={styles.list}>
            {items.map((item) => (
              <LearnedRow key={`${item.kind} ${item.merchant ?? ''} ${item.name}`} item={item} canEdit={canEdit} onChanged={load} />
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

/** What the selected budget's agents remember, to see, correct or drop. */
export default function WhatPennywiseLearned() {
  const budget = useAppSelector(selectSelectedBudget);
  const canEdit = budget?.role !== 'viewer';
  const [searchParams, setSearchParams] = useSearchParams();
  // It runs the owner's models, so it isn't for people who may only look.
  const trying = canEdit && searchParams.get('view') === 'try';
  const show = (view: 'learned' | 'try') =>
    setSearchParams(
      (params) => {
        if (view === 'try') params.set('view', 'try');
        else params.delete('view');
        return params;
      },
      { replace: true },
    );
  return (
    <div className={styles.page}>
      {canEdit && (
        <Segmented
          className={styles.views}
          label="View"
          options={[
            { value: 'learned', label: 'Learned' },
            { value: 'try', label: 'Try it out' },
          ]}
          value={trying ? 'try' : 'learned'}
          onChange={show}
        />
      )}
      {trying ? <TryItOut key={budget?.id} /> : <BudgetMemory key={budget?.id} canEdit={canEdit} />}
    </div>
  );
}
