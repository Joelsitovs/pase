export interface QrRotationState {
  remainingMs: number;
  remainingSeconds: number;
  progress: number;
  expired: boolean;
}

export function rotationState(
  validUntil: string,
  stepSeconds: number,
  nowMs: number,
  serverOffsetMs = 0,
): QrRotationState {
  const stepMs = Math.max(stepSeconds, 1) * 1000;
  const until = Date.parse(validUntil);
  const remainingMs = Number.isFinite(until) ? Math.max(0, until - (nowMs + serverOffsetMs)) : 0;
  return {
    remainingMs,
    remainingSeconds: Math.ceil(remainingMs / 1000),
    progress: Math.min(1, Math.max(0, remainingMs / stepMs)),
    expired: remainingMs <= 0,
  };
}

export function serverOffsetMs(serverTime: string, clientNowMs: number): number {
  const server = Date.parse(serverTime);
  if (!Number.isFinite(server)) {
    return 0;
  }
  return server - clientNowMs;
}

export function ringDashoffset(progress: number, circumference: number): number {
  const clamped = Math.min(1, Math.max(0, progress));
  return circumference * (1 - clamped);
}
