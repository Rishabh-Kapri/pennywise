import { useCallback, useEffect, useState } from 'react';
import { Alert } from 'react-native';
import * as Google from 'expo-auth-session/providers/google';
import { Prompt, ResponseType } from 'expo-auth-session';
import * as WebBrowser from 'expo-web-browser';
import { config } from '../../config/env';
import { apiClient } from '../../utils/api';
import { errorMessage } from '../../utils/errors';
import type { MailConnection } from './types';

WebBrowser.maybeCompleteAuthSession();

const GMAIL_READ_SCOPE = 'https://www.googleapis.com/auth/gmail.readonly';

/**
 * The selected budget's mailboxes, and Google's consent flow for adding one.
 * The app's grant is a PKCE code for the Android client, so the redirect URI
 * and verifier go to the API with it (the web sends a popup code alone).
 * Google only returns a refresh token from its consent screen, so consent is
 * always asked for.
 */
export function useMailConnections(budgetId: string | undefined) {
  const [connections, setConnections] = useState<MailConnection[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [connecting, setConnecting] = useState(false);

  const [request, response, promptAsync] = Google.useAuthRequest({
    responseType: ResponseType.Code,
    shouldAutoExchangeCode: false,
    webClientId: config.googleClientId,
    androidClientId: config.androidGoogleClientId,
    scopes: [GMAIL_READ_SCOPE],
    prompt: [Prompt.SelectAccount, Prompt.Consent],
    // Keeps this grant to read-only, even for users who logged in with more.
    extraParams: { access_type: 'offline', include_granted_scopes: 'false' }
  });

  const load = useCallback(async () => {
    try {
      setConnections((await apiClient.get<MailConnection[]>('mail-connections')) ?? []);
      setLoadError(null);
    } catch (err) {
      setLoadError(errorMessage(err, "Couldn't load your mailboxes."));
    }
  }, []);

  useEffect(() => {
    if (!budgetId) return;
    setConnections(null);
    void load();
  }, [budgetId, load]);

  const saveConnection = (connection: MailConnection) =>
    setConnections((current) => {
      const list = current ?? [];
      return list.some(({ id }) => id === connection.id)
        ? list.map((existing) => (existing.id === connection.id ? connection : existing))
        : [...list, connection];
    });

  useEffect(() => {
    if (!response) return;
    if (response.type === 'success' && response.params.code) {
      const code = response.params.code;
      setConnecting(true);
      apiClient
        .post<MailConnection>('mail-connections', {
          code,
          redirectUri: request?.redirectUri,
          codeVerifier: request?.codeVerifier
        })
        .then((connected) => {
          saveConnection(connected);
          setLoadError(null);
          Alert.alert('Gmail connected', connected.account);
        })
        .catch((err: unknown) => Alert.alert("Couldn't connect Gmail", errorMessage(err, 'Please try again.')))
        .finally(() => setConnecting(false));
    } else if (response.type === 'error') {
      Alert.alert("Couldn't connect Gmail", response.error?.message ?? 'Google sign-in failed. Please try again.');
    }
    // Runs once per response; the request is only read for the redirect and verifier it used.
  }, [response]);

  const connect = () => {
    if (!request) {
      Alert.alert("Couldn't connect Gmail", "Google sign-in hasn't loaded. Please try again.");
      return;
    }
    void promptAsync();
  };

  const setPaused = async (connection: MailConnection, paused: boolean) => {
    try {
      saveConnection(await apiClient.patch<MailConnection>(`mail-connections/${connection.id}`, { paused }));
    } catch (err) {
      Alert.alert(paused ? "Couldn't pause this mailbox" : "Couldn't resume this mailbox", errorMessage(err, 'Please try again.'));
    }
  };

  /** Reads what arrived since the last check. Mail already imported isn't added again. */
  const syncNow = async (connection: MailConnection) => {
    try {
      await apiClient.post(`mail-connections/${connection.id}/sync`, {});
      Alert.alert('Checking for new mail', 'New transactions appear as they are read.');
    } catch (err) {
      Alert.alert("Couldn't start a sync", errorMessage(err, 'Please try again.'));
    }
  };

  const disconnect = async (connection: MailConnection) => {
    try {
      await apiClient.delete(`mail-connections/${connection.id}`);
      setConnections((current) => (current ?? []).filter(({ id }) => id !== connection.id));
    } catch (err) {
      Alert.alert("Couldn't disconnect this mailbox", errorMessage(err, 'Please try again.'));
    }
  };

  return {
    connections,
    loadError,
    connecting,
    ready: Boolean(request) && Boolean(config.androidGoogleClientId),
    connect,
    setPaused,
    syncNow,
    disconnect,
    reload: load
  };
}
