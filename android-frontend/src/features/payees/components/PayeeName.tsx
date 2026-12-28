import { useState } from 'react';
import { Pressable, TextInput, View } from 'react-native';
import { Check, Pencil } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { colors } from '../../../theme';

/** A name that turns into a text field when tapped. */
export function PayeeName({
  name: current,
  editable,
  onRename
}: {
  name: string;
  editable: boolean;
  onRename: (name: string) => Promise<boolean>;
}) {
  const [renaming, setRenaming] = useState(false);
  const [name, setName] = useState(current);

  const submit = async () => {
    const next = name.trim();
    if (!next || next === current) {
      setRenaming(false);
      setName(current);
      return;
    }
    if (await onRename(next)) setRenaming(false);
  };

  if (renaming) {
    return (
      <View style={layout.rowSm}>
        <TextInput
          value={name}
          onChangeText={setName}
          autoFocus
          onSubmitEditing={() => void submit()}
          style={[layout.input, layout.grow]}
        />
        <Pressable style={layout.iconButtonMd} onPress={() => void submit()}>
          <Check size={17} color={colors.primary} />
        </Pressable>
      </View>
    );
  }
  return (
    <Pressable style={layout.rowSm} disabled={!editable} onPress={() => setRenaming(true)}>
      <AppText variant="title" numberOfLines={2} style={layout.shrink}>
        {current}
      </AppText>
      {editable ? <Pencil size={15} color={colors.faint} /> : null}
    </Pressable>
  );
}
