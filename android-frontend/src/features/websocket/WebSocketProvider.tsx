import { useCallback, useEffect, useRef } from 'react';
import { config } from '../../config/env';
import { refreshAccessToken, selectAccessToken } from '../auth/store/authSlice';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { jobsMayHaveChanged, jobUpdated } from '../jobs/store/jobSlice';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { parseJWT } from '../../utils/auth';
import { useAppDispatch, useAppSelector } from '../../app/hooks';
import { selectFollowedChats } from '../agent/store/agentSlice';
import {
  agentAction,
  buildAgentRoomSubscription,
  getAgentRoomId,
  isOwnAgentMessage,
  type WebSocketMessage
} from './agentRoom';
import { publishLive } from './live';

const RECONNECT_DELAY_MS = 3000;
const TOKEN_EXPIRY_BUFFER_MS = 30000;
const JOB_UPDATE_EVENT = 'pennywise::jobs::update';
const ALERTS_UPDATE_EVENT = 'pennywise::alerts::update';
const RESYNC_EVENT = 'pennywise::resync';
const AGENT_RUN_ENDED_EVENT = 'pennywise::chat::run-ended';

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
  const followedChats = useAppSelector(selectFollowedChats);
  const currentUser = useAppSelector((state) => state.auth.user);
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const budgetId = selectedBudget?.id;
  const socketRef = useRef<WebSocket | null>(null);
  const reconnectRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const subscribedAgentRoomsRef = useRef(new Set<string>());
  const followedChatsRef = useRef<string[]>([]);
  const currentBudgetIdRef = useRef<string | undefined>(undefined);
  const currentUserIdRef = useRef<string | undefined>(undefined);

  followedChatsRef.current = followedChats;
  currentBudgetIdRef.current = budgetId;
  currentUserIdRef.current = currentUser?.id;

  const subscribeToAgentRooms = useCallback((chats: string[], activeBudgetId?: string, userId?: string) => {
    const socket = socketRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN || !activeBudgetId || !userId) {
      return;
    }

    for (const chat of chats) {
      const roomId = getAgentRoomId(activeBudgetId, userId, chat);
      if (subscribedAgentRoomsRef.current.has(roomId)) continue;
      socket.send(JSON.stringify(buildAgentRoomSubscription(activeBudgetId, userId, chat)));
      subscribedAgentRoomsRef.current.add(roomId);
    }
  }, []);

  useEffect(() => {
    subscribeToAgentRooms(followedChats, budgetId, currentUser?.id);
  }, [followedChats, budgetId, currentUser?.id, subscribeToAgentRooms]);

  useEffect(() => {
    if (!accessToken || !budgetId) {
      socketRef.current?.close();
      socketRef.current = null;
      if (reconnectRef.current) clearTimeout(reconnectRef.current);
      subscribedAgentRoomsRef.current.clear();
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
        subscribedAgentRoomsRef.current.clear();
        subscribeToAgentRooms(followedChatsRef.current, currentBudgetIdRef.current, currentUserIdRef.current);
        publishLive({ type: 'synced' });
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
            const update: unknown = typeof message.data === 'string' ? JSON.parse(message.data) : message.data;
            dispatch(jobUpdated((update ?? {}) as { type?: string }));
          }

          if (message.eventName === RESYNC_EVENT) {
            dispatch(jobsMayHaveChanged());
            publishLive({ type: 'synced' });
          }

          if (message.eventName === AGENT_RUN_ENDED_EVENT && message.data) {
            const { runId } = (typeof message.data === 'string' ? JSON.parse(message.data) : message.data) as { runId: string };
            publishLive({ type: 'runEnded', runId });
          }

          if (message.eventName === ALERTS_UPDATE_EVENT) {
            publishLive({ type: 'alerts' });
          }

          if (
            message.eventName.startsWith('pennywise::agent') &&
            isOwnAgentMessage(message, budgetId, currentUserIdRef.current)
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
      subscribedAgentRoomsRef.current.clear();
    };
  }, [accessToken, budgetId, dispatch, subscribeToAgentRooms]);

  return null;
}
