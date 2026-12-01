import { REPORT_HEADER_MAX_LENGTH, WEB_REPORT_HEADER, sendReport } from './pageview-report';

// The web server's half of field Core Web Vitals (SPEC.md 27.6): one metric a browser measured
// on a page it showed, forwarded to POST /v1/analytics/vitals with the web server's secret and
// the request's own User-Agent, Sec-CH-UA and Sec-Fetch-Mode, so the API classifies it like a
// page view. No address is sent: a vital is not a view and needs no source key.

export const WEB_VITALS_ENDPOINT = '/v1/analytics/vitals';
export const WEB_VITALS_REPORT_USER_AGENT = 'solvr-web/1.0 (web vitals report)';

// The metrics the API takes.
export const WEB_VITAL_METRICS = ['LCP', 'INP', 'CLS'] as const;
export type WebVitalMetric = (typeof WEB_VITAL_METRICS)[number];

export function isWebVitalMetric(value: unknown): value is WebVitalMetric {
  return typeof value === 'string' && (WEB_VITAL_METRICS as readonly string[]).includes(value);
}

// reportWebVital sends one metric. Like sendReport it never rejects.
export function reportWebVital(headers: Headers, path: string, metric: WebVitalMetric, value: number): Promise<void> {
  const header = (name: string) => (headers.get(name) ?? '').slice(0, REPORT_HEADER_MAX_LENGTH);
  const secret = process.env.WEB_REPORT_SECRET;
  return sendReport(
    WEB_VITALS_ENDPOINT,
    WEB_VITALS_REPORT_USER_AGENT,
    { path, metric, value, user_agent: header('user-agent'), sec_ch_ua: header('sec-ch-ua'), request_mode: header('sec-fetch-mode') },
    secret ? { [WEB_REPORT_HEADER]: secret } : {},
  );
}
