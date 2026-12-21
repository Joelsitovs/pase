import { OfflineQueueStore, QueuedScan } from './offline-queue';

function sample(id: string, gateId = 'gate-a'): QueuedScan {
  return {
    clientScanId: id,
    gateId,
    qrPayload: 'PASE1.demo.1.abcdef0123456789',
    action: 'entry',
    scannedAt: `2026-06-20T19:00:0${id.slice(-1)}.000Z`,
  };
}

describe('OfflineQueueStore', () => {
  it('enqueues, lists and counts pending scans', async () => {
    const store = new OfflineQueueStore();
    await store.clear();
    await store.enqueue(sample('scan-1'));
    await store.enqueue(sample('scan-2', 'gate-b'));
    expect(await store.count()).toBe(2);
    expect((await store.listByGate('gate-a')).map((item) => item.clientScanId)).toEqual(['scan-1']);
  });

  it('replaces a scan with the same client id and removes reconciled items', async () => {
    const store = new OfflineQueueStore();
    await store.clear();
    await store.enqueue(sample('scan-1'));
    await store.enqueue({ ...sample('scan-1'), qrPayload: 'PASE1.updated.2.abcdef0123456789' });
    const listed = await store.list();
    expect(listed).toHaveLength(1);
    expect(listed[0]?.qrPayload).toContain('updated');
    await store.remove(['scan-1']);
    expect(await store.count()).toBe(0);
  });
});
