import { DatePickerOverlay } from '../../../components/DatePicker';
import { PickerOverlay } from '../../../components/Picker';
import { todayKey } from '../../../utils/date';
import { usePickerOptions } from '../../transactions/usePickerOptions';
import type { FormPatch, RuleForm } from '../ruleForm';

export type RulePicker = 'account' | 'payee' | 'category' | 'nextDate' | 'endDate';

/** The picker open over the rule editor. */
export function RulePickers({
  overlay,
  form,
  onChange,
  onClose
}: {
  overlay: RulePicker;
  form: RuleForm;
  onChange: FormPatch;
  onClose: () => void;
}) {
  const { accountOptions, payeeOptions, categoryOptions } = usePickerOptions();
  const pick = (patch: Partial<RuleForm>) => {
    onChange(patch);
    onClose();
  };

  switch (overlay) {
    case 'account':
      return (
        <PickerOverlay
          title="Account"
          options={accountOptions}
          selectedId={form.accountId}
          searchPlaceholder="Search accounts"
          onSelect={(id) => pick(id ? { accountId: id } : {})}
          onClose={onClose}
        />
      );
    case 'payee':
      return (
        <PickerOverlay
          title="Payee"
          options={payeeOptions}
          selectedId={form.payeeId}
          searchPlaceholder="Search payees"
          onSelect={(id) => pick(id ? { payeeId: id } : {})}
          onClose={onClose}
        />
      );
    case 'category':
      return (
        <PickerOverlay
          title="Category"
          options={categoryOptions}
          selectedId={form.categoryId}
          searchPlaceholder="Search categories"
          clearLabel="Uncategorized"
          onSelect={(id) => pick({ categoryId: id })}
          onClose={onClose}
        />
      );
    default:
      return (
        <DatePickerOverlay
          title={overlay === 'nextDate' ? 'Next date' : 'End date'}
          value={form[overlay] || form.nextDate || todayKey()}
          onSelect={(date) => pick({ [overlay]: date })}
          onClose={onClose}
        />
      );
  }
}
