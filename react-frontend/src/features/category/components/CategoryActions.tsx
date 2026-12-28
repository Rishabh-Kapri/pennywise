import type React from 'react';
import { useId, useRef, useState, type ComponentProps } from 'react';
import {
  ArrowLeft,
  ArrowRight,
  CaretRight,
  Check,
  DotsThree,
  Eye,
  EyeSlash,
  FolderSimple,
  PencilSimple,
  Plus,
} from '@phosphor-icons/react';
import { Popover } from '@/components/common/Popover/Popover';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { attempt, toast } from '@/utils';
import type { Category, CategoryGroup } from '../types/category.types';
import {
  createCategory,
  isUserGroup,
  renameCategoryGroup,
  selectCategoryGroups,
  updateCategory,
  type CategoryChanges,
} from '../store/categorySlice';
import { IconButton } from '@/components/common';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import styles from './CategoryActions.module.css';
import groupStyles from './CategoryGroup.module.css';

interface NameFormProps extends ComponentProps<'input'> {
  label: string;
  saveLabel?: string;
  hint?: string;
  initial?: string;
  onSave: (name: string) => Promise<unknown>;
}

/** Asks for one name, starting from `initial` when it's a rename. */
function NameForm({ label, saveLabel = 'Save name', hint = 'Enter to save', initial = '', onSave, ...input }: NameFormProps) {
  const id = useId();
  const [name, setName] = useState(initial);
  const [saving, setSaving] = useState(false);
  const trimmed = name.trim();

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!trimmed || saving) return;
    setSaving(true);
    try {
      await onSave(trimmed);
    } finally {
      setSaving(false);
    }
  };

  return (
    <form className={styles.form} onSubmit={submit}>
      <label className={styles.formLabel} htmlFor={id}>
        {label}
      </label>
      <div className={styles.inputRow}>
        <input
          id={id}
          className={styles.input}
          value={name}
          onChange={(e) => setName(e.target.value)}
          onFocus={(e) => e.target.select()}
          autoComplete="off"
          autoFocus
          {...input}
        />
        <IconButton
          label={saveLabel}
          variant="primary"
          size="sm"
          type="submit"
          disabled={!trimmed || trimmed === initial || saving}
          icon={<ArrowRight size={16} weight="bold" />}
        />
      </div>
      <span className={styles.hint}>{hint} · Esc to cancel</span>
    </form>
  );
}

/** The groups a category can move to. Its own component so a closed menu doesn't follow every change to the groups. */
function MoveTargets({ category, onMove }: { category: Category; onMove: (group: CategoryGroup) => void }) {
  const { allCategoryGroups } = useAppSelector(selectCategoryGroups);
  return (
    <div className={styles.groupList} role="menu" aria-label="Move to group">
      {allCategoryGroups.filter(isUserGroup).map((group) => {
        const isCurrent = group.id === category.categoryGroupId;
        return (
          <button
            key={group.id}
            type="button"
            role="menuitemradio"
            aria-checked={isCurrent}
            className={`${styles.item} ${isCurrent ? styles.current : ''}`}
            disabled={isCurrent}
            onClick={() => onMove(group)}>
            <span className={styles.itemLabel}>{group.name}</span>
            {isCurrent && <Check size={14} weight="bold" className={styles.itemCaret} />}
          </button>
        );
      })}
    </div>
  );
}

type Mode = 'menu' | 'rename' | 'move';

interface CategoryActionsProps {
  category: Category;
}

/** Rename, move to another group, hide/unhide. */
export function CategoryActions({ category }: CategoryActionsProps) {
  const dispatch = useAppDispatch();
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const [isOpen, setIsOpen] = useState(false);
  const [mode, setMode] = useState<Mode>('menu');

  if (category.isSystem) return null;

  const close = () => {
    setIsOpen(false);
    setMode('menu');
  };

  const apply = (changes: CategoryChanges, success: string) =>
    attempt("Couldn't update category", async () => {
      await dispatch(updateCategory({ category, changes })).unwrap();
      toast.success(success);
      close();
    }, 'Please try again.');

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        className={`${styles.trigger} ${isOpen ? styles.triggerOpen : ''}`}
        aria-label={`${category.name} options`}
        aria-haspopup="menu"
        aria-expanded={isOpen}
        onClick={(e) => {
          e.stopPropagation();
          if (isOpen) close();
          else setIsOpen(true);
        }}>
        <DotsThree size={18} weight="bold" />
      </button>
      {isOpen && (
        <Popover
          id={`category-actions-${category.id}`}
          isOpen
          onClose={close}
          triggerRef={triggerRef}
          placement="bottom"
          width={260}>
          {/* the popover is portalled, but React still bubbles its clicks to the row */}
          <div onClick={(e) => e.stopPropagation()}>
            {mode === 'menu' && (
              <div className={styles.menu} role="menu" aria-label={`${category.name} options`}>
                <button type="button" role="menuitem" className={styles.item} onClick={() => setMode('rename')}>
                  <PencilSimple size={16} />
                  Rename
                </button>
                <button type="button" role="menuitem" className={styles.item} onClick={() => setMode('move')}>
                  <FolderSimple size={16} />
                  Move to group
                  <CaretRight size={12} className={styles.itemCaret} />
                </button>
                <div className={styles.separator} />
                <button
                  type="button"
                  role="menuitem"
                  className={styles.item}
                  onClick={() =>
                    apply(
                      { hidden: !category.hidden },
                      category.hidden ? `${category.name} is visible again` : `${category.name} hidden`,
                    )
                  }>
                  {category.hidden ? <Eye size={16} /> : <EyeSlash size={16} />}
                  {category.hidden ? 'Unhide' : 'Hide'}
                </button>
              </div>
            )}
  
            {mode === 'rename' && (
              <NameForm
                label="Rename category"
                maxLength={100}
                initial={category.name}
                onSave={(name) => apply({ name }, 'Category renamed')}
              />
            )}
  
            {mode === 'move' && (
              <div className={styles.menu}>
                <button type="button" className={styles.back} onClick={() => setMode('menu')}>
                  <ArrowLeft size={14} />
                  Move {category.name} to
                </button>
                  <MoveTargets category={category} onMove={(group) => apply({ categoryGroupId: group.id ?? '' }, `Moved to ${group.name}`)} />
              </div>
            )}
          </div>
        </Popover>
      )}
    </>
  );
}

/** Pencil button that renames a category group in place. */
export function GroupRenameButton({ group }: { group: CategoryGroup }) {
  const dispatch = useAppDispatch();
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const [isOpen, setIsOpen] = useState(false);

  if (!group.id || !isUserGroup(group)) return null;

  const save = (name: string) =>
    attempt("Couldn't rename group", async () => {
      await dispatch(renameCategoryGroup({ group, name })).unwrap();
      toast.success('Group renamed');
      setIsOpen(false);
    }, 'Please try again.');

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        className={`${styles.trigger} ${isOpen ? styles.triggerOpen : ''}`}
        aria-label={`Rename ${group.name}`}
        title="Rename group"
        onClick={(e) => {
          e.stopPropagation();
          setIsOpen((open) => !open);
        }}>
        <PencilSimple size={14} />
      </button>
      {isOpen && (
        <Popover
          id={`group-rename-${group.id}`}
          isOpen
          onClose={() => setIsOpen(false)}
          triggerRef={triggerRef}
          placement="bottom"
          width={280}>
          <div onClick={(e) => e.stopPropagation()}>
            <NameForm label="Rename group" maxLength={100} initial={group.name} onSave={save} />
          </div>
        </Popover>
      )}
    </>
  );
}

/** The plus on a group's row, which asks for a new category's name. */
export function AddCategoryButton({ group }: { group: CategoryGroup }) {
  const dispatch = useAppDispatch();
  const budgetId = useAppSelector(selectSelectedBudget)?.id ?? '';
  const triggerRef = useRef<HTMLDivElement>(null);
  const [isOpen, setIsOpen] = useState(false);

  if (!group.id || !isUserGroup(group)) return null;

  const add = async (name: string) => {
    const result = await dispatch(createCategory({ name, budgetId, categoryGroupId: group.id!, budgeted: {} }));
    if (createCategory.rejected.match(result)) {
      toast.error('Failed to create category');
      return;
    }
    setIsOpen(false);
    toast.success('Category created');
  };

  return (
    <div className={`${groupStyles.addCategory} ${isOpen ? groupStyles.addOpen : ''}`}>
      <div ref={triggerRef} onClick={() => setIsOpen(!isOpen)}>
        <span
          className={groupStyles.addButton}
          role="button"
          tabIndex={0}
          aria-label={`Add category to ${group.name}`}
          title="Add category">
          <Plus size={13} weight="bold" />
        </span>
      </div>
      <Popover
        id={`category-form-${group.id}`}
        isOpen={isOpen}
        onClose={() => setIsOpen(false)}
        triggerRef={triggerRef}
        width={300}>
        <NameForm
          label="New category"
          saveLabel="Create category"
          hint="Press Enter to add"
          placeholder="e.g. Groceries"
          required
          onSave={add}
        />
      </Popover>
    </div>
  );
}
