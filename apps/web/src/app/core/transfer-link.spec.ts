import { absoluteTransferUrl } from './transfer-link';
import { TRANSFER_STATUS_LABEL } from './models';

describe('transfer helpers', () => {
  it('labels every transfer status in Spanish', () => {
    expect(TRANSFER_STATUS_LABEL.pending).toBe('Pendiente');
    expect(TRANSFER_STATUS_LABEL.accepted).toBe('Aceptada');
    expect(TRANSFER_STATUS_LABEL.cancelled).toBe('Cancelada');
    expect(TRANSFER_STATUS_LABEL.expired).toBe('Caducada');
  });

  it('builds an absolute transfer URL from a relative path', () => {
    expect(absoluteTransferUrl('/transfer/abc')).toContain('/transfer/abc');
  });
});
