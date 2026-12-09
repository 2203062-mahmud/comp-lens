<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useAuditStore } from '@/stores/auditStore'

const auditStore = useAuditStore()

const search = ref('')
const fileTypeFilter = ref('')
const statusFilter = ref('')
const currentPage = ref(1)

async function loadData(): Promise<void> {
  await Promise.all([
    auditStore.fetchTrends(),
    auditStore.fetchHistory({
      page: currentPage.value,
      limit: 15,
      file_type: fileTypeFilter.value || undefined,
      status: statusFilter.value || undefined,
      search: search.value || undefined,
    }),
  ])
}

onMounted(() => {
  void loadData()
})

function applyFilters(): void {
  currentPage.value = 1
  void loadData()
}

function changePage(delta: number): void {
  currentPage.value = Math.max(1, currentPage.value + delta)
  void loadData()
}

const timelinePoints = computed(() => {
  const pts = auditStore.trends?.score_timeline ?? []
  if (pts.length === 0) return ''
  const width = 560
  const height = 140
  const pad = 16
  if (pts.length === 1) {
    const first = pts[0]!
    const y = height - pad - (first.overall_score / 100) * (height - pad * 2)
    return `${width / 2},${y}`
  }
  return pts
    .map((p, idx) => {
      const x = pad + (idx / (pts.length - 1)) * (width - pad * 2)
      const y = height - pad - (p.overall_score / 100) * (height - pad * 2)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
})

const totalPages = computed(() =>
  Math.max(1, Math.ceil(auditStore.history.total / auditStore.history.limit)),
)
</script>

<template>
  <section class="dashboard-page">
    <header class="dash-head">
      <div>
        <h1>Component Health &amp; Audit History Dashboard</h1>
        <p>
          Monitor WCAG 2.1 AA compliance trends, Vue/TypeScript technical debt reduction, and
          recurring team blind spots.
        </p>
      </div>
      <RouterLink to="/" class="cta-link">+ Run New Audit</RouterLink>
    </header>

    <div v-if="auditStore.trends" class="kpi-grid">
      <div class="kpi-card">
        <span class="kpi-label">Completed Audits</span>
        <strong class="kpi-value">
          {{ auditStore.trends.completed_audits }}
          <small>/ {{ auditStore.trends.total_audits }}</small>
        </strong>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">Avg Overall Quality</span>
        <strong class="kpi-value">
          {{ auditStore.trends.avg_overall_score }}<small>/100</small>
        </strong>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">Avg WCAG Accessibility</span>
        <strong class="kpi-value">
          {{ auditStore.trends.avg_accessibility_score }}<small>/100</small>
        </strong>
      </div>

      <div class="kpi-card">
        <span class="kpi-label">Avg Vue / TS Practices</span>
        <strong class="kpi-value">
          {{ auditStore.trends.avg_best_practice_score }}<small>/100</small>
        </strong>
      </div>
    </div>

    <div v-if="auditStore.trends" class="analytics-grid">
      <div class="chart-card">
        <h2>Quality Score Trend Over Time</h2>
        <div v-if="auditStore.trends.score_timeline.length === 0" class="muted-empty">
          Submit your first component audit to visualize score progression.
        </div>
        <div v-else class="svg-chart-wrap">
          <svg
            viewBox="0 0 560 140"
            role="img"
            aria-label="Overall component audit score trend chart"
          >
            <line
              x1="16"
              y1="16"
              x2="544"
              y2="16"
              stroke="var(--chart-grid)"
              stroke-dasharray="4 4"
            />
            <line
              x1="16"
              y1="70"
              x2="544"
              y2="70"
              stroke="var(--chart-grid)"
              stroke-dasharray="4 4"
            />
            <line x1="16" y1="124" x2="544" y2="124" stroke="var(--chart-axis)" />
            <polyline
              fill="none"
              stroke="var(--accent-focus)"
              stroke-width="3"
              stroke-linecap="round"
              stroke-linejoin="round"
              :points="timelinePoints"
            />
          </svg>
        </div>
      </div>

      <div class="chart-card">
        <h2>Top Recurring WCAG &amp; Vue Violations</h2>
        <div v-if="auditStore.trends.top_issues.length === 0" class="muted-empty">
          No recurring issues recorded yet.
        </div>
        <ul v-else class="top-issues-list">
          <li v-for="item in auditStore.trends.top_issues" :key="item.rule_code">
            <div>
              <code>{{ item.rule_code }}</code>
              <span class="issue-lbl">{{ item.title }}</span>
            </div>
            <span class="cnt-badge">{{ item.count }}x</span>
          </li>
        </ul>
      </div>
    </div>

    <section class="history-card" aria-label="Submitted component audits">
      <form class="filter-bar" @submit.prevent="applyFilters">
        <div class="f-group">
          <label for="hist-search">Search Component</label>
          <input
            id="hist-search"
            v-model="search"
            type="search"
            placeholder="e.g. CheckoutCard.vue"
          />
        </div>

        <div class="f-group">
          <label for="hist-type">File Type</label>
          <select id="hist-type" v-model="fileTypeFilter" @change="applyFilters">
            <option value="">All Types</option>
            <option value="vue_sfc">Vue SFC (.vue)</option>
            <option value="typescript">TypeScript (.ts)</option>
            <option value="scss">SCSS (.scss)</option>
          </select>
        </div>

        <div class="f-group">
          <label for="hist-status">Status</label>
          <select id="hist-status" v-model="statusFilter" @change="applyFilters">
            <option value="">All Statuses</option>
            <option value="COMPLETED">Completed</option>
            <option value="ANALYZING">Analyzing</option>
            <option value="FAILED">Failed</option>
          </select>
        </div>

        <button type="submit" class="filter-btn">Filter</button>
      </form>

      <div v-if="auditStore.history.items.length === 0" class="muted-empty">
        No audit submissions found.
      </div>

      <div v-else class="table-scroll">
        <table class="audit-table">
          <thead>
            <tr>
              <th scope="col">Component</th>
              <th scope="col">Type</th>
              <th scope="col">Status</th>
              <th scope="col">Overall</th>
              <th scope="col">WCAG</th>
              <th scope="col">Best Practice</th>
              <th scope="col">Issues</th>
              <th scope="col">Engine</th>
              <th scope="col">Report</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in auditStore.history.items" :key="row.id">
              <td class="comp-cell">{{ row.component_name }}</td>
              <td><code>{{ row.file_type }}</code></td>
              <td>
                <span class="st-badge" :class="`st-${row.status.toLowerCase()}`">
                  {{ row.status }}
                </span>
              </td>
              <td>
                <strong>{{ row.overall_score !== null ? `${row.overall_score}/100` : '—' }}</strong>
              </td>
              <td>
                {{ row.accessibility_score !== null ? `${row.accessibility_score}/100` : '—' }}
              </td>
              <td>
                {{ row.best_practice_score !== null ? `${row.best_practice_score}/100` : '—' }}
              </td>
              <td>{{ row.issues_count }}</td>
              <td class="engine-cell">
                {{ row.llm_model_used || '—' }}
              </td>
              <td>
                <RouterLink :to="`/audits/${row.id}`" class="view-link">Open Report</RouterLink>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="auditStore.history.total > auditStore.history.limit" class="pagination-bar">
        <button type="button" :disabled="currentPage <= 1" @click="changePage(-1)">
          Previous
        </button>
        <span>Page {{ currentPage }} of {{ totalPages }}</span>
        <button type="button" :disabled="currentPage >= totalPages" @click="changePage(1)">
          Next
        </button>
      </div>
    </section>
  </section>
</template>

<style scoped lang="scss">
.dashboard-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.dash-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 1rem;

  h1 {
    margin: 0 0 0.35rem 0;
    font-size: 1.5rem;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.92rem;
  }
}

.cta-link {
  background: var(--accent-primary);
  color: var(--accent-on-primary);
  text-decoration: none;
  font-weight: 700;
  font-size: 0.88rem;
  padding: 0.6rem 1rem;
  border-radius: 0.5rem;

  &:hover {
    background: var(--accent-primary-hover);
  }
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 1rem;

  @media (max-width: 900px) {
    grid-template-columns: repeat(2, 1fr);
  }
}

.kpi-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.75rem;
  padding: 1rem 1.2rem;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;

  .kpi-label {
    font-size: 0.78rem;
    font-weight: 700;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .kpi-value {
    font-size: 1.65rem;
    font-weight: 800;
    color: var(--text-primary);

    small {
      font-size: 0.9rem;
      font-weight: 600;
      color: var(--text-muted);
    }
  }
}

.analytics-grid {
  display: grid;
  grid-template-columns: 1.2fr 1fr;
  gap: 1rem;

  @media (max-width: 900px) {
    grid-template-columns: 1fr;
  }
}

.chart-card,
.history-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.75rem;
  padding: 1.2rem;

  h2 {
    margin: 0 0 0.9rem 0;
    font-size: 1rem;
    color: var(--text-primary);
  }
}

.svg-chart-wrap svg {
  width: 100%;
  height: auto;
}

.top-issues-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.55rem;

  li {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
    padding: 0.45rem 0.6rem;
    background: var(--bg-muted);
    border-radius: 0.45rem;
    font-size: 0.84rem;
    color: var(--text-primary);
  }

  code {
    background: var(--bg-subtle);
    color: var(--text-primary);
    padding: 0.1rem 0.4rem;
    border-radius: 0.25rem;
    margin-right: 0.45rem;
    font-weight: 700;
  }

  .cnt-badge {
    background: var(--status-danger-bg);
    color: var(--status-danger-text);
    font-weight: 700;
    font-size: 0.75rem;
    padding: 0.15rem 0.5rem;
    border-radius: 999px;
  }
}

.filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 0.8rem;
  margin-bottom: 1rem;
}

.f-group {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;

  label {
    font-size: 0.76rem;
    font-weight: 700;
    color: var(--text-secondary);
  }

  input,
  select {
    padding: 0.45rem 0.65rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: 0.4rem;
    font-size: 0.86rem;
    color: var(--text-primary);
  }
}

.filter-btn {
  background: var(--accent-primary);
  color: var(--accent-on-primary);
  border: none;
  border-radius: 0.4rem;
  padding: 0.5rem 0.9rem;
  font-weight: 600;
  cursor: pointer;

  &:hover {
    background: var(--accent-primary-hover);
  }
}

.table-scroll {
  overflow-x: auto;
}

.audit-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.86rem;

  th,
  td {
    padding: 0.65rem 0.75rem;
    text-align: left;
    border-bottom: 1px solid var(--border-subtle);
    color: var(--text-primary);
  }

  th {
    font-size: 0.76rem;
    text-transform: uppercase;
    color: var(--text-muted);
    background: var(--bg-muted);
  }

  .comp-cell {
    font-weight: 600;
    color: var(--text-primary);
  }

  .engine-cell {
    color: var(--text-muted);
    font-size: 0.8rem;
  }
}

.st-badge {
  padding: 0.15rem 0.5rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 700;
  background: var(--bg-subtle);
  color: var(--text-primary);

  &.st-completed {
    background: var(--status-pass-bg);
    color: var(--status-pass-text);
  }
  &.st-failed {
    background: var(--status-danger-bg);
    color: var(--status-danger-text);
  }
}

.view-link {
  color: var(--accent-text);
  font-weight: 600;
  text-decoration: none;

  &:hover {
    text-decoration: underline;
  }
}

.muted-empty {
  color: var(--text-muted);
  font-size: 0.88rem;
  padding: 1.5rem 0;
  text-align: center;
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 0.75rem;
  margin-top: 1rem;
  font-size: 0.85rem;
  color: var(--text-secondary);

  button {
    padding: 0.35rem 0.75rem;
    border: 1px solid var(--border-strong);
    background: var(--bg-surface);
    color: var(--text-primary);
    border-radius: 0.35rem;
    cursor: pointer;

    &:disabled {
      opacity: 0.5;
      cursor: not-allowed;
    }
  }
}
</style>
