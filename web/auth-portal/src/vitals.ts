import { onCLS, onFCP, onINP, onLCP, onTTFB } from 'web-vitals'

// Report browser Web Vitals to IAM so slow routes show up next to API metrics.
function report(metric: { name: string; value: number }) {
  try {
    const body = JSON.stringify({
      name: metric.name,
      value: metric.name === 'CLS' ? metric.value : metric.value / 1000,
      route: window.location.pathname + window.location.hash,
    })
    if (navigator.sendBeacon) {
      navigator.sendBeacon('/api/v1/public/vitals', new Blob([body], { type: 'application/json' }))
    } else {
      void fetch('/api/v1/public/vitals', { method: 'POST', body, headers: { 'Content-Type': 'application/json' }, keepalive: true })
    }
  } catch {
    /* best effort */
  }
}

export function startWebVitals() {
  onLCP(report)
  onINP(report)
  onCLS(report)
  onTTFB(report)
  onFCP(report)
}
