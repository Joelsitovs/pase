import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';
import exec from 'k6/execution';

const BASE = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const ORGANIZER_EMAIL = __ENV.ORGANIZER_EMAIL || 'organizador@pase.example.test';
const ORGANIZER_PASSWORD = __ENV.ORGANIZER_PASSWORD || 'demo-1234';
const AVALANCHE_TICKETS = Number(__ENV.AVALANCHE_TICKETS || 64);
const DOUBLE_VUS = Number(__ENV.DOUBLE_VUS || 8);

const validationLatency = new Trend('pase_validation_latency_ms', true);
const avalancheGranted = new Counter('pase_avalanche_granted');
const doubleGranted = new Counter('pase_double_granted');
const doubleEntries = new Counter('double_entries');

export const options = {
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(50)', 'p(95)', 'p(99)'],
  scenarios: {
    double_access: {
      executor: 'shared-iterations',
      vus: DOUBLE_VUS,
      iterations: DOUBLE_VUS,
      maxDuration: '20s',
      exec: 'doubleAccess',
      startTime: '0s',
    },
    avalanche: {
      executor: 'per-vu-iterations',
      vus: 16,
      iterations: 4,
      maxDuration: '45s',
      exec: 'avalanche',
      startTime: '6s',
    },
  },
  thresholds: {
    pase_validation_latency_ms: ['p(50)<250', 'p(95)<750', 'p(99)<1500'],
    pase_double_granted: ['count==1'],
    double_entries: ['count==0'],
    checks: ['rate>0.99'],
  },
};

function jsonHeaders(cookie) {
  return {
    headers: {
      'Content-Type': 'application/json',
      Cookie: `__session=${cookie}`,
    },
  };
}

function login() {
  const res = http.post(
    `${BASE}/api/v1/auth/login`,
    JSON.stringify({ email: ORGANIZER_EMAIL, password: ORGANIZER_PASSWORD }),
    { headers: { 'Content-Type': 'application/json' } },
  );
  check(res, { 'login 200': (r) => r.status === 200 });
  const cookie = res.cookies['__session'] && res.cookies['__session'][0] && res.cookies['__session'][0].value;
  if (!cookie) {
    throw new Error('missing __session cookie after login');
  }
  return cookie;
}

export function setup() {
  const cookie = login();
  const auth = jsonHeaders(cookie);

  const reset = http.post(`${BASE}/api/v1/demo/reset`, '{}', auth);
  check(reset, { 'demo reset': (r) => r.status === 200 });

  const events = http.get(`${BASE}/api/v1/events`, auth).json();
  const event = events.find((item) => item.slug === 'noche-sonora-madrid-2026') || events.find((item) => item.status === 'live');
  if (!event) {
    throw new Error('live event not found');
  }

  const zones = http.get(`${BASE}/api/v1/events/${event.id}/zones`, auth).json();
  const gates = http.get(`${BASE}/api/v1/events/${event.id}/gates`, auth).json();
  const pista = zones.find((zone) => zone.code === 'PISTA') || zones[0];
  const gateByZone = {};
  for (const gate of gates) {
    if (gate.status === 'active' && !gateByZone[gate.zoneId]) {
      gateByZone[gate.zoneId] = gate;
    }
  }

  for (let i = 0; i < AVALANCHE_TICKETS; i += 1) {
    const issued = http.post(
      `${BASE}/api/v1/events/${event.id}/tickets`,
      JSON.stringify({
        zoneId: pista.id,
        holderName: `Carga ${String(i + 1).padStart(2, '0')}`,
        holderEmail: `carga${String(i + 1).padStart(2, '0')}@correo.example.test`,
      }),
      auth,
    );
    check(issued, { 'ticket issued': (r) => r.status === 201 });
  }

  const tickets = http.get(`${BASE}/api/v1/events/${event.id}/tickets`, auth).json();
  const valid = tickets.filter((ticket) => ticket.status === 'valid' && gateByZone[ticket.zoneId]);
  if (valid.length < AVALANCHE_TICKETS + 1) {
    throw new Error(`not enough valid tickets: ${valid.length}`);
  }

  const doubleTicket = valid[0];
  const avalancheTickets = valid.slice(1, 1 + AVALANCHE_TICKETS).map((ticket) => ({
    id: ticket.id,
    gateId: gateByZone[ticket.zoneId].id,
  }));

  return {
    cookie,
    eventId: event.id,
    doubleTicketId: doubleTicket.id,
    doubleGateId: gateByZone[doubleTicket.zoneId].id,
    avalancheTickets,
    doubleBurstAt: Date.now() + 3000,
  };
}

function livePayload(cookie, ticketId) {
  const res = http.get(`${BASE}/api/v1/tickets/${ticketId}/qr-token`, jsonHeaders(cookie));
  check(res, { 'qr token 200': (r) => r.status === 200 });
  return res.json('payload');
}

function validate(cookie, gateId, payload) {
  const started = Date.now();
  const res = http.post(
    `${BASE}/api/v1/gates/${gateId}/validate`,
    JSON.stringify({ payload, action: 'entry' }),
    jsonHeaders(cookie),
  );
  validationLatency.add(Date.now() - started);
  return res;
}

export function avalanche(data) {
  const index = exec.scenario.iterationInTest;
  const ticket = data.avalancheTickets[index];
  if (!ticket) {
    return;
  }
  const payload = livePayload(data.cookie, ticket.id);
  const res = validate(data.cookie, ticket.gateId, payload);
  const result = res.json('result');
  check(res, {
    'avalanche http 200': (r) => r.status === 200,
    'avalanche granted distinct ticket': () => result === 'granted',
  });
  if (result === 'granted') {
    avalancheGranted.add(1);
  }
}

export function doubleAccess(data) {
  const payload = livePayload(data.cookie, data.doubleTicketId);
  const remain = data.doubleBurstAt - Date.now();
  if (remain > 25) {
    sleep((remain - 15) / 1000);
  }
  while (Date.now() < data.doubleBurstAt) {
    // Align every VU on the same millisecond before posting the live QR.
  }

  const res = validate(data.cookie, data.doubleGateId, payload);
  const result = res.json('result');
  check(res, {
    'double access http 200': (r) => r.status === 200,
    'double access granted or already used': () => result === 'granted' || result === 'rejected_already_used',
  });
  if (result === 'granted') {
    doubleGranted.add(1);
  }
}

export function handleSummary(data) {
  const granted = (data.metrics.pase_double_granted && data.metrics.pase_double_granted.values.count) || 0;
  const extras = Math.max(0, granted - 1);
  const latency = data.metrics.pase_validation_latency_ms ? data.metrics.pase_validation_latency_ms.values : {};
  const httpReqs = data.metrics.http_reqs ? data.metrics.http_reqs.values : {};
  const lines = [
    'Pase k6 · tornos y doble acceso',
    `http_reqs=${httpReqs.count ?? 'n/a'}`,
    `http_req_failed=${data.metrics.http_req_failed ? data.metrics.http_req_failed.values.rate : 'n/a'}`,
    `p50_ms=${latency['p(50)'] ?? latency.med ?? 'n/a'}`,
    `p95_ms=${latency['p(95)'] ?? 'n/a'}`,
    `p99_ms=${latency['p(99)'] ?? 'n/a'}`,
    `avg_ms=${latency.avg ?? 'n/a'}`,
    `double_granted=${granted}`,
    `double_entries=${extras}`,
    `avalanche_granted=${(data.metrics.pase_avalanche_granted && data.metrics.pase_avalanche_granted.values.count) || 0}`,
  ];
  if (granted !== 1 || extras !== 0) {
    lines.push('ERROR: el ataque de doble acceso no respetó 1 granted / 0 double_entries');
  }
  return {
    stdout: `${lines.join('\n')}\n`,
  };
}
