import { useCallback, useEffect, useRef } from 'react';
import { config } from '../../config/env';
import { refreshAccessToken, selectAccessToken } from '../auth/store/authSlice';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { jobsMayHaveChanged } from '../jobs/store/jobSlice';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { parseJWT } from '../../utils/auth';
import { useAppDispatch, useAppSelector } from '../../app/hooks';
import { selectCurrentAgentStreamId } from '../agent/store/agentSlice';
import {
  agentAction,
  buildAgentRoomSubscription,
  getAgentRoomId,
  messageMatchesAgentRoom,
  type WebSocketMessage
} from './agentRoom';

const RECONNECT_DELAY_MS = 3000;
const TOKEN_EXPIRY_BUFFER_MS = 30000;
const JOB_UPDATE_EVENT = 'pennywise::jobs::update';

function getWebSocketUrl(accessToken: string, budgetId: string) {
  const apiUrl = new URL(config.apiBaseUrl);
  const protocol = apiUrl.protocol === 'https:' ? 'wss:' : 'ws:';
  const params = new URLSearchParams({ token: accessToken, budgetId });
  return `${protocol}//${apiUrl.host}/ws?${params.toString()}`;
}

function isTokenExpiringSoon(accessToken: string) {
  const parsed = parseJWT(accessToken);
  if (!parsed?.exp) return true;
  return Date.now() >= parsed.exp * 1000 - TOKEN_EXPIRY_BUFFER_MS;
}

export function WebSocketProvider() {
  const dispatch = useAppDispatch();
  const accessToken = useAppSelector(selectAccessToken);
  const currentAgentStreamId = useAppSelector(selectCurrentAgentStreamId);
  const currentUser = useAppSelector((state) => state.auth.user);
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const budgetId = selectedBudget?.id;
  const socketRef = useRef<WebSocket | null>(null);
  const reconnectRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastSubscribedAgentRoomRef = useRef<string | null>(null);
  const currentAgentStreamIdRef = useRef<string | null>(null);
  const currentBudgetIdRef = useRef<string | undefined>(undefined);
  const currentUserIdRef = useRef<string | undefined>(undefined);

  currentAgentStreamIdRef.current = currentAgentStreamId;
  currentBudgetIdRef.current = budgetId;
  currentUserIdRef.current = currentUser?.id;

  const subscribeToAgentRoom = useCallback((streamId?: string | null, activeBudgetId?: string, userId?: string) => {
    const socket = socketRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN || !activeBudgetId || !userId || !streamId) {
      return;
    }

    const roomId = getAgentRoomId(activeBudgetId, userId, streamId);
    if (lastSubscribedAgentRoomRef.current === roomId) {
      return;
    }

    socket.send(JSON.stringify(buildAgentRoomSubscription(activeBudgetId, userId, streamId)));
    lastSubscribedAgentRoomRef.current = roomId;
  }, []);

  useEffect(() => {
    subscribeToAgentRoom(currentAgentStreamId, budgetId, currentUser?.id);
  }, [currentAgentStreamId, budgetId, currentUser?.id, subscribeToAgentRoom]);

  useEffect(() => {
    if (!accessToken || !budgetId) {
      socketRef.current?.close();
      socketRef.current = null;
      if (reconnectRef.current) clearTimeout(reconnectRef.current);
      lastSubscribedAgentRoomRef.current = null;
      return;
    }

    let shouldReconnect = true;

    const scheduleReconnect = () => {
      reconnectRef.current = setTimeout(() => void connect(), RECONNECT_DELAY_MS);
    };

    const connect = async () => {
      let token = accessToken;
      if (isTokenExpiringSoon(token)) {
        try {
          token = (await dispatch(refreshAccessToken()).unwrap()).accessToken;
        } catch {
          // A dead session clears the token, which ends this effect. Anything
          // else is a server that's away, so keep trying.
          if (shouldReconnect) scheduleReconnect();
          return;
        }
      }
      if (!shouldReconnect) return;

      const socket = new WebSocket(getWebSocketUrl(token, budgetId));
      socketRef.current = socket;
      socket.onopen = () => {
        // Updates may have been missed while the socket was down.
        dispatch(jobsMayHaveChanged());
        lastSubscribedAgentRoomRef.current = null;
        subscribeToAgentRoom(currentAgentStreamIdRef.current, currentBudgetIdRef.current, currentUserIdRef.current);
      };
      socket.onmessage = (event) => {
        try {
          const message = JSON.parse(event.data) as WebSocketMessage;
          if (message.budgetId !== budgetId) {
            return;
          }

          if (
            message.eventName === 'transaction.created' ||
            message.eventName === 'transaction::created' ||
            message.eventName === 'pennywise::transaction::created'
          ) {
            dispatch(fetchAllTransactions());
          }

          if (message.eventName === JOB_UPDATE_EVENT) {
            dispatch(jobsMayHaveChanged());
          }

          if (
            message.eventName.startsWith('pennywise::agent') &&
            messageMatchesAgentRoom(message, budgetId, currentUserIdRef.current, currentAgentStreamIdRef.current)
          ) {
            const action = agentAction(message);
            if (action) dispatch(action);
          }
        } catch {
          // Ignore malformed messages.
        }
      };
      socket.onclose = () => {
        if (!shouldReconnect) return;
        scheduleReconnect();
      };
    };

    void connect();

    return () => {
      shouldReconnect = false;
      if (reconnectRef.current) clearTimeout(reconnectRef.current);
      socketRef.current?.close();
      socketRef.current = null;
      lastSubscribedAgentRoomRef.current = null;
    };
  }, [accessToken, budgetId, dispatch, subscribeToAgentRoom]);

  return null;
}
