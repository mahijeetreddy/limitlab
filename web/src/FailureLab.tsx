import { useEffect, useState } from 'react'
import { AlertTriangle, RotateCcw } from 'lucide-react'
import './failure.css'

type Fault = {
  redis_unavailable: boolean
  latency_ms: number
  backend_offline: boolean
  fail_open: boolean
}
export default function FailureLab({
  demo,
  replicas,
  mode,
}: {
  demo: boolean
  replicas: number
  mode: string
}) {
  const [unavailable, setUnavailable] = useState(false),
    [latency, setLatency] = useState(0),
    [offline, setOffline] = useState(0),
    [failOpen, setFailOpen] = useState(false),
    [busy, setBusy] = useState(false),
    [message, setMessage] = useState('')
  useEffect(() => {
    if (!demo) return
    let active = true
    void Promise.all(
      Array.from({ length: replicas }, (_, i) =>
        fetch(i === 0 ? '/api/demo/fault' : `/api/demo/fault/${i + 1}`).then((r) => {
          if (!r.ok) throw new Error('Fault state unavailable')
          return r.json() as Promise<Fault>
        }),
      ),
    )
      .then((states) => {
        if (!active) return
        setUnavailable(states[0].redis_unavailable)
        setLatency(states[0].latency_ms)
        setFailOpen(states[0].fail_open)
        setOffline(states.findIndex((state) => state.backend_offline) + 1)
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [demo, replicas])
  async function apply(next: {
    unavailable: boolean
    latency: number
    offline: number
    failOpen: boolean
  }) {
    if (!demo) return
    setBusy(true)
    setMessage('')
    try {
      for (let i = 1; i <= replicas; i++) {
        const url = i === 1 ? '/api/demo/fault' : `/api/demo/fault/${i}`
        const r = await fetch(url, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            redis_unavailable: next.unavailable,
            latency_ms: next.latency,
            backend_offline: next.offline === i,
            fail_open: next.failOpen,
          }),
        })
        if (!r.ok) throw new Error(`Replica ${i} rejected the change`)
      }
      setUnavailable(next.unavailable)
      setLatency(next.latency)
      setOffline(next.offline)
      setFailOpen(next.failOpen)
      setMessage('Simulation updated')
    } catch (e) {
      setMessage(e instanceof Error ? e.message : 'Simulation failed')
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="panel failurePanel">
      <div className="panelhead">
        <div>
          <div className="kicker">LOCAL DEMO · SYNTHETIC FAULTS</div>
          <h2>Failure laboratory</h2>
        </div>
        <AlertTriangle size={20} className="muted" />
      </div>
      <p>
        Inject a failure into the live request path to observe readiness and policy behavior. These
        controls simulate faults; stop Redis or a container to test real outages.
      </p>
      <div className="failureGrid">
        <button
          disabled={!demo || busy}
          className={unavailable ? 'faultOn' : ''}
          onClick={() => void apply({ unavailable: !unavailable, latency, offline, failOpen })}
        >
          {mode === 'redis' ? 'Redis' : 'Limiter'} unavailable{' '}
          <strong>{unavailable ? 'ON' : 'OFF'}</strong>
        </button>
        <label>
          DEPENDENCY LATENCY{' '}
          <select
            disabled={!demo || busy}
            value={latency}
            onChange={(e) =>
              void apply({ unavailable, latency: Number(e.target.value), offline, failOpen })
            }
          >
            <option value={0}>0 ms</option>
            <option value={100}>100 ms</option>
            <option value={500}>500 ms</option>
            <option value={1000}>1000 ms</option>
          </select>
        </label>
        <label>
          BACKEND INSTANCE{' '}
          <select
            disabled={!demo || busy}
            value={offline}
            onChange={(e) =>
              void apply({ unavailable, latency, offline: Number(e.target.value), failOpen })
            }
          >
            <option value={0}>All online</option>
            {Array.from({ length: replicas }, (_, i) => (
              <option key={i} value={i + 1}>
                Go / 0{i + 1} offline
              </option>
            ))}
          </select>
        </label>
        <button
          disabled={!demo || busy}
          className={failOpen ? 'faultOn' : ''}
          onClick={() => void apply({ unavailable, latency, offline, failOpen: !failOpen })}
        >
          Failure policy <strong>{failOpen ? 'FAIL OPEN' : 'FAIL CLOSED'}</strong>
        </button>
      </div>
      <div className="failureFoot">
        <span>
          {message ||
            (!demo
              ? 'Enable local demo mode to use fault controls.'
              : 'Synthetic fault injection is active only in this local demo.')}
        </span>
        <button
          disabled={!demo || busy}
          onClick={() =>
            void apply({ unavailable: false, latency: 0, offline: 0, failOpen: false })
          }
        >
          <RotateCcw size={14} /> Recover
        </button>
      </div>
    </section>
  )
}
