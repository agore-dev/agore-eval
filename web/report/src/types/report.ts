export type ResultStatus = "passed" | "failed" | "error" | "skipped" | "pending" | "running"

export interface Cell {
  agent?: string
  model?: string
  skill?: string
  mcp?: string
  benchmark: string
}

export interface Run {
  id: string
  evaluation: string
  version?: string
  description?: string
  config_hash: string
  source?: string
  metrics?: string[]
  started_at: string
  finished_at?: string
  cells: Cell[]
  trials: number
  results_file: string
}

export interface ScorerSummary {
  count: number
  errors: number
  passed: number
  mean: number
  pass_rate: number
}

export interface CacheTotals {
  rollouts_hit: number
  rollouts_total: number
  scores_hit: number
  saved_cost_usd: number
  saved_latency_ms: number
}

export interface Totals {
  results: number
  passed: number
  failed: number
  errors: number
  skipped: number
  pass_rate: number
  pass_at_k: number
  pass_hat_k: number
  error_rate: number
  mean_score: number
  cost_usd: number
  latency_ms: number
  scorers?: Record<string, ScorerSummary>
  /** Present in summary.json from cache-enabled builds; omitted in older reports. */
  cache?: CacheTotals
}

export interface CellSummary {
  cell: Cell
  totals: Totals
  scorers?: Record<string, ScorerSummary>
  label: string
}

export interface Usage {
  input_tokens?: number
  output_tokens?: number
  /** Total cost in USD, already inclusive of judge_cost_usd. Never add judge_cost_usd to this. */
  cost_usd?: number
  judge_cost_usd?: number
  steps?: number
  latency_ms?: number
}

export interface Score {
  grader_id: string
  turn?: number
  kind: string
  dimension?: string
  value: number
  label?: string
  rationale?: string
  evidence?: string[]
  confidence?: number
  cost_usd?: number
  status?: string
}

export interface Turn {
  index: number
  input: string
  final: string
}

export interface ToolCall {
  id?: string
  name: string
  args?: Record<string, unknown>
  result?: Record<string, unknown>
  status?: string
  turn?: number
  call_seq?: number
}

export interface WorkspaceDiff {
  path: string
  op: string
  before?: string
  after?: string
}

export interface ReportResult {
  id: string
  case_id: string
  trial: number
  status: ResultStatus
  cell: Cell
  cell_label: string
  tags?: string[]
  input?: string
  final?: string
  answer?: string
  error?: string
  usage: Usage
  scores?: Score[]
  turns?: Turn[]
  tools?: ToolCall[]
  diff?: WorkspaceDiff[]
  session_path?: string
  /** Present on raw results.jsonl rows; optional on the HTML payload. */
  run_id?: string
  started_at?: string
  finished_at?: string
  session_id?: string
}

/** Exact JSON contract embedded in <script id="report-data"> by internal/report/html.go. */
export interface ReportPayload {
  run: Run
  generated_at?: string
  metrics: string[]
  total: Totals
  cells: CellSummary[]
  results: ReportResult[]
}

export type StatusFilter = "all" | "passed" | "failed" | "error" | "skipped"

export interface FilterState {
  keyword: string
  status: StatusFilter
  /** Selected cell labels; empty means all cells. */
  cells: string[]
  /** Selected dimension values (agent/model/skill/mcp). */
  agents: string[]
  models: string[]
  skills: string[]
  mcps: string[]
  benchmarks: string[]
  tags: string[]
  trial: number | null
  scorer: string | null
  caseId: string | null
  /** Normalized [min, max] score range from histogram brushing/clicking. */
  scoreRange: [number, number] | null
}

export type SortField = "status" | "case_id" | "cell_label" | "trial" | "score" | "latency_ms" | "cost_usd" | "tokens" | "steps"
export type SortDirection = "asc" | "desc"

export interface SortState {
  field: SortField
  direction: SortDirection
}
