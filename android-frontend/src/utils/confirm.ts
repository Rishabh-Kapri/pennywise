import { Alert } from 'react-native';

/** Asks before something that can't be undone. `action` names it on the button. */
export function confirmDestructive(
  title: string,
  message: string,
  action: string,
  onConfirm: () => void,
  cancel = 'Cancel'
) {
  Alert.alert(title, message, [
    { text: cancel, style: 'cancel' },
    { text: action, style: 'destructive', onPress: onConfirm }
  ]);
}
