package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/answer"
	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/drivers"
	"github.com/agore-dev/agore-eval/internal/graders"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/planes/mcpgateway"
	"github.com/agore-dev/agore-eval/internal/planes/sandbox"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"github.com/agore-dev/agore-eval/internal/util"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type Options struct {
	Loaded              *config.Loaded
	Store               *store.Store
	Catalog             *models.Catalog
	Cache               *cache.Cache
	Concurrency, Trials int
	Filter              *regexp.Regexp
	Limit               int
	MaxSteps            int
	Replay              *Replay
	KeepWorkspace       bool
	WorkspaceRoot       string
	Progress            func(core.Result)
	OnPlan              func(total int)
}
type Replay struct {
	Results  map[string]core.Result
	Sessions map[string]*session.Session
	RunDir   string
}

func ReplayKey(caseID string, cell core.Cell, trial int) string {
	return fmt.Sprintf("%s\x00%s\x00%d", caseID, cell.Label(), trial)
}
func (r *Replay) Lookup(caseID string, cell core.Cell, trial int) (core.Result, bool) {
	if r == nil || r.Results == nil {
		return core.Result{}, false
	}
	rec, ok := r.Results[ReplayKey(caseID, cell, trial)]
	return rec, ok
}
func (r *Replay) SessionFor(rec core.Result) (*session.Session, error) {
	if r == nil {
		return nil, fmt.Errorf("replay is not configured")
	}
	if r.Sessions != nil {
		if s := r.Sessions[rec.SessionID]; s != nil {
			return s, nil
		}
	}
	if r.RunDir == "" || rec.SessionPath == "" {
		return nil, fmt.Errorf("replay session %q is not available", rec.SessionID)
	}
	clean := filepath.Clean(rec.SessionPath)
	if filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("replay session path %q escapes the run directory", rec.SessionPath)
	}
	full := filepath.Join(r.RunDir, clean)
	within, err := filepath.Rel(r.RunDir, full)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("replay session path %q escapes the run directory", rec.SessionPath)
	}
	return session.Read(full)
}

var newDriver = drivers.New

type Runner struct {
	ld        *config.Loaded
	store     *store.Store
	catalog   *models.Catalog
	cache     *cache.Cache
	opts      Options
	bench     *config.Benchmark
	run       *core.Run
	modelMap  map[string]*models.Resolved
	modelErrs map[string]error
	client    *llm.Client
	gateMu    sync.Mutex
	gates     map[string]*llm.Gate
	mcpMu     sync.Mutex
	mcpRun    map[string]*mcpgateway.Endpoint
	memoMu    sync.Mutex
	fixtures  map[string]string
	skills    map[string]string
	commands  map[string]commandHash
}

type commandHash struct {
	file, dir string
}

func Run(ctx context.Context, opts Options) (*core.Run, []core.Result, error) {
	if opts.Loaded == nil {
		return nil, nil, fmt.Errorf("runner: loaded evaluation is required")
	}
	if opts.Store == nil {
		return nil, nil, fmt.Errorf("runner: store is required")
	}
	if opts.Concurrency <= 0 && opts.Loaded.Evaluation != nil {
		opts.Concurrency = opts.Loaded.Evaluation.Concurrency
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = defaultConcurrency()
	}
	r := &Runner{ld: opts.Loaded, store: opts.Store, catalog: opts.Catalog, cache: opts.Cache, opts: opts,
		modelMap: map[string]*models.Resolved{}, modelErrs: map[string]error{}, client: llm.NewClient(),
		gates: map[string]*llm.Gate{}, mcpRun: map[string]*mcpgateway.Endpoint{},
		fixtures: map[string]string{}, skills: map[string]string{}, commands: map[string]commandHash{}}
	defer r.closeRunMCP()
	if err := r.prepare(ctx); err != nil {
		return nil, nil, err
	}
	return r.execute(ctx)
}
func defaultConcurrency() int {
	n := runtime.NumCPU()
	if n > 8 {
		n = 8
	}
	if n < 1 {
		n = 1
	}
	return n
}
func (r *Runner) prepare(ctx context.Context) error {
	r.bench = r.ld.Benchmark
	if r.bench == nil {
		return fmt.Errorf("benchmark is not defined")
	}
	cells, err := r.ld.Plan()
	if err != nil {
		return err
	}
	cellModels := map[string]bool{}
	for _, cell := range cells {
		if cell.Model != "" {
			cellModels[cell.Model] = true
		}
	}
	for name, def := range r.ld.Models {
		if _, ok := r.modelMap[name]; ok {
			continue
		}
		resolved, err := models.ResolveModel(r.catalog, def)
		if err != nil {
			if cellModels[name] {
				return fmt.Errorf("model %q: %w", name, err)
			}
			r.modelErrs[name] = err
			continue
		}
		r.modelMap[name] = resolved
	}
	r.prepareGates()
	trials := r.ld.Evaluation.Trials
	if r.opts.Trials > 0 {
		trials = r.opts.Trials
	}
	if trials < 1 {
		return fmt.Errorf("trials must be >= 1")
	}
	r.run = &core.Run{ID: core.NewID("run"), Evaluation: r.ld.Evaluation.Name, Version: r.ld.Evaluation.Version, Description: r.ld.Evaluation.Description,
		ConfigHash: r.ld.Hash, Source: r.ld.Evaluation.SourcePath, Metrics: append([]string(nil), r.bench.Metrics...), StartedAt: store.Now().UTC(),
		Cells: cells, Trials: trials, ResultsFile: store.ResultsFile}
	return nil
}

type job struct {
	cell           core.Cell
	cse            core.CaseSpec
	trial, ordinal int
}

func (r *Runner) execute(ctx context.Context) (*core.Run, []core.Result, error) {
	cases, err := r.ld.BenchmarkCases(ctx)
	if err != nil {
		return nil, nil, err
	}
	if r.opts.Filter != nil {
		var f []core.CaseSpec
		for _, c := range cases {
			if r.opts.Filter.MatchString(c.ID + " " + strings.Join(c.Tags, " ")) {
				f = append(f, c)
			}
		}
		cases = f
	}
	if r.opts.Limit > 0 && len(cases) > r.opts.Limit {
		cases = cases[:r.opts.Limit]
	}
	if len(cases) == 0 {
		return nil, nil, fmt.Errorf("benchmark %q has no cases after filtering", r.bench.Name)
	}
	var jobs []job
	ordinal := 0
	for _, cell := range r.run.Cells {
		for _, c := range cases {
			for trial := 1; trial <= r.run.Trials; trial++ {
				ordinal++
				jobs = append(jobs, job{cell: cell, cse: c, trial: trial, ordinal: ordinal})
			}
		}
	}
	if len(jobs) == 0 {
		return nil, nil, fmt.Errorf("evaluation produced no jobs")
	}
	if r.opts.Replay != nil {
		for _, j := range jobs {
			if _, ok := r.opts.Replay.Lookup(j.cse.ID, j.cell, j.trial); !ok {
				return nil, nil, fmt.Errorf("replay is missing result for case %q, %s, trial %d", j.cse.ID, j.cell.Label(), j.trial)
			}
		}
	}
	if r.opts.OnPlan != nil {
		r.opts.OnPlan(len(jobs))
	}
	if err := r.store.Create(r.run); err != nil {
		return nil, nil, err
	}
	if b, err := json.MarshalIndent(cases, "", "  "); err == nil {
		_, _ = r.store.WriteFile(r.run, "cases.json", b)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := make([]core.Result, 0, len(jobs))
	var fatalErr error
	workers := r.opts.Concurrency
	if workers > len(jobs) {
		workers = len(jobs)
	}
	queue := make(chan job)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				if ctx.Err() != nil {
					return
				}
				result, err := r.runOne(ctx, j)
				if err == nil && result != nil {
					err = r.store.Append(r.run, result)
				}
				if err != nil {
					mu.Lock()
					if fatalErr == nil {
						fatalErr = err
					}
					mu.Unlock()
					cancel()
					return
				}
				if result == nil {
					continue
				}
				mu.Lock()
				results = append(results, *result)
				progress := r.opts.Progress
				mu.Unlock()
				if progress != nil {
					progress(*result)
				}
			}
		}()
	}
send:
	for _, j := range jobs {
		select {
		case <-ctx.Done():
			break send
		case queue <- j:
		}
	}
	close(queue)
	wg.Wait()
	if fatalErr == nil && ctx.Err() != nil {
		fatalErr = ctx.Err()
	}
	if fatalErr != nil {
		return nil, results, fatalErr
	}
	finished := store.Now().UTC()
	r.run.FinishedAt = &finished
	if err := r.store.Finish(r.run); err != nil {
		return nil, results, err
	}
	core.SortResults(results)
	return r.run, results, nil
}
func cloneCase(c core.CaseSpec) core.CaseSpec {
	out := c
	if len(c.Turns) > 0 {
		out.Turns = append([]core.TurnSpec(nil), c.Turns...)
	}
	if len(c.Tags) > 0 {
		out.Tags = append([]string(nil), c.Tags...)
	}
	return out
}
func (r *Runner) runOne(ctx context.Context, j job) (*core.Result, error) {
	start := store.Now().UTC()
	j.cse = cloneCase(j.cse)
	keyCase := cloneCase(j.cse)
	if p := strings.TrimSpace(r.bench.Prompt); p != "" {
		if len(j.cse.Turns) > 0 {
			j.cse.Turns[0].Input = p + "\n\n" + j.cse.Turns[0].Input
		} else {
			j.cse.Input = p + "\n\n" + j.cse.Input
		}
	}
	turns := j.cse.CaseTurns()
	firstInput := ""
	if len(turns) > 0 {
		firstInput = turns[0].Input
	}
	replayRec, replaying := r.opts.Replay.Lookup(j.cse.ID, j.cell, j.trial)
	if replaying && replayRec.Input != "" {
		firstInput = replayRec.Input
	}
	result := &core.Result{ID: fmt.Sprintf("%s-%05d", r.run.ID, j.ordinal), RunID: r.run.ID, CaseID: j.cse.ID, Cell: j.cell, Trial: j.trial,
		Status: core.StatusRunning, StartedAt: start, Tags: append([]string(nil), j.cse.Tags...), Input: limit(firstInput, 2<<20)}
	fail := func(msg string) *core.Result {
		result.Status = core.StatusError
		result.Error = redact.Redact(msg)
		result.FinishedAt = store.Now().UTC()
		return result
	}
	agent, driver, modelTarget, err := r.target(j.cell)
	if err != nil {
		return fail(err.Error()), nil
	}
	agent = r.effectiveAgent(agent)
	protocol := "model"
	if j.cell.Agent != "" && r.ld.Agents[j.cell.Agent] != nil {
		protocol = r.ld.Agents[j.cell.Agent].Driver
	}
	sessionDir := filepath.Join(r.store.RunDir(r.run.ID), "sessions", safeName(result.ID))
	sessionRel := filepath.Join("sessions", safeName(result.ID))
	manifest := session.Manifest{SessionID: result.ID, Protocol: protocol, ProtocolVersion: "1", Semconv: "gen-ai/1.42", ConfigHash: r.run.ConfigHash}
	var rolloutKey string
	var cached *cache.RolloutMatch
	if r.cache != nil && !replaying && r.cache.RolloutEnabled() {
		key, kerr := r.computeRolloutKey(j, keyCase, agent, modelTarget, protocol)
		if kerr != nil {
			return fail(kerr.Error()), nil
		}
		rolloutKey = key
		if r.cache.RolloutReadEnabled() {
			if match, ok := r.cache.LookupRollout(key); ok {
				if err := r.cache.MaterializeRollout(match, sessionDir, manifest); err == nil {
					cached = match
				} else {
					_ = os.RemoveAll(sessionDir)
				}
			}
		}
	}
	var replaySess *session.Session
	if replaying && cached == nil {
		src, serr := r.opts.Replay.SessionFor(replayRec)
		if serr != nil {
			return fail(serr.Error()), nil
		}
		m := manifest
		if src.Manifest.Protocol != "" {
			m.Protocol = src.Manifest.Protocol
		}
		if src.Manifest.ProtocolVersion != "" {
			m.ProtocolVersion = src.Manifest.ProtocolVersion
		}
		if src.Manifest.Semconv != "" {
			m.Semconv = src.Manifest.Semconv
		}
		if err := session.Materialize(src.Dir, sessionDir, m); err != nil {
			return fail(err.Error()), nil
		}
		replaySess, err = session.Read(sessionDir)
		if err != nil {
			return fail(err.Error()), nil
		}
	}
	root := r.opts.WorkspaceRoot
	if root == "" {
		root = os.TempDir()
	}
	fixture := j.cse.Workspace
	if replaying || cached != nil {
		fixture = ""
	}
	ws, cleanup, err := sandbox.PrepareWorkspace(root, fixture, r.run.ID, safeName(j.cse.ID)+fmt.Sprintf("-%d", j.trial))
	if err != nil {
		return fail(err.Error()), nil
	}
	if !r.opts.KeepWorkspace {
		defer cleanup()
	} else {
		result.Artifacts = append(result.Artifacts, core.Artifact{Path: ws, Kind: "workspace"})
	}
	cacheHit := cached != nil
	var sess *session.Session
	initialTree := ""
	var out *core.Outcome
	if replaying {
		sess = replaySess
		result.SessionID, result.SessionPath = sess.Manifest.SessionID, sessionRel
		if err := restoreLatestTree(sess, ws); err != nil {
			return fail(err.Error()), nil
		}
		out = &core.Outcome{Final: replayRec.Final, Usage: replayRec.Usage, Error: replayRec.Error}
	} else if cacheHit {
		sess, err = session.Read(sessionDir)
		if err != nil {
			return fail(err.Error()), nil
		}
		result.SessionID, result.SessionPath = sess.Manifest.SessionID, sessionRel
		if err := restoreLatestTree(sess, ws); err != nil {
			return fail(err.Error()), nil
		}
		out = &core.Outcome{Final: cached.Final, Usage: cached.Usage}
		result.Cache = &core.CacheInfo{RolloutHit: true, RolloutKey: rolloutKey, SavedCostUSD: cached.Usage.CostUSD, SavedLatencyMS: cached.Usage.LatencyMS}
	} else {
		sess, err = session.Create(sessionDir, manifest)
		if err != nil {
			return fail(err.Error()), nil
		}
		result.SessionID, result.SessionPath = manifest.SessionID, sessionRel
		if rolloutKey != "" {
			result.Cache = &core.CacheInfo{RolloutKey: rolloutKey}
		}
	}
	defer sess.Close()
	skillDir := ""
	if j.cell.Skill != "" && j.cell.Skill != config.SkillNone {
		skill := r.ld.Skills[j.cell.Skill]
		if skill == nil {
			return fail(fmt.Sprintf("skill %q is not defined", j.cell.Skill)), nil
		}
		if agent == nil {
			return fail(fmt.Sprintf("agent %q: skill requires an agent", j.cell.Agent)), nil
		}
		installDir := ".agore-eval/skills"
		if agent.Skills != nil && agent.Skills.Install != "" {
			installDir = agent.Skills.Install
		}
		if !replaying && !cacheHit {
			if skillDir, err = sandbox.InstallSkill(ws, skill.Path, installDir, j.cell.Skill); err != nil {
				return fail(err.Error()), nil
			}
		} else {
			skillDir = filepath.Join(ws, filepath.FromSlash(installDir), j.cell.Skill)
		}
	}
	if !replaying && !cacheHit {
		if _, err := sess.Append(session.Record{Type: session.TypeSessionStart, Turn: 0, Attrs: map[string]any{"gen_ai.agent.name": j.cell.Agent, "gen_ai.request.model": j.cell.Model}}); err != nil {
			return fail(err.Error()), nil
		}
	}
	var mcpEndpoint *mcpgateway.Endpoint
	var mcpURL, mcpConfig string
	var mcpRunScope bool
	if j.cell.MCP != "" && j.cell.MCP != config.MCPNone && !replaying && !cacheHit {
		if mcpEndpoint, mcpURL, mcpConfig, mcpRunScope, err = r.startMCP(j, ws, sess, result.ID, agent); err != nil {
			return fail(err.Error()), nil
		}
		defer r.releaseMCP(mcpEndpoint, result.ID, mcpRunScope)
	}
	data := r.templateData(j, ws, skillDir)
	data.SessionID, data.MCP.Name, data.MCP.URL, data.MCP.ConfigPath = result.ID, j.cell.MCP, mcpURL, mcpConfig
	if !replaying && !cacheHit {
		command, err := renderCommand(agent, data)
		if err != nil {
			return fail(err.Error()), nil
		}
		env, err := r.buildEnv(agent, modelTarget, data, skillDir, j)
		if err != nil {
			return fail(err.Error()), nil
		}
		caseCtx := ctx
		if timeout := timeoutFor(agent); timeout > 0 {
			var c context.CancelFunc
			caseCtx, c = context.WithTimeout(ctx, timeout)
			defer c()
		}
		if err := runCaseSetup(caseCtx, ws, j.cse.Setup, env); err != nil {
			return fail(err.Error()), nil
		}
		// Baseline the workspace after setup-generated inputs, so they do not
		// pollute the workspace diff or llm_judge evidence.
		if initialTree, err = sess.Workspace.Snapshot(ws); err != nil {
			return fail(err.Error()), nil
		}
		if initialTree != "" {
			if _, err := sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{session.AttrWorkspaceTree: initialTree}}); err != nil {
				return fail(err.Error()), nil
			}
		}
		var mock []config.MockStep
		if def := r.ld.Models[j.cell.Model]; def != nil {
			mock = def.Script
		}
		dc := &drivers.Context{RunID: r.run.ID, ResultID: result.ID, Case: j.cse, Workspace: ws, AgentCwd: ws, Command: command, Env: env,
			Timeout: timeoutFor(agent), Model: modelTarget, Session: sess, Record: func(rec session.Record) { _, _ = sess.Append(rec) },
			Agent: agent, Template: data, Mock: mock, SkillDir: skillDir, SkillName: j.cell.Skill, MCP: mcpEndpoint, MCPURL: mcpURL, MCPName: j.cell.MCP, BenchmarkPrompt: r.bench.Prompt,
			Client: r.client}
		var runErr error
		out, runErr = driver.Run(caseCtx, dc)
		if out == nil {
			out = &core.Outcome{}
		}
		if runErr != nil {
			out.Error = runErr.Error()
		}
	}
	if out == nil {
		out = &core.Outcome{}
	}
	result.Final, result.Usage, result.Error = limit(out.Final, 2<<20), out.Usage, out.Error
	if out.SessionID != "" && !replaying && !cacheHit {
		result.SessionID = out.SessionID
	}
	if r.bench.Answer != nil {
		result.Answer = answer.ExtractWithPattern(r.bench.Answer.Extract, r.bench.Answer.Fallback, r.bench.Answer.Pattern, result.Final)
	}
	if result.Usage.CostUSD == 0 {
		if m := r.modelMap[j.cell.Model]; m != nil {
			result.Usage.CostUSD = m.CostUSD(result.Usage.InputTokens, result.Usage.OutputTokens)
		}
	}
	subjectCost := result.Usage.CostUSD
	if !replaying && !cacheHit && sess != nil {
		if finalTree, snapErr := sess.Workspace.Snapshot(ws); snapErr == nil && finalTree != "" && finalTree != initialTree {
			_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: len(turns), Attrs: map[string]any{session.AttrWorkspaceTree: finalTree}})
			if changes, diffErr := sess.Workspace.Diff(initialTree, finalTree); diffErr == nil {
				for _, ch := range changes {
					_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceChange, Turn: len(turns), Attrs: session.ChangeAttrs(ch)})
				}
			}
		}
	}
	limitExceeded := agent != nil && ((agent.Limits.MaxUSD > 0 && subjectCost > agent.Limits.MaxUSD) ||
		(agent.Limits.MaxSteps > 0 && result.Usage.Steps > agent.Limits.MaxSteps))
	if !replaying && !cacheHit && r.cache != nil && r.cache.RolloutWriteEnabled() && r.cache.RolloutEnabled() && rolloutKey != "" && out.Error == "" && !limitExceeded {
		if _, err := sess.Records(); err == nil {
			subjectUsage := result.Usage
			_ = r.cache.SaveRollout(rolloutKey, cache.RolloutData{Final: result.Final, Usage: subjectUsage, SessionDir: sess.Dir})
		}
	}
	if out.Error == "" {
		records, recErr := sess.Records()
		if recErr != nil {
			return fail(recErr.Error()), nil
		}
		scores, gradeErr := r.grade(ctx, j, result, data, records, sess)
		if gradeErr != nil {
			return fail(gradeErr.Error()), nil
		}
		result.Scores = scores
		judgeCost := 0.0
		for _, s := range scores {
			judgeCost += s.CostUSD
		}
		result.Usage.JudgeCostUSD = judgeCost
		result.Usage.CostUSD = subjectCost + judgeCost
		result.Status = statusFromScores(scores)
		if result.Status == core.StatusError && result.Error == "" {
			result.Error = "one or more scorers failed to run"
		}
	} else {
		result.Status = core.StatusError
	}
	if agent != nil {
		if agent.Limits.MaxUSD > 0 && subjectCost > agent.Limits.MaxUSD {
			result.Status, result.Error = core.StatusError, fmt.Sprintf("agent max_usd exceeded: %.6f > %.6f", subjectCost, agent.Limits.MaxUSD)
		}
		if agent.Limits.MaxSteps > 0 && result.Usage.Steps > agent.Limits.MaxSteps {
			lastTool := ""
			if sess != nil {
				if records, recErr := sess.Records(); recErr == nil {
					lastTool = lastToolCallName(records)
				}
			}
			result.Status, result.Error = core.StatusError, llm.MaxStepsError(result.Usage.Steps, agent.Limits.MaxSteps, lastTool).Error()
		}
	}
	result.FinishedAt = store.Now().UTC()
	redactResult(result)
	return result, nil
}

func redactResult(result *core.Result) {
	if result == nil {
		return
	}
	result.Error = redact.Redact(result.Error)
	result.Final = redact.Redact(result.Final)
	for i := range result.Scores {
		result.Scores[i].Rationale = redact.Redact(result.Scores[i].Rationale)
	}
}

func (r *Runner) computeRolloutKey(j job, keyCase core.CaseSpec, agent *config.Agent, mt *drivers.ModelTarget, driverName string) (string, error) {
	skillActive := j.cell.Skill != "" && j.cell.Skill != config.SkillNone
	mcpActive := j.cell.MCP != "" && j.cell.MCP != config.MCPNone
	ak := cache.AgentKey{Driver: driverName, Limits: map[string]any{}}
	if agent != nil {
		ak.Command = append([]string(nil), agent.Command...)
		ak.Env = agent.Env
		ak.Instruction = agent.Instruction
		ak.Temperature = agent.Temperature
		ak.IncludeWorkspaceTree = agent.WorkspaceTreeEnabled()
		ak.WorkspaceTreeMaxEntries = agent.WorkspaceTreeLimit()
		ak.Limits = map[string]any{"timeout_s": agent.Limits.TimeoutS, "max_steps": agent.Limits.MaxSteps, "max_usd": agent.Limits.MaxUSD}
		if strings.EqualFold(strings.TrimSpace(agent.Driver), "builtin") {
			names := agent.Tools
			if len(names) == 0 {
				names = []string{"read_file", "write_file", "list_dir"}
			}
			if len(names) == 1 && names[0] == "none" {
				names = nil
			}
			seen := map[string]bool{}
			for _, name := range names {
				if seen[name] {
					continue
				}
				seen[name] = true
				ak.Tools = append(ak.Tools, name)
			}
			if skillActive && !seen["load_skill"] {
				ak.Tools = append(ak.Tools, "load_skill")
			}
		} else {
			ak.Tools = append([]string(nil), agent.Tools...)
		}
		if skillActive && agent.Skills != nil {
			ak.Skills = map[string]any{"install": agent.Skills.Install, "env": agent.Skills.Env}
		}
		if mcpActive && agent.MCP != nil {
			ak.MCP = map[string]any{"config": agent.MCP.Config, "env": agent.MCP.Env}
		}
	}
	mk := cache.ModelKey{}
	if mt != nil {
		mk.Provider, mk.ID, mk.Protocol, mk.BaseURL = mt.Provider, mt.ID, mt.Protocol, mt.BaseURL
		mk.Temperature, mk.MaxTokens, mk.Extra, mk.Headers = mt.Temperature, mt.Output, mt.Extra, mt.Headers
	}
	if def := r.ld.Models[j.cell.Model]; def != nil {
		for _, step := range def.Script {
			mk.Script = append(mk.Script, cache.MockStepKey{Tool: step.Tool, Args: step.Args, Text: step.Text})
		}
	}
	ck := cache.CaseKey{System: keyCase.System, Setup: append([]string(nil), keyCase.Setup...)}
	for _, turn := range keyCase.CaseTurns() {
		ck.Turns = append(ck.Turns, cache.TurnInputKey{Input: turn.Input})
	}
	fixtureHash, err := r.fixtureTreeHash(keyCase.Workspace)
	if err != nil {
		return "", fmt.Errorf("fixture tree hash: %w", err)
	}
	var skillKey *cache.SkillKey
	if skillActive {
		skill := r.ld.Skills[j.cell.Skill]
		if skill == nil {
			return "", fmt.Errorf("skill %q is not defined", j.cell.Skill)
		}
		treeHash, err := r.skillTreeHash(skill.Path)
		if err != nil {
			return "", fmt.Errorf("skill %q tree hash: %w", j.cell.Skill, err)
		}
		skillKey = &cache.SkillKey{Name: j.cell.Skill, TreeHash: treeHash}
	}
	var mcpKey *cache.MCPKey
	if mcpActive {
		def := r.ld.MCPs[j.cell.MCP]
		if def == nil {
			return "", fmt.Errorf("mcp %q is not defined", j.cell.MCP)
		}
		mcpKey = &cache.MCPKey{Name: j.cell.MCP, Transport: def.Transport, Command: append([]string(nil), def.Command...),
			Env: def.Env, URL: def.URL, Headers: def.Headers, Lifecycle: def.Lifecycle}
	}
	salt := ""
	if r.cache != nil {
		salt = r.cache.Salt()
	}
	return cache.ComputeRolloutKey(cache.RolloutKeyInput{
		DriverImplVersion: cache.DriverImplVersion(driverName),
		Agent:             ak,
		Model:             mk,
		BenchmarkPrompt:   r.bench.Prompt,
		Case:              ck,
		FixtureHash:       fixtureHash,
		Skill:             skillKey,
		MCP:               mcpKey,
		Trial:             j.trial,
		Salt:              salt,
	})
}

func (r *Runner) startMCP(j job, workspace string, sess *session.Session, sessionID string, agent *config.Agent) (*mcpgateway.Endpoint, string, string, bool, error) {
	if agent == nil {
		return nil, "", "", false, fmt.Errorf("mcp %q requires an agent", j.cell.MCP)
	}
	def := r.ld.MCPs[j.cell.MCP]
	if def == nil {
		return nil, "", "", false, fmt.Errorf("mcp %q is not defined", j.cell.MCP)
	}
	cfg := mcpgateway.Config{Name: j.cell.MCP, Command: def.Command, Env: def.Env, URL: def.URL, Headers: def.Headers, Lifecycle: def.Lifecycle, Workspace: workspace}
	if r.client != nil {
		cfg.Client = r.client.HTTP
	}
	runScoped := strings.EqualFold(strings.TrimSpace(def.Lifecycle), "run")
	var ep *mcpgateway.Endpoint
	var err error
	if runScoped {
		r.mcpMu.Lock()
		ep = r.mcpRun[j.cell.MCP]
		if ep == nil {
			if ep, err = mcpgateway.Start(cfg); err == nil {
				r.mcpRun[j.cell.MCP] = ep
			}
		}
		r.mcpMu.Unlock()
		if err != nil {
			return nil, "", "", false, err
		}
		ep.RegisterSession(sessionID, sess)
	} else {
		cfg.Session = sess
		if ep, err = mcpgateway.Start(cfg); err != nil {
			return nil, "", "", false, err
		}
	}
	endpointURL := ep.URL()
	if runScoped {
		endpointURL = ep.SessionURL(sessionID)
	}
	configPath, err := writeMCPConfig(workspace, agent, j.cell.MCP, endpointURL)
	if err != nil {
		r.releaseMCP(ep, sessionID, runScoped)
		return nil, "", "", false, err
	}
	return ep, endpointURL, configPath, runScoped, nil
}
func (r *Runner) releaseMCP(ep *mcpgateway.Endpoint, sessionID string, runScoped bool) {
	if ep == nil {
		return
	}
	if runScoped {
		ep.UnregisterSession(sessionID)
		return
	}
	_ = ep.Close()
}
func (r *Runner) closeRunMCP() {
	r.mcpMu.Lock()
	defer r.mcpMu.Unlock()
	for n, ep := range r.mcpRun {
		_ = ep.Close()
		delete(r.mcpRun, n)
	}
}
func writeMCPConfig(workspace string, agent *config.Agent, name, endpointURL string) (string, error) {
	rel := ".mcp.json"
	if agent != nil && agent.MCP != nil && strings.TrimSpace(agent.MCP.Config) != "" {
		rel = agent.MCP.Config
	}
	path := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("mcp config: %w", err)
	}
	body, err := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{name: map[string]any{"type": "http", "url": endpointURL}}}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("mcp config: %w", err)
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
		return "", fmt.Errorf("mcp config: %w", err)
	}
	return path, nil
}
func (r *Runner) target(cell core.Cell) (*config.Agent, drivers.Driver, *drivers.ModelTarget, error) {
	if cell.Agent != "" {
		agent := r.ld.Agents[cell.Agent]
		if agent == nil {
			return nil, nil, nil, fmt.Errorf("agent %q is not defined", cell.Agent)
		}
		driver, err := newDriver(agent.Driver)
		if err != nil {
			return nil, nil, nil, err
		}
		if agent.Driver == "builtin" && cell.Model == "" {
			return nil, nil, nil, fmt.Errorf("agent %q: builtin driver requires a model", cell.Agent)
		}
		return agent, driver, r.modelTarget(cell.Model, agent), nil
	}
	driver, err := newDriver("model")
	if err != nil {
		return nil, nil, nil, err
	}
	t := r.modelTarget(cell.Model, nil)
	if t == nil {
		return nil, nil, nil, fmt.Errorf("model axis requires a model")
	}
	return nil, driver, t, nil
}
func (r *Runner) modelTarget(name string, agent *config.Agent) *drivers.ModelTarget {
	if name == "" {
		return nil
	}
	m := r.modelMap[name]
	if m == nil {
		return nil
	}
	output := m.Limits.Output
	if m.Params.MaxTokens > 0 {
		output = m.Params.MaxTokens
	}
	temp := m.Params.Temperature
	if temp == nil && agent != nil && !strings.EqualFold(m.Protocol, "mock") {
		temp = agent.Temperature
	}
	timeout := time.Duration(0)
	if m.TimeoutS > 0 {
		timeout = time.Duration(m.TimeoutS) * time.Second
	}
	return &drivers.ModelTarget{Provider: m.Provider, ID: m.ID, Ref: m.String(), Protocol: m.Protocol, BaseURL: m.BaseURL, APIKey: drivers.APIKeyFromEnv(m.APIKeyEnv),
		APIKeyEnv: m.APIKeyEnv, Headers: m.Headers, Context: m.Limits.Context, Output: output, Temperature: temp, CostInput: m.Cost.Input, CostOut: m.Cost.Output,
		Timeout: timeout, Extra: m.Params.Extra, Gate: r.gateForResolved(m), Retry: drivers.RetryPolicyFromConfig(m.Retry)}
}
func gateKey(m *models.Resolved) string {
	base := strings.TrimRight(strings.TrimSpace(m.BaseURL), "/")
	env := strings.TrimSpace(m.APIKeyEnv)
	if base != "" || env != "" {
		return base + "\x00" + env
	}
	return m.String()
}
func isMockModel(m *models.Resolved) bool {
	if m == nil {
		return true
	}
	return strings.EqualFold(m.Protocol, "mock") || strings.EqualFold(m.Provider, "mock")
}

func mergeRateLimit(a, b config.ModelRateLimit) config.ModelRateLimit {
	strictMin := func(x, y int) int {
		if x == 0 {
			return y
		}
		if y == 0 {
			return x
		}
		if x < y {
			return x
		}
		return y
	}
	out := config.ModelRateLimit{
		Concurrency: strictMin(a.Concurrency, b.Concurrency),
		RPM:         strictMin(a.RPM, b.RPM),
	}
	if a.MinIntervalMS > b.MinIntervalMS {
		out.MinIntervalMS = a.MinIntervalMS
	} else {
		out.MinIntervalMS = b.MinIntervalMS
	}
	return out
}

func (r *Runner) prepareGates() {
	r.gateMu.Lock()
	defer r.gateMu.Unlock()
	if r.gates == nil {
		r.gates = map[string]*llm.Gate{}
	}
	names := make([]string, 0, len(r.modelMap))
	for name := range r.modelMap {
		names = append(names, name)
	}
	sort.Strings(names)
	merged := map[string]config.ModelRateLimit{}
	seen := map[string]bool{}
	for _, name := range names {
		m := r.modelMap[name]
		if isMockModel(m) {
			continue
		}
		key := gateKey(m)
		if !seen[key] {
			merged[key] = m.RateLimit
			seen[key] = true
		} else {
			merged[key] = mergeRateLimit(merged[key], m.RateLimit)
		}
	}
	for key, rl := range merged {
		if _, ok := r.gates[key]; ok {
			continue
		}
		r.gates[key] = newGateForRateLimit(rl)
	}
}
func hasRateLimit(rl config.ModelRateLimit) bool {
	return rl.Concurrency > 0 || rl.RPM > 0 || rl.MinIntervalMS > 0
}
func newGateForRateLimit(rl config.ModelRateLimit) *llm.Gate {
	return llm.NewGate(rl.Concurrency, rl.RPM, time.Duration(rl.MinIntervalMS)*time.Millisecond)
}
func (r *Runner) gateForResolved(m *models.Resolved) *llm.Gate {
	if isMockModel(m) {
		return nil
	}
	key := gateKey(m)
	r.gateMu.Lock()
	defer r.gateMu.Unlock()
	if r.gates == nil {
		r.gates = map[string]*llm.Gate{}
	}
	if g, ok := r.gates[key]; ok {
		return g
	}
	g := newGateForRateLimit(m.RateLimit)
	r.gates[key] = g
	return g
}
func (r *Runner) templateData(j job, ws, skillDir string) config.TemplateData {
	data := config.TemplateData{Case: j.cse, Workspace: ws, Cell: j.cell, Benchmark: struct{ Name string }{r.bench.Name}}
	data.Run.ID, data.Agent.Name, data.Skill.Name, data.Skill.Dir = r.run.ID, j.cell.Agent, j.cell.Skill, skillDir
	if m := r.modelMap[j.cell.Model]; m != nil {
		data.Model.Provider, data.Model.ID, data.Model.Ref, data.Model.Protocol, data.Model.BaseURL = m.Provider, m.ID, j.cell.Model, m.Protocol, m.BaseURL
		data.Model.APIKeyEnv, data.Model.Context, data.Model.Output = m.APIKeyEnv, m.Limits.Context, m.Limits.Output
	}
	return data
}
func renderCommand(agent *config.Agent, data config.TemplateData) ([]string, error) {
	if agent == nil {
		return nil, nil
	}
	cmd, err := config.RenderSlice(agent.Command, data)
	if err != nil {
		return nil, fmt.Errorf("render command: %w", err)
	}
	return cmd, nil
}
func (r *Runner) buildEnv(agent *config.Agent, model *drivers.ModelTarget, data config.TemplateData, skillDir string, j job) (map[string]string, error) {
	env := map[string]string{"AGORE_EVAL_RUN_ID": r.run.ID, "AGORE_EVAL_CASE_ID": j.cse.ID, "AGORE_EVAL_CELL": j.cell.Label(), "AGORE_EVAL_WORKSPACE": data.Workspace}
	if model != nil {
		env["AGORE_EVAL_MODEL"], env["AGORE_EVAL_MODEL_PROVIDER"], env["AGORE_EVAL_MODEL_ID"] = model.Ref, model.Provider, model.ID
		env["AGORE_EVAL_MODEL_PROTOCOL"], env["AGORE_EVAL_MODEL_BASE_URL"], env["AGORE_EVAL_MODEL_API_KEY_ENV"] = model.Protocol, model.BaseURL, model.APIKeyEnv
	}
	if skillDir != "" {
		env["AGORE_EVAL_SKILL"], env["AGORE_EVAL_SKILL_DIR"] = j.cell.Skill, skillDir
	}
	if data.MCP.Name != "" {
		env["AGORE_EVAL_MCP"], env["AGORE_EVAL_MCP_URL"], env["AGORE_EVAL_MCP_CONFIG"] = data.MCP.Name, data.MCP.URL, data.MCP.ConfigPath
	}
	if agent != nil {
		if skillDir != "" && agent.Skills != nil && agent.Skills.Env != "" {
			env[agent.Skills.Env] = skillDir
		}
		if data.MCP.ConfigPath != "" && agent.MCP != nil && agent.MCP.Env != "" {
			env[agent.MCP.Env] = data.MCP.ConfigPath
		}
		for k, v := range agent.Env {
			rendered, err := config.Render(v, data)
			if err != nil {
				return nil, fmt.Errorf("render env.%s: %w", k, err)
			}
			env[k] = rendered
		}
	}
	return env, nil
}
func (r *Runner) grade(ctx context.Context, j job, result *core.Result, data config.TemplateData, records []session.Record, sess *session.Session) ([]core.Score, error) {
	specs := make([]core.GraderSpec, 0, len(r.bench.Scorers))
	for _, spec := range r.bench.Scorers {
		args, err := config.RenderValue(spec.Args, data)
		if err != nil {
			return nil, fmt.Errorf("render scorer %q: %w", spec.Ref, err)
		}
		m, _ := args.(map[string]any)
		specs = append(specs, core.GraderSpec{ID: spec.ID, Ref: spec.Ref, Args: m})
	}
	judge := drivers.NewJudge(r.catalog)
	judge.Configure(r.client, r.modelMap, r.modelErrs, r.gateForResolved)
	gc := &core.GradeContext{Case: j.cse, Result: result, Final: result.Final, Trajectory: trajectory.Build(records), Records: records, Workspace: data.Workspace,
		BaseDir: r.bench.SourceDir, Artifacts: result.Artifacts, Usage: result.Usage, Pricing: r.catalog, Judge: judge, Session: sess}
	var out []core.Score
	for _, spec := range specs {
		if r.cache != nil && r.cache.ScoreEnabled() && cache.IsCacheableScorer(spec.Ref) {
			if key, prompt, err := r.computeScoreKey(spec, j, result, data, records, sess, gc, judge); err == nil && key != "" {
				if r.cache.ScoreReadEnabled() {
					if cached, ok := r.cache.LookupScore(key); ok {
						out = append(out, *cached)
						markScoreCacheHit(result, cached.CostUSD)
						continue
					}
				}
				gc.JudgePrompt = prompt
				score := graders.RunSpec(ctx, spec, gc)
				gc.JudgePrompt = ""
				if r.cache.ScoreWriteEnabled() && score.Status == "scored" {
					_ = r.cache.SaveScore(key, score)
				}
				out = append(out, score)
				continue
			}
		}
		gc.JudgePrompt = ""
		out = append(out, graders.RunSpec(ctx, spec, gc))
	}
	return out, nil
}

func markScoreCacheHit(result *core.Result, cost float64) {
	if result.Cache == nil {
		result.Cache = &core.CacheInfo{}
	}
	result.Cache.ScoredCached = true
	result.Cache.SavedCostUSD += cost
}

func (r *Runner) computeScoreKey(spec core.GraderSpec, j job, result *core.Result, data config.TemplateData, records []session.Record, sess *session.Session, gc *core.GradeContext, judge *drivers.Judge) (string, string, error) {
	ev := cache.RolloutEvidence{Final: result.Final, ExtractedAnswer: result.Answer}
	for _, rec := range records {
		if rec.Type != session.TypeMessage {
			continue
		}
		role, _ := rec.Attrs[session.AttrMessageRole].(string)
		text := ""
		if rec.Payload != "" && sess != nil {
			if b, err := sess.Payloads.Get(rec.Payload); err == nil {
				text = string(b)
			}
		}
		ev.Turns = append(ev.Turns, cache.TurnEvidence{Turn: rec.Turn, Role: role, Text: text})
	}
	ev.Trajectory = trajectory.ToolCalls(trajectory.Build(records))
	in := cache.ScoreKeyInput{
		GraderImplVersion: graders.ImplVersion(spec.Ref),
		ScorerType:        spec.Ref,
		Spec:              cache.SpecKey{Ref: spec.Ref, ID: spec.ID, Args: spec.Args},
		Rollout:           ev,
		WorkspacePath:     data.Workspace,
	}
	initialHash, finalHash := sessionTreeHashes(records)
	preparedPrompt := ""
	switch spec.Ref {
	case "llm_judge":
		prompt, rubricHash := graders.JudgePromptInfo(gc, spec.Args)
		preparedPrompt = prompt
		modelNames, samples := graders.JudgeParams(spec.Args)
		in.Prompt, in.RubricHash, in.Samples = prompt, rubricHash, samples
		for _, name := range modelNames {
			if t, err := judge.Describe(name); err == nil && t != nil {
				in.JudgeModels = append(in.JudgeModels, cache.JudgeModelKey{Provider: t.Provider, ID: t.ID, Protocol: t.Protocol, BaseURL: t.BaseURL,
					Temperature: t.Temperature, MaxTokens: t.Output, Extra: t.Extra, Headers: t.Headers})
			} else {
				in.JudgeModels = append(in.JudgeModels, cache.JudgeModelKey{Provider: "unresolved", ID: name, Protocol: fmt.Sprint(err)})
			}
		}
	case "command":
		fileHash, dirHash := r.commandScriptInfo(r.bench.SourceDir, data.Workspace, spec.Args)
		in.Expected = j.cse.Expected
		in.Trajectory = expectedTrajectory(j.cse)
		in.Case = commandCaseSummary(j.cse)
		in.WorkspaceInitialHash, in.WorkspaceFinalHash = initialHash, finalHash
		in.CommandScriptHash, in.CommandDirHash = fileHash, dirHash
	default:
		in.Expected = j.cse.Expected
		in.Trajectory = expectedTrajectory(j.cse)
		in.WorkspaceInitialHash, in.WorkspaceFinalHash = initialHash, finalHash
	}
	key, err := cache.ComputeScoreKey(in)
	return key, preparedPrompt, err
}

func (r *Runner) fixtureTreeHash(path string) (string, error) {
	r.memoMu.Lock()
	if h, ok := r.fixtures[path]; ok {
		r.memoMu.Unlock()
		return h, nil
	}
	r.memoMu.Unlock()
	h, err := util.TreeHash(path, nil)
	if err != nil {
		return "", err
	}
	r.memoMu.Lock()
	if r.fixtures == nil {
		r.fixtures = map[string]string{}
	}
	r.fixtures[path] = h
	r.memoMu.Unlock()
	return h, nil
}

func (r *Runner) skillTreeHash(path string) (string, error) {
	r.memoMu.Lock()
	if h, ok := r.skills[path]; ok {
		r.memoMu.Unlock()
		return h, nil
	}
	r.memoMu.Unlock()
	h, err := util.TreeHash(path, sandbox.SkipSkillEntry)
	if err != nil {
		return "", err
	}
	r.memoMu.Lock()
	if r.skills == nil {
		r.skills = map[string]string{}
	}
	r.skills[path] = h
	r.memoMu.Unlock()
	return h, nil
}

func (r *Runner) commandScriptInfo(baseDir, workspace string, args map[string]any) (fileHash, dirHash string) {
	memoKey := baseDir
	if baseDir == "" {
		memoKey = workspace
	}
	if raw, err := json.Marshal(args); err == nil {
		memoKey += "\x00" + string(raw)
	}
	r.memoMu.Lock()
	if cached, ok := r.commands[memoKey]; ok {
		r.memoMu.Unlock()
		return cached.file, cached.dir
	}
	r.memoMu.Unlock()
	file, dir := graders.CommandScriptInfo(baseDir, workspace, args)
	r.memoMu.Lock()
	if r.commands == nil {
		r.commands = map[string]commandHash{}
	}
	r.commands[memoKey] = commandHash{file: file, dir: dir}
	r.memoMu.Unlock()
	return file, dir
}

func expectedTrajectory(c core.CaseSpec) any {
	turns := c.CaseTurns()
	perTurn := make([]any, 0, len(turns))
	for _, turn := range turns {
		perTurn = append(perTurn, turn.Trajectory)
	}
	if len(c.Trajectory) == 0 && len(turns) == 1 && len(turns[0].Trajectory) == 0 {
		return nil
	}
	return map[string]any{"case": c.Trajectory, "turns": perTurn}
}

func commandCaseSummary(c core.CaseSpec) any {
	turns := c.CaseTurns()
	normalizedTurns := make([]any, 0, len(turns))
	for _, turn := range turns {
		normalizedTurns = append(normalizedTurns, map[string]any{
			"input": turn.Input, "expected": turn.Expected, "trajectory": turn.Trajectory,
		})
	}
	return map[string]any{
		"id": c.ID, "system": c.System, "turns": normalizedTurns, "setup": c.Setup,
		"expected": c.Expected, "trajectory": c.Trajectory, "tags": c.Tags, "metadata": c.Metadata,
	}
}

func sessionTreeHashes(records []session.Record) (string, string) {
	var initial, final string
	seen := false
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceSnapshot {
			continue
		}
		tree, _ := rec.Attrs[session.AttrWorkspaceTree].(string)
		if tree == "" {
			continue
		}
		if !seen {
			initial = tree
			seen = true
		}
		final = tree
	}
	return initial, final
}

func statusFromScores(scores []core.Score) core.Status {
	if len(scores) == 0 {
		return core.StatusError
	}
	allSkipped, anyError, anyFail := true, false, false
	for _, s := range scores {
		if s.Status != "skipped" && s.Status != "pending" {
			allSkipped = false
		}
		if s.Status == "error" {
			anyError = true
		}
		if s.Status == "skipped" || s.Status == "pending" {
			continue
		}
		if s.Label == "fail" || (s.Label == "" && s.Value < 0.5) {
			anyFail = true
		}
	}
	switch {
	case anyError:
		return core.StatusError
	case allSkipped:
		return core.StatusSkipped
	case anyFail:
		return core.StatusFailed
	}
	return core.StatusPassed
}
func (r *Runner) effectiveAgent(agent *config.Agent) *config.Agent {
	if agent == nil || r.opts.MaxSteps <= 0 || !strings.EqualFold(strings.TrimSpace(agent.Driver), "builtin") {
		return agent
	}
	clone := *agent
	clone.Limits.MaxSteps = r.opts.MaxSteps
	return &clone
}
func lastToolCallName(records []session.Record) string {
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].Type != session.TypeToolCall {
			continue
		}
		if name, _ := records[i].Attrs["gen_ai.tool.name"].(string); strings.TrimSpace(name) != "" {
			return name
		}
	}
	return ""
}
func timeoutFor(agent *config.Agent) time.Duration {
	if agent == nil || agent.Limits.TimeoutS <= 0 {
		return 0
	}
	return time.Duration(agent.Limits.TimeoutS) * time.Second
}
func safeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "case"
	}
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}
func limit(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n...[truncated]"
}
func restoreLatestTree(sess *session.Session, ws string) error {
	records, err := sess.Records()
	if err != nil {
		return err
	}
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].Type != session.TypeWorkspaceSnapshot {
			continue
		}
		if tree, _ := records[i].Attrs[session.AttrWorkspaceTree].(string); tree != "" {
			return sess.Workspace.Restore(tree, ws)
		}
	}
	return nil
}
