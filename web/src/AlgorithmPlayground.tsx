import { useEffect, useRef, useState } from 'react'
import { RotateCcw, Send } from 'lucide-react'
import './algorithm.css'

type Model = {
  last: number
  tokens: number
  level: number
  window: number
  current: number
  previous: number
  log: number[]
}
type View = {
  fill: number
  used: number
  accepted: number
  rejected: number
  last: string
  points: number[]
}
const fresh = (capacity: number): Model => ({
  last: Date.now(),
  tokens: capacity,
  level: 0,
  window: Math.floor(Date.now() / 1000),
  current: 0,
  previous: 0,
  log: [],
})

export default function AlgorithmPlayground({
  algorithm,
  capacity,
  rate,
  windowSec,
}: {
  algorithm: string
  capacity: number
  rate: number
  windowSec: number
}) {
  const model = useRef<Model>(fresh(capacity))
  const [view, setView] = useState<View>({
    fill: capacity,
    used: 0,
    accepted: 0,
    rejected: 0,
    last: 'Ready',
    points: [],
  })
  const [tick, setTick] = useState(0)
  useEffect(() => {
    model.current = fresh(capacity)
    setView({ fill: capacity, used: 0, accepted: 0, rejected: 0, last: 'Ready', points: [] })
  }, [algorithm, capacity, rate, windowSec])
  useEffect(() => {
    const id = setInterval(() => setTick((v) => v + 1), 100)
    return () => clearInterval(id)
  }, [])
  function state(now: number) {
    const m = model.current,
      windowMs = windowSec * 1000,
      idx = Math.floor(now / windowMs)
    if (idx !== m.window) {
      m.previous = idx === m.window + 1 ? m.current : 0
      m.current = 0
      m.window = idx
    }
    m.log = m.log.filter((t) => t > now - windowMs)
    const delta = Math.max(0, (now - m.last) / 1000)
    m.tokens = Math.min(capacity, m.tokens + delta * rate)
    m.level = Math.max(0, m.level - delta * rate)
    m.last = now
    const fraction = (now % windowMs) / windowMs
    const used =
      algorithm === 'fixed'
        ? m.current
        : algorithm === 'sliding-log'
          ? m.log.length
          : algorithm === 'sliding-counter'
            ? m.current + m.previous * (1 - fraction)
            : algorithm === 'token-bucket'
              ? capacity - m.tokens
              : m.level
    return { m, used }
  }
  function request() {
    const now = Date.now(),
      { m, used } = state(now)
    let allowed = false
    if (algorithm === 'fixed' || algorithm === 'sliding-counter') {
      allowed = used + 1 <= capacity
      if (allowed) m.current++
    } else if (algorithm === 'sliding-log') {
      allowed = m.log.length < capacity
      if (allowed) m.log.push(now)
    } else if (algorithm === 'token-bucket') {
      allowed = m.tokens >= 1
      if (allowed) m.tokens--
    } else {
      allowed = m.level + 1 <= capacity
      if (allowed) m.level++
    }
    const next = state(now).used
    setView((v) => ({
      fill: Math.max(0, capacity - next),
      used: next,
      accepted: v.accepted + (allowed ? 1 : 0),
      rejected: v.rejected + (allowed ? 0 : 1),
      last: allowed ? 'Accepted' : 'Rate limited',
      points: [...v.points, now].slice(-60),
    }))
  }
  const now = Date.now(),
    m = model.current,
    windowMs = windowSec * 1000,
    idx = Math.floor(now / windowMs),
    delta = Math.max(0, (now - m.last) / 1000)
  const used =
    algorithm === 'fixed'
      ? idx === m.window
        ? m.current
        : 0
      : algorithm === 'sliding-log'
        ? m.log.filter((t) => t > now - windowMs).length
        : algorithm === 'sliding-counter'
          ? idx === m.window
            ? m.current + m.previous * (1 - (now % windowMs) / windowMs)
            : idx === m.window + 1
              ? m.current * (1 - (now % windowMs) / windowMs)
              : 0
          : algorithm === 'token-bucket'
            ? capacity - Math.min(capacity, m.tokens + delta * rate)
            : Math.max(0, m.level - delta * rate)
  const fill = Math.max(0, Math.min(1, (capacity - used) / capacity))
  const labels: Record<string, [string, string]> = {
    'token-bucket': [
      'Available tokens',
      'Tokens replenish continuously. Each accepted request spends one.',
    ],
    fixed: ['Current window count', 'The counter resets at a fixed window boundary.'],
    'sliding-log': ['Requests in window', 'Exact timestamps leave the window as time advances.'],
    'sliding-counter': [
      'Weighted request count',
      'The previous window contributes a fading fraction.',
    ],
    'leaky-bucket': [
      'Queue occupancy',
      'Accepted requests enter a bounded queue that drains steadily.',
    ],
  }
  const [label, description] = labels[algorithm] ?? labels['token-bucket']
  return (
    <section className="panel algorithmPanel">
      <div className="panelhead">
        <div>
          <div className="kicker">EDUCATIONAL SIMULATION</div>
          <h2>Algorithm playground</h2>
        </div>
        <span className="pill">{algorithm.replaceAll('-', ' ').toUpperCase()}</span>
      </div>
      <p className="algoDesc">
        {description} This model runs in your browser and does not change backend quotas.
      </p>
      <div className="algoLayout">
        <div className="algoVisual">
          <div className="algoVisualHead">
            <span>{label}</span>
            <strong>
              {algorithm === 'token-bucket' ? Math.floor(capacity - used) : used.toFixed(1)} /{' '}
              {capacity}
            </strong>
          </div>
          <div className="algoTrack">
            <div
              style={{ width: `${algorithm === 'token-bucket' ? fill * 100 : (1 - fill) * 100}%` }}
            />
          </div>
          <div className="algoSlots">
            {Array.from({ length: Math.min(capacity, 24) }, (_, i) => (
              <span
                key={i}
                className={
                  i < Math.round(algorithm === 'token-bucket' ? capacity - used : used)
                    ? 'filled'
                    : ''
                }
              />
            ))}
          </div>
          <div className="algoTimeline">
            {view.points.map((point, i) => (
              <span
                key={i}
                style={{
                  left: `${Math.max(0, 100 - ((now - point) / Math.max(1, windowSec * 1000)) * 100)}%`,
                }}
              />
            ))}
          </div>
          <small>RECENT REQUESTS · LAST {windowSec}S</small>
        </div>
        <div className="algoRight">
          <div className="algoNumbers">
            <div>
              <strong>{view.accepted}</strong>
              <span>ACCEPTED</span>
            </div>
            <div>
              <strong>{view.rejected}</strong>
              <span>REJECTED</span>
            </div>
          </div>
          <div className={'algoLast ' + (view.last === 'Rate limited' ? 'rejected' : '')}>
            {view.last}
          </div>
          <div className="algoButtons">
            <button onClick={request}>
              <Send size={15} /> Send request
            </button>
            <button
              aria-label="Reset playground"
              onClick={() => {
                model.current = fresh(capacity)
                setView({
                  fill: capacity,
                  used: 0,
                  accepted: 0,
                  rejected: 0,
                  last: 'Ready',
                  points: [],
                })
              }}
            >
              <RotateCcw size={16} />
            </button>
          </div>
        </div>
      </div>
      <span hidden>{tick}</span>
    </section>
  )
}
