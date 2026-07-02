import { useEffect, useRef, useCallback } from 'react';
import type { WSServerMessage } from '../types/events';
import { useLoopStore } from '../stores/loopStore';
import { useEventStore } from '../stores/eventStore';
import { useDiscoveredStore } from '../stores/discoveredStore';
import { api } from './rest';

const RECONNECT_DELAYS = [1000, 2000, 4000, 8000, 16000];

// Singleton socket reference shared across all hook instances.
let globalSocket: WebSocket | null = null;
let globalReconnectAttempt = 0;
let globalReconnectTimer: ReturnType<typeof setTimeout> | undefined;
let globalUnmounted = false;
let globalUrl = '';
const activeSubscriptions = new Set<string>();

function connectGlobal(url: string) {
  if (globalUnmounted) return;
  if (globalSocket?.readyState === WebSocket.OPEN) return;
  if (globalSocket?.readyState === WebSocket.CONNECTING) return;

  globalUrl = url;

  let ws: WebSocket;
  try {
    ws = new WebSocket(url);
  } catch {
    return;
  }
  globalSocket = ws;

  ws.onopen = () => {
    globalReconnectAttempt = 0;
    useLoopStore.getState().setWsConnected(true);
    // Re-subscribe to all active subscriptions after reconnect.
    for (const loopId of activeSubscriptions) {
      ws.send(JSON.stringify({ type: 'subscribe', loopId }));
    }
  };

  // Batch events with rAF to avoid render thrashing under high message volume.
  let pendingEvents: import('../types/events').YaraEvent[] = [];
  let rafScheduled = false;

  function flushEvents() {
    rafScheduled = false;
    if (pendingEvents.length === 0) return;
    const batch = pendingEvents;
    pendingEvents = [];
    const { applyEvent } = useLoopStore.getState();
    const { pushEvent } = useEventStore.getState();
    for (const evt of batch) {
      applyEvent(evt);
      pushEvent(evt);
    }
  }

  ws.onmessage = (msg) => {
    try {
      const data: WSServerMessage = JSON.parse(msg.data);

      switch (data.type) {
        case 'snapshot':
          useLoopStore.getState().setSnapshot(data.loops, data.serverUptime);
          break;
        case 'event':
          pendingEvents.push(data.event);
          if (!rafScheduled) {
            rafScheduled = true;
            requestAnimationFrame(flushEvents);
          }
          break;
        case 'discovered':
          useDiscoveredStore.getState().setDiscovered(data.discovered);
          break;
        case 'events.gap':
          // Server dropped events for this loop under back-pressure — refetch
          // via the same REST backfill LoopDetailPage uses on mount.
          api
            .getLoopEvents(data.loopId)
            .then((historical) => {
              const { pushEvent } = useEventStore.getState();
              for (const evt of historical) {
                pushEvent(evt); // deduplicates by event ID
              }
            })
            .catch(() => {
              /* ignore — next gap or reconnect will retry */
            });
          break;
      }
    } catch {
      // Ignore malformed messages.
    }
  };

  ws.onclose = () => {
    globalSocket = null;
    useLoopStore.getState().setWsConnected(false);
    if (globalUnmounted) return;
    const idx = Math.min(globalReconnectAttempt, RECONNECT_DELAYS.length - 1);
    const delay = RECONNECT_DELAYS[idx];
    globalReconnectAttempt++;
    globalReconnectTimer = setTimeout(() => connectGlobal(globalUrl), delay);
  };

  ws.onerror = () => {
    // onclose fires after this.
  };
}

/**
 * Initializes the global WebSocket connection. Should be called once at the App level.
 * Returns subscribe/unsubscribe for room-based filtering.
 */
export function useWebSocket(url: string) {
  const initialized = useRef(false);

  useEffect(() => {
    if (initialized.current) return;
    initialized.current = true;
    globalUnmounted = false;
    connectGlobal(url);

    return () => {
      globalUnmounted = true;
      clearTimeout(globalReconnectTimer);
      globalSocket?.close();
      globalSocket = null;
    };
  }, [url]);

  const subscribe = useCallback((loopId: string) => {
    if (globalSocket?.readyState === WebSocket.OPEN) {
      globalSocket.send(JSON.stringify({ type: 'subscribe', loopId }));
    }
  }, []);

  const unsubscribe = useCallback((loopId: string) => {
    if (globalSocket?.readyState === WebSocket.OPEN) {
      globalSocket.send(JSON.stringify({ type: 'unsubscribe', loopId }));
    }
  }, []);

  return { subscribe, unsubscribe };
}

/**
 * Hook for detail pages to subscribe to a specific loop's events.
 * Uses the global WebSocket connection.
 */
export function useLoopSubscription(loopId: string | undefined) {
  useEffect(() => {
    if (!loopId) return;
    activeSubscriptions.add(loopId);
    // Small delay to ensure WebSocket is connected.
    const timer = setTimeout(() => {
      if (globalSocket?.readyState === WebSocket.OPEN) {
        globalSocket.send(JSON.stringify({ type: 'subscribe', loopId }));
      }
    }, 100);

    return () => {
      clearTimeout(timer);
      activeSubscriptions.delete(loopId);
      if (globalSocket?.readyState === WebSocket.OPEN) {
        globalSocket.send(JSON.stringify({ type: 'unsubscribe', loopId }));
      }
    };
  }, [loopId]);
}
