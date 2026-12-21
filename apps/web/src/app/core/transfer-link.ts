const PREFIX = 'pase.transfer.';

export interface StoredTransferLink {
  transferId: string;
  token: string;
  transferUrl: string;
}

export function storeTransferLink(ticketId: string, link: StoredTransferLink): void {
  sessionStorage.setItem(PREFIX + ticketId, JSON.stringify(link));
}

export function readTransferLink(ticketId: string): StoredTransferLink | null {
  const raw = sessionStorage.getItem(PREFIX + ticketId);
  if (!raw) {
    return null;
  }
  try {
    const parsed = JSON.parse(raw) as StoredTransferLink;
    if (!parsed.transferId || !parsed.token || !parsed.transferUrl) {
      return null;
    }
    return parsed;
  } catch {
    return null;
  }
}

export function clearTransferLink(ticketId: string): void {
  sessionStorage.removeItem(PREFIX + ticketId);
}

export function absoluteTransferUrl(path: string): string {
  if (path.startsWith('http://') || path.startsWith('https://')) {
    return path;
  }
  return `${window.location.origin}${path.startsWith('/') ? path : `/${path}`}`;
}
