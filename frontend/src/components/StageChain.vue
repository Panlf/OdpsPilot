<script setup lang="ts">
// 执行链路图：把作业的 Map / Reduce / Join 阶段画成有向图（参考 MaxCompute Logview 的 DAG 视图）。
// 布局完全在 SVG 里算：同类型阶段（M1/M2、R3/R4…）放一列竖排，列与列之间全连接画箭头。
// 不依赖 DOM 测量，所以面板尺寸变化、阶段增减都不会让连线错位。
import { computed } from 'vue'
import type { StageInfo } from '../types'

const props = defineProps<{
  stages: StageInfo[]
}>()

interface KindInfo {
  code: string
  label: string
  cls: string
}

interface StatusInfo {
  text: string
  cls: string
  running: boolean
}

interface ChainNode {
  key: string
  name: string
  kind: KindInfo
  status: StatusInfo
  seq: number
  pct: number
  barW: number
  metaLeft: string
  metaRight: string
  tooltip: string
  x: number
  y: number
}

interface ChainEdge {
  key: string
  d: string
  arrow: string
  cls: string
  live: boolean
}

const CARD_W = 178
const CARD_H = 86
const GAP_X = 54
const GAP_Y = 12
const PAD_X = 18
const PAD_Y = 16
const BAR_W = 152

function kindOf(short: string): KindInfo {
  const c = (short.match(/^[A-Za-z]+/)?.[0] || '').toUpperCase().charAt(0)
  if (c === 'M') return { code: 'M', label: 'Map 映射', cls: 'k-m' }
  if (c === 'R') return { code: 'R', label: 'Reduce 聚合', cls: 'k-r' }
  if (c === 'J') return { code: 'J', label: 'Join 关联', cls: 'k-j' }
  return { code: c || 'S', label: c ? `${c} 阶段` : '执行阶段', cls: 'k-s' }
}

function statusOf(status: string): StatusInfo {
  const s = (status || '').toUpperCase()
  if (s === 'RUNNING') return { text: '运行中', cls: 'is-running', running: true }
  if (s === 'WAITING' || s === 'SUSPENDED') return { text: '等待', cls: 'is-waiting', running: false }
  if (s === 'SUCCESS' || s === 'TERMINATED' || s === 'DONE') return { text: '完成', cls: 'is-done', running: false }
  if (s === 'FAILED') return { text: '失败', cls: 'is-failed', running: false }
  if (s === 'KILLED' || s === 'CANCELLED') return { text: '已终止', cls: 'is-failed', running: false }
  return { text: status || '—', cls: 'is-waiting', running: false }
}

function shortOf(st: StageInfo): string {
  if (st.short) return st.short
  const m = /^([A-Za-z]+\d+(?:_\d+)?)/.exec(st.id || '')
  return m ? m[1] : (st.id || 'STAGE').slice(0, 8)
}

function seqOf(name: string): number | null {
  const m = /^[A-Za-z]*(\d+)/.exec(name)
  return m ? Number(m[1]) : null
}

function fmtDur(ms: number): string {
  if (!ms || ms < 0) return ''
  if (ms < 1000) return `${ms}ms`
  if (ms < 60000) return `${(ms / 1000).toFixed(1)}s`
  const m = Math.floor(ms / 60000)
  const s = Math.round((ms % 60000) / 1000)
  return `${m}m${String(s).padStart(2, '0')}s`
}

function fmtNum(n: number): string {
  if (!n) return '0'
  if (n >= 1e8) return `${(n / 1e8).toFixed(2)} 亿`
  if (n >= 1e4) return `${(n / 1e4).toFixed(1)} 万`
  return String(n)
}

const graph = computed(() => {
  const groups = new Map<string, ChainNode[]>()
  const nodes: ChainNode[] = []

  props.stages.forEach((st, i) => {
    const name = shortOf(st)
    const kind = kindOf(name)
    const status = statusOf(st.status)
    const seq = seqOf(name) ?? i + 1
    const rawPct = Math.max(0, Math.min(100, Number(st.percent) || 0))
    // 已完成的阶段即使服务端暂时没回报百分比，也按 100% 画满
    const pct = status.cls === 'is-done' && rawPct === 0 ? 100 : rawPct
    const dur = fmtDur(st.durationMs || 0)
    const workers = st.totalWorkers > 0
      ? (st.runningWorkers > 0 ? `${st.runningWorkers}/${st.totalWorkers} workers` : `${st.totalWorkers} workers`)
      : ''
    const metaLeft = workers || dur || (st.inputRecords ? `输入 ${fmtNum(st.inputRecords)}` : '—')
    const tip = [
      `${name}${st.id && st.id !== name ? ` · ${st.id}` : ''}`,
      `状态：${status.text}${pct ? ` · ${pct}%` : ''}`,
      workers || dur ? `Workers：${workers || '—'}${dur ? ` · 耗时 ${dur}` : ''}` : '',
      st.inputRecords || st.outputRecords
        ? `输入 ${fmtNum(st.inputRecords)} 行 → 输出 ${fmtNum(st.outputRecords)} 行`
        : '',
      st.inputOps?.length ? `算子：${st.inputOps.join(' + ')} → ${st.outputOps?.join(' + ') || '—'}` : '',
    ].filter(Boolean)

    const node: ChainNode = {
      key: `${st.id || name}-${i}`,
      name,
      kind,
      status,
      seq,
      pct,
      barW: Math.round((BAR_W * pct) / 100),
      metaLeft,
      metaRight: `${pct}%`,
      tooltip: tip.join('\n'),
      x: 0,
      y: 0,
    }
    nodes.push(node)
    // 同类型（M1/M2、R1/R2…）放同一列竖排，列间再汇聚到下一类；列顺序按组内最小编号排，
    // 保持服务端给出的拓扑先后（M → R → J）。
    const list = groups.get(kind.code)
    if (list) list.push(node)
    else groups.set(kind.code, [node])
  })

  const cols = [...groups.values()].sort(
    (a, b) => Math.min(...a.map((n) => n.seq)) - Math.min(...b.map((n) => n.seq)),
  )
  const heights = cols.map((c) => c.length * CARD_H + (c.length - 1) * GAP_Y)
  const totalH = Math.max(...heights, CARD_H)
  const width = PAD_X * 2 + cols.length * CARD_W + Math.max(0, cols.length - 1) * GAP_X
  const height = PAD_Y * 2 + totalH

  cols.forEach((col, ci) => {
    const startY = PAD_Y + (totalH - heights[ci]) / 2
    col.forEach((n, ri) => {
      n.x = PAD_X + ci * (CARD_W + GAP_X)
      n.y = startY + ri * (CARD_H + GAP_Y)
    })
  })

  const edges: ChainEdge[] = []
  for (let ci = 0; ci < cols.length - 1; ci++) {
    for (const a of cols[ci]) {
      for (const b of cols[ci + 1]) {
        const x1 = a.x + CARD_W
        const y1 = a.y + CARD_H / 2
        const ty = b.y + CARD_H / 2
        const ex = b.x - 13
        const tx = b.x - 5
        const dx = Math.max(24, (b.x - x1) * 0.55)
        edges.push({
          key: `${a.key}->${b.key}`,
          d: `M${x1} ${y1} C${x1 + dx} ${y1}, ${ex - dx} ${ty}, ${ex} ${ty}`,
          arrow: `${tx},${ty} ${ex},${ty - 4.5} ${ex},${ty + 4.5}`,
          cls: b.kind.cls,
          live: a.status.running || b.status.running,
        })
      }
    }
  }

  return { nodes, edges, width, height }
})
</script>

<template>
  <div class="chain-wrap">
    <div class="chain-inner">
      <svg
        class="chain-svg"
        :width="graph.width"
        :height="graph.height"
        :viewBox="`0 0 ${graph.width} ${graph.height}`"
        role="img"
        aria-label="执行阶段链路图"
      >
        <g v-for="e in graph.edges" :key="e.key">
          <path :d="e.d" class="chain-edge" :class="[e.cls, { live: e.live }]" />
          <polygon :points="e.arrow" class="chain-arrow" :class="[e.cls, { live: e.live }]" />
        </g>

        <g
          v-for="n in graph.nodes"
          :key="n.key"
          class="chain-node"
          :class="[n.kind.cls, n.status.cls]"
          :transform="`translate(${n.x}, ${n.y})`"
        >
          <title>{{ n.tooltip }}</title>
          <rect
            v-if="n.status.running"
            class="halo"
            x="-4"
            y="-4"
            :width="CARD_W + 8"
            :height="CARD_H + 8"
            rx="15"
          />
          <rect class="card" x="0" y="0" :width="CARD_W" :height="CARD_H" rx="12" />
          <rect class="tile" x="12" y="11" width="36" height="36" rx="9" />

          <g class="glyph" transform="translate(12 11)">
            <template v-if="n.kind.code === 'M'">
              <path d="M8 18h6l7-7M14 18h11M14 18l7 7" />
              <circle class="dot" cx="24" cy="10" r="1.8" />
              <circle class="dot" cx="26" cy="18" r="1.8" />
              <circle class="dot" cx="24" cy="26" r="1.8" />
            </template>
            <template v-else-if="n.kind.code === 'R'">
              <path d="M28 18h-6l-7-7M22 18H11M22 18l-7 7" />
              <circle class="dot" cx="12" cy="10" r="1.8" />
              <circle class="dot" cx="10" cy="18" r="1.8" />
              <circle class="dot" cx="12" cy="26" r="1.8" />
            </template>
            <template v-else-if="n.kind.code === 'J'">
              <circle cx="14.5" cy="18" r="6.4" />
              <circle cx="21.5" cy="18" r="6.4" />
            </template>
            <template v-else>
              <path d="M18 9l7 5v8l-7 5-7-5v-8z" />
              <circle class="dot" cx="18" cy="18" r="1.8" />
            </template>
          </g>

          <text class="sname" x="56" y="25">{{ n.name }}</text>
          <text class="skind" x="56" y="41">{{ n.kind.label }}</text>
          <text class="sstatus" x="166" y="25" text-anchor="end">● {{ n.status.text }}</text>

          <rect class="bar-track" x="12" y="57" :width="BAR_W" height="5" rx="2.5" />
          <rect class="bar-fill" x="12" y="57" :width="n.barW" height="5" rx="2.5" />
          <text class="smeta" x="12" y="76">{{ n.metaLeft }}</text>
          <text class="smeta spct" x="166" y="76" text-anchor="end">{{ n.metaRight }}</text>
        </g>
      </svg>
    </div>
  </div>
</template>

<style scoped>
.chain-wrap {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: auto;
  background-color: var(--panel);
  background-image: radial-gradient(color-mix(in srgb, var(--border) 45%, transparent) 1px, transparent 1px);
  background-size: 16px 16px;
}
.chain-inner { margin: auto; padding: 12px 10px; }
.chain-svg { display: block; overflow: visible; }

.chain-edge { fill: none; stroke: var(--border2); stroke-width: 1.4; transition: stroke .2s ease; }
.chain-arrow { fill: var(--border2); transition: fill .2s ease; }
.chain-edge.live {
  stroke: var(--kc);
  stroke-width: 1.9;
  stroke-dasharray: 5 4;
  animation: chainDash .8s linear infinite;
}
.chain-arrow.live { fill: var(--kc); }
@keyframes chainDash { to { stroke-dashoffset: -18; } }

.chain-node .card { fill: var(--panel); stroke: var(--border); stroke-width: 1.2; }
.chain-node.is-running .card { stroke: var(--kc); stroke-width: 1.6; }
.chain-node.is-done .card { stroke: color-mix(in srgb, var(--ok) 40%, var(--border)); }
.chain-node.is-failed .card { stroke: color-mix(in srgb, var(--bad) 55%, var(--border)); }
.chain-node.is-waiting .card { stroke-dasharray: 4 3; }

.halo { fill: var(--kc); }
.chain-node.is-running .halo { animation: chainPulse 1.5s ease-in-out infinite; }
@keyframes chainPulse {
  0%, 100% { opacity: .08; }
  50% { opacity: .26; }
}

.tile {
  fill: color-mix(in srgb, var(--kc) 13%, transparent);
  stroke: color-mix(in srgb, var(--kc) 34%, transparent);
  stroke-width: 1;
}
.glyph path {
  fill: none;
  stroke: var(--kc);
  stroke-width: 1.7;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.glyph circle {
  fill: none;
  stroke: var(--kc);
  stroke-width: 1.7;
}
.glyph circle.dot { fill: var(--kc); stroke: none; }

.sname {
  font-family: var(--mono);
  font-size: 12.5px;
  font-weight: 600;
  fill: var(--text);
  letter-spacing: .2px;
}
.skind { font-size: 9.5px; fill: var(--kc); letter-spacing: .2px; }
.sstatus { font-size: 10px; fill: var(--faint); }
.chain-node.is-running .sstatus { fill: var(--accent); }
.chain-node.is-done .sstatus { fill: var(--ok); }
.chain-node.is-failed .sstatus { fill: var(--bad); }
.chain-node.is-waiting .sname { fill: var(--dim); }
.chain-node.is-waiting .skind { opacity: .7; }
.chain-node.is-waiting .tile { opacity: .7; }

.bar-track { fill: color-mix(in srgb, var(--border) 72%, transparent); }
.bar-fill { fill: var(--kc); transition: width .45s ease; }
.chain-node.is-done .bar-fill { fill: var(--ok); }
.chain-node.is-failed .bar-fill { fill: var(--bad); }
.chain-node.is-waiting .bar-fill { opacity: .5; }

.smeta {
  font-family: var(--mono);
  font-size: 9.5px;
  fill: var(--faint);
}
.smeta.spct { fill: var(--dim); }
</style>
