import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend } from 'k6/metrics';

const base = (__ENV.BASE_URL || 'https://www.gitdaily.cn').replace(/\/$/, '');
const profile = __ENV.PROFILE || 'browse';
const session = __ENV.SESSION_FILE ? JSON.parse(open(__ENV.SESSION_FILE)) : null;
const dateQuery = __ENV.DAILY_DATE ? `?date=${encodeURIComponent(__ENV.DAILY_DATE)}` : '';
const dailyMs = new Trend('daily_html_ms', true);
const dailyApiMs = new Trend('daily_api_ms', true);
const savedMs = new Trend('saved_html_ms', true);
const favoritesMs = new Trend('favorite_projects_ms', true);
const savedCharacters = new Trend('saved_html_characters');

export const options = {
  vus: Number(__ENV.VUS || 1),
  duration: __ENV.DURATION || '20s',
  maxRedirects: 3,
  thresholds: {
    http_req_failed: [{ threshold: 'rate<0.01', abortOnFail: true, delayAbortEval: '10s' }],
    checks: [{ threshold: 'rate>0.99', abortOnFail: true, delayAbortEval: '10s' }],
    http_req_duration: [{ threshold: 'p(95)<5000', abortOnFail: true, delayAbortEval: '15s' }],
  },
};

function get(path, name, validate) {
  const response = http.get(base + path, {
    headers: {
      'Accept-Encoding': 'gzip',
      'User-Agent': 'GitDaily-k6-read-only',
      ...(session ? { Cookie: `__Host-gitdaily_session=${session.token}` } : {}),
    },
    tags: { name }, timeout: '10s',
  });
  check(response, { [`${name}: HTTP 200 and expected content`]: (r) => {
    try { return r.status === 200 && validate(r); } catch { return false; }
  } });
  if (name === 'saved_html') {
    savedMs.add(response.timings.duration);
    savedCharacters.add(response.body.length);
  }
  if (name === 'favorite_projects') favoritesMs.add(response.timings.duration);
  if (name === 'daily_html') dailyMs.add(response.timings.duration);
  if (name === 'daily_api') dailyApiMs.add(response.timings.duration);
}

function validFavorites(r) {
  const projects = r.json('projects');
  return Array.isArray(projects) && projects.length === session.expectedFavorites &&
    projects.every((p) => session.projectIds.includes(p.id));
}

export default function () {
  if (profile === 'saved') {
    get('/saved', 'saved_html', (r) => r.body.includes('GitDaily'));
  } else if (profile === 'favorites') {
    if (!session) throw new Error('The favorites profile requires SESSION_FILE');
    get('/api/v1/me/favorites/projects', 'favorite_projects', validFavorites);
  } else if (profile === 'browse') {
    get('/daily' + dateQuery, 'daily_html', (r) => r.body.includes('GitDaily') &&
      (!session?.dailyProject || r.body.includes(session.dailyProject)));
    get('/api/v1/daily' + dateQuery, 'daily_api', (r) => Array.isArray(r.json('projects')) &&
      (!__ENV.DAILY_DATE || (r.json('date') === __ENV.DAILY_DATE && r.json('projects').length > 0)));
    get('/saved', 'saved_html', (r) => r.body.includes('GitDaily'));
    if (session) get('/api/v1/me/favorites/projects', 'favorite_projects', validFavorites);
  } else {
    throw new Error('Unknown PROFILE');
  }
  sleep(Number(__ENV.THINK_SECONDS || 1));
}

export function handleSummary(data) {
  const report = { base, profile, dailyDate: __ENV.DAILY_DATE || null, vus: Number(__ENV.VUS || 1), duration: __ENV.DURATION || '20s', metrics: data.metrics };
  const summary = Object.fromEntries(Object.entries(data.metrics)
    .filter(([key]) => ['http_reqs', 'http_req_duration', 'http_req_failed', 'checks', 'data_received', 'saved_html_ms', 'favorite_projects_ms', 'saved_html_characters', 'daily_html_ms', 'daily_api_ms'].includes(key))
    .map(([key, value]) => [key, value.values]));
  return {
    [__ENV.SUMMARY_PATH || 'summary.json']: JSON.stringify(report, null, 2),
    stdout: JSON.stringify(summary, null, 2) + '\n',
  };
}
