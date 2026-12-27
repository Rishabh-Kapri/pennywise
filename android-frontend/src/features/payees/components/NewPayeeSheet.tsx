import { useEffect, useState } from 'react';
import { Alert, Pressable, StyleSheet, TextInput, View } from 'react-native';
import { TriangleAlert } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Sheet } from '../../../components/Sheet';
import { colors, spacing } from '../../../theme';
import { normalizePayeeName } from '../payeeUtils';
import { createPayee, refreshPayeeData } from '../store/payeeSlice';
import type { Payee } from '../types';
import { errorText } from '../../../utils/errors';

export function NewPayeeSheet({
  visible,
  payees,
  onClose,
  onOpen
}: {
  visible: boolean;
  payees: Payee[];
  onClose: () => void;
  onOpen: (id: string) => void;
}) {
  const dispatch = useAppDispatch();
  const [name, setName] = useState('');
  const [saving, setSaving] = useState(false);
  const key = normalizePayeeName(name);
  const similar = key.length >= 3 ? payees.filter((payee) => payee.id && normalizePayeeName(payee.name) === key) : [];

  useEffect(() => {
    if (visible) setName('');
  }, [visible]);

  const create = async () => {
    const trimmed = name.trim();
    if (!trimmed) return;
    setSaving(true);
    try {
      const created = await dispatch(createPayee({ name: trimmed })).unwrap();
      dispatch(refreshPayeeData());
      onClose();
      if (created.id) onOpen(created.id);
    } catch (err) {
      Alert.alert("Couldn't add payee", errorText(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      visible={visible}
      title="New payee"
      onClose={onClose}
      footer={
        <Button disabled={!name.trim() || saving} onPress={() => void create()}>
          {saving ? 'Adding…' : 'Add payee'}
        </Button>
      }
    >
      <View style={styles.newBody}>
        <TextInput
          value={name}
          onChangeText={setName}
          autoFocus
          placeholder="Payee name"
          placeholderTextColor={colors.faint}
          style={layout.input}
          onSubmitEditing={() => void create()}
        />
        {similar.map((payee) => (
          <Pressable key={payee.id} style={layout.notice} onPress={() => payee.id && (onClose(), onOpen(payee.id))}>
            <TriangleAlert size={14} color={colors.warning} />
            <AppText variant="caption" style={[layout.grow, layout.textWarning]}>
              “{payee.name}” looks like the same payee. Open it instead?
            </AppText>
          </Pressable>
        ))}
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  newBody: {
    gap: spacing.md,
    paddingBottom: spacing.sm
  }
});
