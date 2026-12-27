import { Image, StyleSheet } from 'react-native';
import { InitialAvatar } from '../../../components/InitialAvatar';

export function Avatar({ name, email, picture }: { name: string; email: string; picture?: string }) {
  if (picture) return <Image source={{ uri: picture }} style={styles.photo} />;
  return <InitialAvatar name={name || email} size={38} />;
}

const styles = StyleSheet.create({
  photo: {
    width: 38,
    height: 38,
    borderRadius: 19
  }
});
