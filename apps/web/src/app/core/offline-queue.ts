import { AccessAction } from './models';

export interface QueuedScan {
  clientScanId: string;
  gateId: string;
  qrPayload: string;
  action: AccessAction;
  scannedAt: string;
}

const DB_NAME = 'pase-offline';
const STORE = 'scans';
const DB_VERSION = 1;

export class OfflineQueueStore {
  private memory: QueuedScan[] = [];
  private useMemory = typeof indexedDB === 'undefined';

  async enqueue(scan: QueuedScan): Promise<void> {
    if (this.useMemory) {
      this.memory = [...this.memory.filter((item) => item.clientScanId !== scan.clientScanId), scan];
      return;
    }
    const db = await this.open();
    await requestAsPromise(db.transaction(STORE, 'readwrite').objectStore(STORE).put(scan));
    db.close();
  }

  async list(): Promise<QueuedScan[]> {
    if (this.useMemory) {
      return [...this.memory].sort((a, b) => a.scannedAt.localeCompare(b.scannedAt));
    }
    const db = await this.open();
    const rows = await requestAsPromise<QueuedScan[]>(db.transaction(STORE, 'readonly').objectStore(STORE).getAll());
    db.close();
    return rows.sort((a, b) => a.scannedAt.localeCompare(b.scannedAt));
  }

  async listByGate(gateId: string): Promise<QueuedScan[]> {
    return (await this.list()).filter((item) => item.gateId === gateId);
  }

  async remove(ids: string[]): Promise<void> {
    if (ids.length === 0) {
      return;
    }
    if (this.useMemory) {
      const drop = new Set(ids);
      this.memory = this.memory.filter((item) => !drop.has(item.clientScanId));
      return;
    }
    const db = await this.open();
    const tx = db.transaction(STORE, 'readwrite');
    const store = tx.objectStore(STORE);
    for (const id of ids) {
      store.delete(id);
    }
    await transactionDone(tx);
    db.close();
  }

  async count(): Promise<number> {
    return (await this.list()).length;
  }

  async clear(): Promise<void> {
    if (this.useMemory) {
      this.memory = [];
      return;
    }
    const db = await this.open();
    await requestAsPromise(db.transaction(STORE, 'readwrite').objectStore(STORE).clear());
    db.close();
  }

  private open(): Promise<IDBDatabase> {
    return new Promise((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, DB_VERSION);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(STORE)) {
          db.createObjectStore(STORE, { keyPath: 'clientScanId' });
        }
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error ?? new Error('No se pudo abrir la cola local'));
    });
  }
}

function requestAsPromise<T>(req: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Error de IndexedDB'));
  });
}

function transactionDone(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('Error de IndexedDB'));
    tx.onabort = () => reject(tx.error ?? new Error('IndexedDB abortada'));
  });
}

export function newClientScanId(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID();
  }
  return `scan-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}
