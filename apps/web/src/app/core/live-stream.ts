import { LiveStreamEvent } from './models';

export type StreamStatus = 'connecting' | 'live' | 'reconnecting' | 'offline';

export interface LiveStreamHandle {
  close: () => void;
}

export function connectLiveStream(
  eventId: string,
  onEvent: (event: LiveStreamEvent) => void,
  onStatus: (status: StreamStatus) => void,
): LiveStreamHandle {
  let closed = false;
  let source: EventSource | null = null;
  let retryMs = 800;
  let retryTimer: number | null = null;

  const clearRetry = () => {
    if (retryTimer !== null) {
      window.clearTimeout(retryTimer);
      retryTimer = null;
    }
  };

  const open = () => {
    if (closed) {
      return;
    }
    onStatus(source ? 'reconnecting' : 'connecting');
    source = new EventSource(`/api/v1/events/${eventId}/stream`, { withCredentials: true });
    const handle = (type: string) => (ev: MessageEvent<string>) => {
      try {
        const parsed = JSON.parse(ev.data) as LiveStreamEvent;
        onEvent({ ...parsed, type: parsed.type || type });
      } catch {
        // Ignore malformed frames and keep the stream alive.
      }
    };
    source.addEventListener('access_validated', handle('access_validated') as EventListener);
    source.addEventListener('capacity_updated', handle('capacity_updated') as EventListener);
    source.addEventListener('security_alert', handle('security_alert') as EventListener);
    source.addEventListener('alert_created', handle('alert_created') as EventListener);
    source.addEventListener('alert_updated', handle('alert_updated') as EventListener);
    source.addEventListener('alert_resolved', handle('alert_resolved') as EventListener);
    source.addEventListener('gate_status_changed', handle('gate_status_changed') as EventListener);
    source.addEventListener('ticket_revoked', handle('ticket_revoked') as EventListener);
    source.addEventListener('gate_bottleneck', handle('gate_bottleneck') as EventListener);
    source.addEventListener('heartbeat', handle('heartbeat') as EventListener);
    source.onopen = () => {
      retryMs = 800;
      onStatus('live');
    };
    source.onerror = () => {
      source?.close();
      source = null;
      if (closed) {
        return;
      }
      onStatus('reconnecting');
      clearRetry();
      retryTimer = window.setTimeout(() => {
        retryMs = Math.min(retryMs * 1.6, 8000);
        open();
      }, retryMs);
    };
  };

  open();

  return {
    close: () => {
      closed = true;
      clearRetry();
      source?.close();
      source = null;
      onStatus('offline');
    },
  };
}
