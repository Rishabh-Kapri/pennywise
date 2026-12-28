import { DateField } from '../../../components/DateField';
import { layout } from '../../../components/layout';
import { View } from 'react-native';
import { Caption } from '../../../components/AppText';
import { TextField } from '../../../components/Form';
import type { LoanSetup } from '../loanSetup';

export function LoanSetupFields({
  loan,
  accountName,
  onChange,
  onPickDate
}: {
  loan: LoanSetup;
  accountName: string;
  onChange: (patch: Partial<LoanSetup>) => void;
  onPickDate: (picker: 'loanStart' | 'firstEmi') => void;
}) {
  return (
    <>
      <TextField
        label="Loan account number (optional)"
        value={loan.number}
        maxLength={40}
        autoComplete="off"
        onChangeText={(number) => onChange({ number })}
      />
      <TextField
        label="Amount borrowed ₹"
        value={loan.balance}
        placeholder="500000"
        keyboardType="decimal-pad"
        onChangeText={(balance) => onChange({ balance })}
      />
      <DateField label="Disbursed on" value={loan.start} onOpen={() => onPickDate('loanStart')} />
      <DateField label="First EMI on" value={loan.firstEmi} onOpen={() => onPickDate('firstEmi')} />
      <View style={layout.columnsMd}>
        <View style={layout.grow}>
          <TextField
            label="Rate at start (% a year)"
            value={loan.rate}
            placeholder="9.5"
            keyboardType="decimal-pad"
            onChangeText={(rate) => onChange({ rate })}
          />
        </View>
        <View style={layout.grow}>
          <TextField
            label="EMI at start ₹"
            value={loan.payment}
            placeholder="12000"
            keyboardType="decimal-pad"
            onChangeText={(payment) => onChange({ payment })}
          />
        </View>
      </View>
      <Caption>
        A “{accountName || 'Loan'}: Loan” category group is added to the budget for the payments. Add later rate changes from the Loans screen.
      </Caption>
    </>
  );
}
