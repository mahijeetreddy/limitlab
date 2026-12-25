import { useEffect, useRef, useState } from 'react'
import {
  Activity,
  ArrowRight,
  Check,
  ChevronDown,
  Database,
  Pause,
  Play,
  RotateCcw,
  Server,
  Shield,
  Square,
  Wifi,
  Zap,
} from 'lucide-react'
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import AlgorithmPlayground from './AlgorithmPlayground'
import FailureLab from './FailureLab'
import { Button } from './components/ui/button'
import { motion } from 'motion/react'

type Event = { time: string; accepted: number; rejected: number; latency: number }
type Stats = { accepted: number; rejected: number; errors: number; instance: string }
const algs = [
  ['token-bucket', 'Token bucket'],
  ['fixed', 'Fixed window'],
  ['sliding-log', 'Sliding log'],
  ['sliding-counter', 'Sliding counter'],
  ['leaky-bucket', 'Leaky bucket'],
] as const
const initial: Event[] = []
function sleep(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
function App() {
  const [rps, setRps] = useState(12),
    [clients, setClients] = useState(3),
    [burst, setBurst] = useState(1),
    [duration, setDuration] = useState(10)
  const [algorithm, setAlgorithm] = useState('token-bucket'),
    [mode, setMode] = useState('memory')
  const [capacity, setCapacity] = useState(10),
    [rate, setRate] = useState(2),
    [windowSec, setWindowSec] = useState(10),
    [demo, setDemo] = useState(false),
    [replicas, setReplicas] = useState(1),
    [activeInstances, setActiveInstances] = useState(1),
    [nodeHealth, setNodeHealth] = useState<boolean[]>([]),
    [distribution, setDistribution] = useState<Record<string, number>>({}),
    [configError, setConfigError] = useState('')
  const [running, setRunning] = useState(false),
    [paused, setPaused] = useState(false),
    [events, setEvents] = useState<Event[]>(initial)
  const [stats, setStats] = useState<Stats>({ accepted: 0, rejected: 0, errors: 0, instance: '-' })
  const [health, setHealth] = useState<'checking' | 'healthy' | 'offline'>('checking')
  const [last, setLast] = useState<'accepted' | 'rejected' | 'error' | null>(null)
  const [remaining, setRemaining] = useState<string>('-')
  const stop = useRef(false),
    pause = useRef(false),
    sequence = useRef(0),
    runId = useRef(0)
  useEffect(() => {
    fetch('/api/config')
      .then((r) => r.json())
      .then((c) => {
        setAlgorithm(c.algorithm)
        setMode(c.backend)
        setCapacity(c.capacity)
        setRate(c.rate)
        setWindowSec(c.window_ms / 1000)
        setDemo(c.demo)
        setReplicas(c.replicas || 1)
        setActiveInstances(c.replicas || 1)
      })
      .catch(() => {})
  }, [])
  async function updateConfig(alg: string, back: string, cap: number, refill: number, win: number) {
    if (!demo) return
    try {
      const r = await fetch('/api/demo/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          algorithm: alg,
          backend: back,
          capacity: cap,
          rate: refill,
          window_ms: win * 1000,
        }),
      })
      const v = await r.json()
      if (!r.ok) {
        setConfigError(v.error ?? 'Configuration failed')
        return
      }
      setAlgorithm(v.algorithm)
      setMode(v.backend)
      setCapacity(v.capacity)
      setRate(v.rate)
      setWindowSec(v.window_ms / 1000)
      setConfigError('')
      for (let i = 2; i <= replicas; i++) {
        const peer = await fetch(`/api/demo/config/${i}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            algorithm: alg,
            backend: back,
            capacity: cap,
            rate: refill,
            window_ms: win * 1000,
          }),
        })
        if (!peer.ok) {
          setConfigError(`Replica ${i} configuration failed`)
          return
        }
      }
    } catch {
      setConfigError('Cannot reach demo backend')
    }
  }
  useEffect(() => {
    if (replicas !== 1) return
    const stream = new EventSource('/api/events')
    stream.addEventListener('stats', (event) => {
      try {
        setStats(JSON.parse((event as MessageEvent).data) as Stats)
      } catch {
        /* The next event will refresh state. */
      }
    })
    return () => stream.close()
  }, [replicas])
  const total = stats.accepted + stats.rejected
  const success = total ? Math.round((stats.accepted / total) * 100) : 0
  useEffect(() => {
    let active = true
    const check = async () => {
      try {
        const count = replicas
        const statsURLs =
          count > 1
            ? Array.from({ length: count }, (_, i) => `/api/stats/${i + 1}`)
            : ['/api/stats']
        const readyURLs =
          count > 1
            ? Array.from({ length: count }, (_, i) => `/api/instances/${i + 1}/ready`)
            : ['/ready']
        const [responses, readiness] = await Promise.all([
          Promise.all(
            statsURLs.map(async (url) => {
              try {
                const r = await fetch(url)
                return r.ok ? ((await r.json()) as Stats) : null
              } catch {
                return null
              }
            }),
          ),
          Promise.all(
            readyURLs.map(async (url) => {
              try {
                return (await fetch(url)).ok
              } catch {
                return false
              }
            }),
          ),
        ])
        if (!active) return
        setNodeHealth(readiness)
        setHealth(readiness.some(Boolean) ? 'healthy' : 'offline')
        setStats({
          accepted: responses.reduce((n, s) => n + (s?.accepted ?? 0), 0),
          rejected: responses.reduce((n, s) => n + (s?.rejected ?? 0), 0),
          errors: responses.reduce((n, s) => n + (s?.errors ?? 0), 0),
          instance:
            count > 1
              ? `${readiness.filter(Boolean).length}/${count} replicas`
              : (responses[0]?.instance ?? '-'),
        })
      } catch {
        if (active) setHealth('offline')
      }
    }
    void check()
    const id = setInterval(check, 1500)
    return () => {
      active = false
      clearInterval(id)
    }
  }, [replicas])
  async function sendOne(client: number, instance: number, id: number) {
    const started = performance.now()
    try {
      const path = instance ? `/api/instances/${instance}/resource` : '/api/resource'
      const response = await fetch(path, { headers: { 'X-Demo-Client': `playground-${client}` } })
      const body = await response.json().catch(() => ({}))
      if (id !== runId.current) return
      const outcome = response.status === 429 ? 'rejected' : response.ok ? 'accepted' : 'error'
      if (body.instance)
        setDistribution((prev) => ({ ...prev, [body.instance]: (prev[body.instance] ?? 0) + 1 }))
      setLast(outcome)
      setRemaining(response.headers.get('X-RateLimit-Remaining') ?? '-')
      setEvents((prev) => {
        const next = [
          ...prev,
          {
            time: new Date().toLocaleTimeString(),
            accepted: outcome === 'accepted' ? 1 : 0,
            rejected: outcome === 'rejected' ? 1 : 0,
            latency: Math.round(performance.now() - started),
          },
        ]
        return next.slice(-80)
      })
      return outcome
    } catch {
      if (id === runId.current) setLast('error')
      return 'error'
    }
  }
  async function run() {
    if (running) return
    const id = ++runId.current
    stop.current = false
    pause.current = false
    setRunning(true)
    setPaused(false)
    let remaining = duration * 1000
    while (remaining > 0 && !stop.current && id === runId.current) {
      if (pause.current) {
        await sleep(100)
        continue
      }
      const started = performance.now()
      await Promise.all(
        Array.from({ length: burst }, () => {
          const n = sequence.current++
          return sendOne(n % clients, replicas > 1 ? (n % activeInstances) + 1 : 0, id)
        }),
      )
      await sleep(Math.max(1, (1000 * burst) / rps - (performance.now() - started)))
      remaining -= performance.now() - started
    }
    if (id === runId.current) {
      setRunning(false)
      setPaused(false)
    }
  }
  function reset() {
    runId.current++
    stop.current = true
    pause.current = false
    setRunning(false)
    setPaused(false)
    setEvents([])
    setLast(null)
    setRemaining('-')
  }
  const chart = events.map((_, i) => ({
    name: String(i + 1),
    accepted: events.slice(Math.max(0, i - 9), i + 1).reduce((n, e) => n + e.accepted, 0),
    rejected: events.slice(Math.max(0, i - 9), i + 1).reduce((n, e) => n + e.rejected, 0),
  }))
  const latencies = events.map((e) => e.latency).sort((a, b) => a - b)
  const pct = (p: number) =>
    latencies.length ? latencies[Math.ceil(p * latencies.length) - 1] + 'ms' : '-'
  return (
    <div className="app">
      <aside className="sidebar">
        <div className="brand">
          <div className="brandmark">
            <Activity size={22} />
          </div>
          <div>
            <strong>
              LIMIT<span>LAB</span>
            </strong>
            <small>TRAFFIC ENGINEERING STUDIO</small>
          </div>
        </div>
        <nav>
          <div className="navlabel">WORKSPACE</div>
          <a className="active" href="#overview">
            <Activity size={18} /> Overview
          </a>
          <a href="#topology">
            <Server size={18} /> System topology
          </a>
          <a href="#playground">
            <Zap size={18} /> Playground
          </a>
          <a href="#analytics">
            <Shield size={18} /> Analytics
          </a>
        </nav>
        <div className="sidebottom">
          <span className={'statusdot ' + health} />
          <div>
            <strong>
              {health === 'healthy'
                ? 'System operational'
                : health === 'offline'
                  ? 'Backend offline'
                  : 'Checking backend'}
            </strong>
            <small>LIVE CONNECTION STATUS</small>
          </div>
        </div>
      </aside>
      <main>
        <header>
          <div className="breadcrumb">
            WORKSPACE <span>/</span> <b>OVERVIEW</b>
          </div>
          <div className="headerRight">
            <span className="live">
              <span className={'statusdot ' + health} />{' '}
              {health === 'healthy' ? 'LIVE SYSTEM' : 'DISCONNECTED'}
            </span>
            <div className="avatar">LL</div>
          </div>
        </header>
        <div className="content" id="overview">
          <div className="eyebrow">
            <span className="line" /> DISTRIBUTED SYSTEMS PLAYGROUND
          </div>
          <div className="hero">
            <div>
              <h1>
                Traffic, under <em>control.</em>
              </h1>
              <p>
                Explore how rate limits behave under real requests. Tune the load, watch the system
                respond, and see where the boundaries hold.
              </p>
            </div>
            <div className="heroBadge">
              <span className="pulse" />
              <div>
                <strong>LIVE ENVIRONMENT</strong>
                <small>Instance {stats.instance}</small>
              </div>
            </div>
          </div>
          <section className="stats" id="analytics">
            <Metric
              label="TOTAL REQUESTS"
              value={total.toLocaleString()}
              note="Protected endpoint"
              accent="blue"
            />
            <Metric
              label="ACCEPTED"
              value={stats.accepted.toLocaleString()}
              note={`${success}% success rate`}
              accent="green"
            />
            <Metric
              label="RATE LIMITED"
              value={stats.rejected.toLocaleString()}
              note="HTTP 429 responses"
              accent="orange"
            />
            <Metric
              label="REMAINING QUOTA"
              value={remaining}
              note="Latest request"
              accent="purple"
            />
          </section>
          <div className="grid">
            <section className="panel topology" id="topology">
              <div className="panelhead">
                <div>
                  <div className="kicker">LIVE ARCHITECTURE</div>
                  <h2>Request flow</h2>
                </div>
                <span className="pill">{mode === 'memory' ? 'LOCAL STATE' : 'SHARED STATE'}</span>
              </div>
              <div className="flow">
                <Node
                  icon={<Wifi size={24} />}
                  label="Clients"
                  sub={`${clients} active`}
                  state="client"
                />
                <FlowLine active={running} />
                <Node
                  icon={<Activity size={24} />}
                  label="Load balancer"
                  sub="Traffic router"
                  state="balancer"
                />
                <FlowLine active={running} />
                <div className="replicas">
                  {Array.from({ length: replicas }, (_, i) => (
                    <Node
                      key={i}
                      icon={<Server size={21} />}
                      label={`Go / 0${i + 1}`}
                      sub={
                        nodeHealth[i]
                          ? `${distribution[`backend${i + 1}`] ?? 0} requests`
                          : 'Offline'
                      }
                      state={nodeHealth[i] ? 'good' : 'bad'}
                    />
                  ))}
                </div>
                <FlowLine active={running} />
                <Node
                  icon={<Database size={24} />}
                  label={mode === 'redis' ? 'Redis' : 'Memory'}
                  sub={mode === 'redis' ? 'Shared quota' : 'Per instance'}
                  state="store"
                />
              </div>
              <div className="flowfoot">
                <div>
                  <span className="legend green" /> Accepted
                </div>
                <div>
                  <span className="legend orange" /> Rate limited
                </div>
                <div>
                  <span className="legend dim" /> Node health and traffic are measured from live
                  endpoints
                </div>
              </div>
            </section>
            <section className="panel controls" id="playground">
              <div className="panelhead">
                <div>
                  <div className="kicker">CONTROL ROOM</div>
                  <h2>Traffic simulator</h2>
                </div>
                <Zap size={20} className="muted" />
              </div>
              <label className="field">
                ALGORITHM
                <div className="select">
                  <select
                    value={algorithm}
                    disabled={!demo}
                    onChange={(e) =>
                      void updateConfig(e.target.value, mode, capacity, rate, windowSec)
                    }
                  >
                    {algs.map(([key, name]) => (
                      <option key={key} value={key}>
                        {name}
                      </option>
                    ))}
                  </select>
                  <ChevronDown size={17} />
                </div>
              </label>
              <div className="notice">
                {configError ||
                  (!demo
                    ? 'Configuration controls require local DEMO_MODE=true. Traffic controls still send real requests.'
                    : 'Configuration changes reset the local limiter state. Redis supports token bucket only.')}
              </div>
              <div className="twocol">
                <NumberField label="REQUESTS / SEC" value={rps} set={setRps} min={1} max={100} />
                <NumberField label="CLIENTS" value={clients} set={setClients} min={1} max={50} />
                <NumberField
                  label="ACTIVE INSTANCES"
                  value={activeInstances}
                  set={setActiveInstances}
                  min={1}
                  max={replicas}
                />
                <NumberField label="BURST SIZE" value={burst} set={setBurst} min={1} max={10} />
                <NumberField
                  label="DURATION (SEC)"
                  value={duration}
                  set={setDuration}
                  min={1}
                  max={120}
                />
                <NumberField
                  label="RATE LIMIT"
                  value={capacity}
                  set={(v) => void updateConfig(algorithm, mode, v, rate, windowSec)}
                  min={1}
                  max={1000}
                />
                <NumberField
                  label="REFILL / SEC"
                  value={rate}
                  set={(v) => void updateConfig(algorithm, mode, capacity, v, windowSec)}
                  min={1}
                  max={1000}
                />
                <NumberField
                  label="WINDOW (SEC)"
                  value={windowSec}
                  set={(v) => void updateConfig(algorithm, mode, capacity, rate, v)}
                  min={1}
                  max={3600}
                />
              </div>
              <label className="field">
                BACKEND MODE
                <div className="segmented">
                  <button
                    className={mode === 'memory' ? 'selected' : ''}
                    disabled={!demo}
                    onClick={() =>
                      void updateConfig(algorithm, 'memory', capacity, rate, windowSec)
                    }
                  >
                    In-memory
                  </button>
                  <button
                    className={mode === 'redis' ? 'selected' : ''}
                    disabled={!demo}
                    onClick={() => void updateConfig(algorithm, 'redis', capacity, rate, windowSec)}
                  >
                    Distributed
                  </button>
                </div>
              </label>
              <div className="actions">
                <Button
                  className="primary"
                  disabled={health !== 'healthy' || running}
                  onClick={() => void run()}
                >
                  <Play size={17} fill="currentColor" /> Start simulation
                </Button>
                <button
                  className="iconbtn"
                  aria-label={paused ? 'Resume' : 'Pause'}
                  disabled={!running}
                  onClick={() => {
                    pause.current = !pause.current
                    setPaused(pause.current)
                  }}
                >
                  {paused ? <Play size={17} /> : <Pause size={17} />}
                </button>
                <button
                  className="iconbtn"
                  aria-label="Stop"
                  disabled={!running}
                  onClick={() => {
                    runId.current++
                    stop.current = true
                    setRunning(false)
                    setPaused(false)
                  }}
                >
                  <Square size={17} />
                </button>
                <button className="iconbtn" aria-label="Reset chart" onClick={reset}>
                  <RotateCcw size={17} />
                </button>
              </div>
            </section>
          </div>
          <FailureLab demo={demo} replicas={replicas} mode={mode} />
          <AlgorithmPlayground
            algorithm={algorithm}
            capacity={capacity}
            rate={rate}
            windowSec={windowSec}
          />
          <div className="grid lower">
            <section className="panel chartpanel">
              <div className="panelhead">
                <div>
                  <div className="kicker">TRAFFIC INTELLIGENCE</div>
                  <h2>Request activity</h2>
                </div>
                <span className="pill">LAST {events.length} REQUESTS</span>
              </div>
              <div className="chart">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={chart}>
                    <defs>
                      <linearGradient id="accepted" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="#59e4be" stopOpacity={0.3} />
                        <stop offset="100%" stopColor="#59e4be" stopOpacity={0} />
                      </linearGradient>
                    </defs>
                    <CartesianGrid stroke="#273047" strokeDasharray="3 5" vertical={false} />
                    <XAxis dataKey="name" hide />
                    <YAxis stroke="#75839b" tickLine={false} axisLine={false} width={28} />
                    <Tooltip
                      contentStyle={{
                        background: '#182238',
                        border: '1px solid #33415a',
                        borderRadius: 12,
                      }}
                    />
                    <Area
                      type="monotone"
                      dataKey="accepted"
                      stroke="#59e4be"
                      fill="url(#accepted)"
                      strokeWidth={2}
                    />
                    <Area
                      type="monotone"
                      dataKey="rejected"
                      stroke="#ff9c6b"
                      fill="transparent"
                      strokeWidth={2}
                    />
                  </AreaChart>
                </ResponsiveContainer>
                {events.length === 0 && (
                  <div className="chartempty">Start a simulation to see live request activity</div>
                )}
              </div>
            </section>
            <section className="panel insight">
              <div className="panelhead">
                <div>
                  <div className="kicker">AT A GLANCE</div>
                  <h2>System signals</h2>
                </div>
                <ArrowRight size={18} className="muted" />
              </div>
              <div className="signal">
                <span>Latest request</span>
                <strong className={last ?? ''}>
                  {last ? last.toUpperCase() : 'AWAITING TRAFFIC'}
                </strong>
              </div>
              <div className="signal">
                <span>Latency - p50</span>
                <strong>{pct(0.5)}</strong>
              </div>
              <div className="signal">
                <span>Latency - p95</span>
                <strong>{pct(0.95)}</strong>
              </div>
              <div className="signal">
                <span>Latency - p99</span>
                <strong>{pct(0.99)}</strong>
              </div>
              <div className="signal">
                <span>Backend health</span>
                <strong className={health === 'healthy' ? 'accepted' : 'rejected'}>
                  {health.toUpperCase()}
                </strong>
              </div>
              <div className="note">
                <Check size={17} />
                <span>Latency values are browser-observed samples from the last 80 requests.</span>
              </div>
            </section>
          </div>
          <footer>
            LIMITLAB <span>-</span> A DISTRIBUTED SYSTEMS PLAYGROUND <span>-</span> REAL REQUESTS,
            VISIBLE BEHAVIOR
          </footer>
        </div>
      </main>
    </div>
  )
}
function Metric({
  label,
  value,
  note,
  accent,
}: {
  label: string
  value: string
  note: string
  accent: string
}) {
  return (
    <div className={'metric ' + accent}>
      <div className="metriclabel">{label}</div>
      <div className="metricvalue">{value}</div>
      <div className="metricnote">{note}</div>
    </div>
  )
}
function Node({
  icon,
  label,
  sub,
  state,
}: {
  icon: React.ReactNode
  label: string
  sub: string
  state: string
}) {
  return (
    <div className={'node ' + state}>
      <div className="nodeicon">{icon}</div>
      <strong>{label}</strong>
      <small>{sub}</small>
    </div>
  )
}
function FlowLine({ active }: { active: boolean }) {
  return (
    <motion.div
      className={'flowline ' + (active ? 'moving' : '')}
      animate={{ opacity: active ? 1 : 0.55 }}
      transition={{ duration: 0.25 }}
    >
      <span />
      <span />
      <span />
    </motion.div>
  )
}
function NumberField({
  label,
  value,
  set,
  min,
  max,
}: {
  label: string
  value: number
  set: (v: number) => void
  min: number
  max: number
}) {
  return (
    <label className="field">
      {label}
      <input
        type="number"
        min={min}
        max={max}
        value={value}
        onChange={(e) => set(Math.min(max, Math.max(min, Number(e.target.value) || min)))}
      />
    </label>
  )
}
export default App
