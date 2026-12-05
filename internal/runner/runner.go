package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/agore-dev/agore-eval/internal/agentsession"
	"github.com/agore-dev/agore-eval/internal/answer"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/drivers"
	"github.com/agore-dev/agore-eval/internal/graders"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/planes/mcpgateway"
	"github.com/agore-dev/agore-eval/internal/planes/sandbox"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
	"github.com/agore-dev/agore-eval/internal/trajectory"
)

type Options struct {
	Loaded        *config.Loaded
	Store         *store.Store
	Catalog       *models.Catalog
	Concurrency   int
	Trials        int
	Filter        *regexp.Regexp
	Limit         int
	Replay        *Replay
	KeepWorkspace bool
	WorkspaceRoot string
	Progress      func(core.Result)
	// OnPlan, when set, is called once with the total number of jobs after
	// the plan is expanded and before any result runs.
	OnPlan func(total int)
}

// Replay supplies recorded results keyed by case, cell, and trial. It is used
// to re-score a run without executing the agent again.
type Replay struct {
	Results  map[string]core.Result
	Sessions map[string]*session.Session
	RunDir   string
}

// ReplayKey identifies one recorded Case × Cell × Trial.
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
		if sess := r.Sessions[rec.SessionID]; sess != nil {
			return sess, nil
		}
	}
	if r.RunDir == "" || rec.SessionPath == "" {
		return nil, fmt.Errorf("replay session %q is not available", rec.SessionID)
	}
	return session.Open(filepath.Join(r.RunDir, rec.SessionPath))
}

type Runner struct {
	ld      *config.Loaded
	store   *store.Store
	catalog *models.Catalog
	opts    Options

	bench    *config.Benchmark
	run      *core.Run
	modelMap map[string]*models.Resolved

	mcpMu  sync.Mutex
	mcpRun map[string]*mcpgateway.Endpoint
}

func Run(ctx context.Context, opts Options) (*core.Run, []core.Result, error) {
	if opts.Loaded == nil {
		return nil, nil, fmt.Errorf("runner: loaded evaluation is required")
	}
	if opts.Store == nil {
		return nil, nil, fmt.Errorf("runner: store is required")
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = defaultConcurrency()
	}
	r := &Runner{
		ld:       opts.Loaded,
		store:    opts.Store,
		catalog:  opts.Catalog,
		opts:     opts,
		modelMap: map[string]*models.Resolved{},
		mcpRun:   map[string]*mcpgateway.Endpoint{},
	}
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
	r.bench = r.ld.Benchmark()
	if r.bench == nil {
		return fmt.Errorf("benchmark %q is not defined", r.ld.Evaluation.Base.Benchmark)
	}
	cells, err := r.ld.Plan()
	if err != nil {
		return err
	}
	for _, cell := range cells {
		if cell.Model == "" {
			continue
		}
		if _, ok := r.modelMap[cell.Model]; ok {
			continue
		}
		resolved, err := r.resolveModel(cell.Model)
		if err != nil {
			return err
		}
		r.modelMap[cell.Model] = resolved
	}
	trials := r.ld.Evaluation.Trials
	if r.opts.Trials > 0 {
		trials = r.opts.Trials
	}
	if trials < 1 {
		return fmt.Errorf("trials must be >= 1")
	}
	r.run = &core.Run{
		ID:          core.NewID("run"),
		Evaluation:  r.ld.Evaluation.Metadata.Name,
		Version:     r.ld.Evaluation.Metadata.Version,
		Description: r.ld.Evaluation.Metadata.Description,
		ConfigHash:  r.ld.Hash,
		Source:      r.ld.Evaluation.SourcePath,
		Metrics:     append([]string(nil), r.bench.Metrics...),
		StartedAt:   store.Now().UTC(),
		Cells:       cells,
		Trials:      trials,
		ResultsFile: store.ResultsFile,
	}
	return nil
}

func (r *Runner) resolveModel(name string) (*models.Resolved, error) {
	def := r.ld.Models[name]
	if def == nil {
		return nil, fmt.Errorf("model %q is not defined", name)
	}
	if strings.EqualFold(def.Protocol, "mock") {
		return &models.Resolved{Provider: "mock", ID: "mock", Protocol: "mock", Name: "mock", Params: models.Params{Temperature: def.Params.Temperature, MaxTokens: def.Params.MaxTokens}}, nil
	}
	spec := models.Spec{
		Ref:       def.Ref,
		Provider:  def.Provider,
		ID:        def.ID,
		BaseURL:   def.BaseURL,
		Protocol:  def.Protocol,
		APIKeyEnv: def.APIKeyEnv,
		Headers:   def.Headers,
		Params:    models.Params{Temperature: def.Params.Temperature, MaxTokens: def.Params.MaxTokens},
		Limits:    models.Limits{Context: def.Limits.Context, Output: def.Limits.Output},
		Cost:      models.Cost{Input: def.Cost.Input, Output: def.Cost.Output},
	}
	var provider *models.ProviderSpec
	if def.Provider != "" {
		if p := r.ld.Providers[def.Provider]; p != nil {
			provider = &models.ProviderSpec{
				Ref:       p.Ref,
				Protocol:  p.Protocol,
				BaseURL:   p.BaseURL,
				APIKeyEnv: p.APIKeyEnv,
				Headers:   p.Headers,
			}
		}
	}
	resolved, err := r.catalog.Resolve(spec, provider)
	if err != nil {
		return nil, fmt.Errorf("model %q: %w", name, err)
	}
	return resolved, nil
}

type job struct {
	cell    core.Cell
	cse     core.CaseSpec
	trial   int
	ordinal int
}

func (r *Runner) execute(ctx context.Context) (*core.Run, []core.Result, error) {
	cases, err := r.ld.BenchmarkCases(ctx)
	if err != nil {
		return nil, nil, err
	}
	cases = filterCases(cases, r.opts.Filter)
	if r.opts.Limit > 0 && len(cases) > r.opts.Limit {
		cases = cases[:r.opts.Limit]
	}
	if len(cases) == 0 {
		return nil, nil, fmt.Errorf("benchmark %q has no cases after filtering", r.bench.Metadata.Name)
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
	// Persist the cases actually executed this run (after filter/limit) so the run directory is self-contained:
	// report mode can render expected trajectory / turns / tags without the original benchmark.
	if b, err := json.MarshalIndent(cases, "", "  "); err == nil {
		_, _ = r.store.WriteFile(r.run, "cases.json", b)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		results  = make([]core.Result, 0, len(jobs))
		fatalErr error
	)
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
				if err := r.store.Append(r.run, result); err != nil {
					mu.Lock()
					if fatalErr == nil {
						fatalErr = err
					}
					mu.Unlock()
					cancel()
					return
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

func filterCases(cases []core.CaseSpec, filter *regexp.Regexp) []core.CaseSpec {
	if filter == nil {
		return cases
	}
	out := make([]core.CaseSpec, 0, len(cases))
	for _, c := range cases {
		hay := c.ID + " " + strings.Join(c.Tags, " ")
		if filter.MatchString(hay) {
			out = append(out, c)
		}
	}
	return out
}

func (r *Runner) runOne(ctx context.Context, j job) (*core.Result, error) {
	start := store.Now().UTC()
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
	result := &core.Result{
		ID:        fmt.Sprintf("%s-%05d", r.run.ID, j.ordinal),
		RunID:     r.run.ID,
		CaseID:    j.cse.ID,
		Cell:      j.cell,
		Trial:     j.trial,
		Status:    core.StatusRunning,
		StartedAt: start,
		Input:     limit(firstInput, 2<<20),
	}
	root := r.opts.WorkspaceRoot
	if root == "" {
		root = os.TempDir()
	}
	ws, cleanup, err := sandbox.PrepareWorkspace(root, j.cse.Workspace, r.run.ID, safeName(j.cse.ID)+fmt.Sprintf("-%d", j.trial))
	if err != nil {
		result.Status = core.StatusError
		result.Error = err.Error()
		result.FinishedAt = store.Now().UTC()
		return result, nil
	}
	if !r.opts.KeepWorkspace {
		defer cleanup()
	} else {
		result.Artifacts = append(result.Artifacts, core.Artifact{Path: ws, Kind: "workspace"})
	}

	protocol := "model"
	if j.cell.Agent != "" && r.ld.Agents[j.cell.Agent] != nil {
		protocol = r.ld.Agents[j.cell.Agent].Driver.Kind()
	}
	var sess *session.Session
	var initialTree string
	if replaying {
		sess, err = r.opts.Replay.SessionFor(replayRec)
		if err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		result.SessionID = replayRec.SessionID
		result.SessionPath = replayRec.SessionPath
		if !filepath.IsAbs(result.SessionPath) {
			result.SessionPath = filepath.Join(r.opts.Replay.RunDir, result.SessionPath)
		}
		if err := restoreLatestTree(sess, ws); err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
	} else {
		sess, err = session.Create(filepath.Join(r.store.RunDir(r.run.ID), "sessions", safeName(result.ID)), session.Manifest{
			SessionID:       result.ID,
			Protocol:        protocol,
			ProtocolVersion: "1",
			Semconv:         "gen-ai/1.42",
			ConfigHash:      r.run.ConfigHash,
		})
		if err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		result.SessionID = sess.Manifest.SessionID
		result.SessionPath = filepath.Join("sessions", safeName(result.ID))
		initialTree, err = sess.Workspace.Snapshot(ws)
		if err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		startAttrs := map[string]any{
			"gen_ai.agent.name":    j.cell.Agent,
			"gen_ai.request.model": j.cell.Model,
		}
		if _, err := sess.Append(session.Record{Type: session.TypeSessionStart, Turn: 0, Attrs: startAttrs}); err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		if _, err := sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{
			session.AttrWorkspaceTree: initialTree,
		}}); err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
	}
	defer sess.Close()

	agent, driver, modelTarget, err := r.target(j.cell)
	if err != nil {
		result.Status = core.StatusError
		result.Error = err.Error()
		result.FinishedAt = store.Now().UTC()
		return result, nil
	}

	skillDir := ""
	if j.cell.Skill != "" && j.cell.Skill != config.SkillNone {
		skill := r.ld.Skills[j.cell.Skill]
		if skill == nil {
			result.Status = core.StatusError
			result.Error = fmt.Sprintf("skill %q is not defined", j.cell.Skill)
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		if agent == nil || agent.Skills == nil {
			result.Status = core.StatusError
			result.Error = fmt.Sprintf("agent %q has no skills.install/skills.env", j.cell.Agent)
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		skillDir, err = sandbox.InstallSkill(ws, skill.Path, agent.Skills.Install, j.cell.Skill)
		if err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
	}

	var (
		mcpEndpoint *mcpgateway.Endpoint
		mcpURL      string
		mcpConfig   string
		mcpRunScope bool
	)
	if j.cell.MCP != "" && j.cell.MCP != config.MCPNone {
		mcpEndpoint, mcpURL, mcpConfig, mcpRunScope, err = r.startMCP(j, ws, sess, result.ID, agent)
		if err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		defer r.releaseMCP(mcpEndpoint, result.ID, mcpRunScope)
	}

	data := r.templateData(j, ws, skillDir)
	data.SessionID = result.ID
	data.MCP.Name = j.cell.MCP
	data.MCP.URL = mcpURL
	data.MCP.ConfigPath = mcpConfig
	command, err := renderCommand(agent, data)
	if err != nil {
		result.Status = core.StatusError
		result.Error = err.Error()
		result.FinishedAt = store.Now().UTC()
		return result, nil
	}
	env, err := r.buildEnv(agent, modelTarget, data, skillDir, j)
	if err != nil {
		result.Status = core.StatusError
		result.Error = err.Error()
		result.FinishedAt = store.Now().UTC()
		return result, nil
	}
	caseCtx := ctx
	if timeout := timeoutFor(agent); timeout > 0 {
		var cancel context.CancelFunc
		caseCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	if !replaying {
		if err := runCaseSetup(caseCtx, ws, j.cse.Setup, env); err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
	}

	var out *core.Outcome
	var runErr error
	if replaying {
		out = &core.Outcome{
			Final:     replayRec.Final,
			Usage:     replayRec.Usage,
			Error:     replayRec.Error,
			SessionID: replayRec.SessionID,
		}
	} else {
		var mock []config.MockStep
		if def := r.ld.Models[j.cell.Model]; def != nil {
			mock = def.Mock
		}
		session, err := agentsession.Open(agentsession.Input{
			RunID:       r.run.ID,
			ResultID:    result.ID,
			Case:        j.cse,
			Workspace:   ws,
			Agent:       agent,
			Driver:      driver,
			Model:       r.modelMap[j.cell.Model],
			ModelTarget: modelTarget,
			ModelName:   j.cell.Model,
			Mock:        mock,
			SkillDir:    skillDir,
			SkillName:   j.cell.Skill,
			Cell:        j.cell,
			Benchmark:   r.bench.Metadata.Name,
			Timeout:     timeoutFor(agent),
			Command:     command,
			Env:         env,
			Session:     sess,
			Record:      func(rec session.Record) { _, _ = sess.Append(rec) },
			Template:    data,
			MCP:         mcpEndpoint,
			MCPURL:      mcpURL,
			MCPName:     j.cell.MCP,
		})
		if err != nil {
			result.Status = core.StatusError
			result.Error = err.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		out, runErr = session.Run(caseCtx)
	}
	if out == nil {
		out = &core.Outcome{}
	}
	if runErr != nil {
		out.Error = runErr.Error()
	}
	result.Final = limit(out.Final, 2<<20)
	result.Usage = out.Usage
	result.Error = out.Error
	if out.SessionID != "" {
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

	if out.Error == "" {
		records, recErr := sess.Records()
		if recErr != nil {
			result.Status = core.StatusError
			result.Error = recErr.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		scores, gradeErr := r.grade(ctx, j, result, data, records)
		if gradeErr != nil {
			result.Status = core.StatusError
			result.Error = gradeErr.Error()
			result.FinishedAt = store.Now().UTC()
			return result, nil
		}
		result.Scores = scores
		for _, s := range scores {
			result.Usage.CostUSD += s.CostUSD
		}
		result.Status = statusFromScores(scores)
		if result.Status == core.StatusError && result.Error == "" {
			result.Error = "one or more scorers failed to run"
		}
	} else {
		result.Status = core.StatusError
	}

	if agent != nil {
		if agent.Limits.MaxUSD > 0 && result.Usage.CostUSD > agent.Limits.MaxUSD {
			result.Status = core.StatusError
			result.Error = fmt.Sprintf("agent max_usd exceeded: %.6f > %.6f", result.Usage.CostUSD, agent.Limits.MaxUSD)
		}
		if agent.Limits.MaxSteps > 0 && result.Usage.Steps > agent.Limits.MaxSteps {
			result.Status = core.StatusError
			result.Error = fmt.Sprintf("agent max_steps exceeded: %d > %d", result.Usage.Steps, agent.Limits.MaxSteps)
		}
	}
	if !replaying {
		finalTree, snapErr := sess.Workspace.Snapshot(ws)
		if snapErr == nil {
			_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: len(turns), Attrs: map[string]any{
				session.AttrWorkspaceTree: finalTree,
			}})
			if changes, diffErr := sess.Workspace.Diff(initialTree, finalTree); diffErr == nil {
				for _, change := range changes {
					_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceChange, Turn: len(turns), Attrs: session.ChangeAttrs(change)})
				}
			}
		}
	}

	result.FinishedAt = store.Now().UTC()
	return result, nil
}

func (r *Runner) startMCP(j job, workspace string, sess *session.Session, sessionID string, agent *config.Agent) (*mcpgateway.Endpoint, string, string, bool, error) {
	if agent == nil {
		return nil, "", "", false, fmt.Errorf("mcp %q requires an agent", j.cell.MCP)
	}
	def := r.ld.MCPs[j.cell.MCP]
	if def == nil {
		return nil, "", "", false, fmt.Errorf("mcp %q is not defined", j.cell.MCP)
	}
	cfg := mcpgateway.Config{
		Name:      j.cell.MCP,
		Command:   def.Command,
		Env:       def.Env,
		URL:       def.URL,
		Headers:   def.Headers,
		Lifecycle: def.Lifecycle,
		Workspace: workspace,
	}
	runScoped := strings.EqualFold(strings.TrimSpace(def.Lifecycle), "run")
	var (
		ep  *mcpgateway.Endpoint
		err error
	)
	if runScoped {
		r.mcpMu.Lock()
		ep = r.mcpRun[j.cell.MCP]
		if ep == nil {
			ep, err = mcpgateway.Start(cfg)
			if err == nil {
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
		ep, err = mcpgateway.Start(cfg)
		if err != nil {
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
	for name, ep := range r.mcpRun {
		_ = ep.Close()
		delete(r.mcpRun, name)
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
	doc := map[string]any{
		"mcpServers": map[string]any{
			name: map[string]any{"type": "http", "url": endpointURL},
		},
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", fmt.Errorf("mcp config: %w", err)
	}
	body = append(body, '\n')
	if err := os.WriteFile(path, body, 0o644); err != nil {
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
		if agent.Driver.Kind() != "builtin" {
			driver, err := drivers.New(agent.Driver.Kind())
			if err != nil {
				return nil, nil, nil, err
			}
			return agent, driver, r.modelTarget(cell.Model, agent), nil
		}
		if cell.Model == "" {
			return nil, nil, nil, fmt.Errorf("agent %q: builtin driver requires a model", cell.Agent)
		}
		return agent, nil, r.modelTarget(cell.Model, agent), nil
	}
	driver, err := drivers.New("model")
	if err != nil {
		return nil, nil, nil, err
	}
	target := r.modelTarget(cell.Model, nil)
	if target == nil {
		return nil, nil, nil, fmt.Errorf("model axis requires a model")
	}
	return nil, driver, target, nil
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
	// Model params win. For a non-mock model driven by an agent, fall back to
	// the legacy driver.temperature when params.temperature is unset. A direct
	// model-axis cell has no agent, so this fallback does not apply there.
	temperature := m.Params.Temperature
	if temperature == nil && agent != nil && !strings.EqualFold(m.Protocol, "mock") {
		temperature = agent.Driver.Temperature
	}
	return &drivers.ModelTarget{
		Provider:    m.Provider,
		ID:          m.ID,
		Ref:         m.String(),
		Protocol:    m.Protocol,
		BaseURL:     m.BaseURL,
		APIKey:      drivers.APIKeyFromEnv(m.APIKeyEnv),
		APIKeyEnv:   m.APIKeyEnv,
		Headers:     m.Headers,
		Context:     m.Limits.Context,
		Output:      output,
		Temperature: temperature,
		CostInput:   m.Cost.Input,
		CostOut:     m.Cost.Output,
	}
}

func (r *Runner) templateData(j job, ws, skillDir string) config.TemplateData {
	data := config.TemplateData{
		Case:      j.cse,
		Workspace: ws,
		Cell:      j.cell,
		Benchmark: struct{ Name string }{r.bench.Metadata.Name},
		Env:       config.Environment(),
	}
	data.Run.ID = r.run.ID
	data.Agent.Name = j.cell.Agent
	data.Skill.Name = j.cell.Skill
	data.Skill.Dir = skillDir
	if m := r.modelMap[j.cell.Model]; m != nil {
		data.Model.Provider = m.Provider
		data.Model.ID = m.ID
		data.Model.Ref = j.cell.Model
		data.Model.Protocol = m.Protocol
		data.Model.BaseURL = m.BaseURL
		data.Model.APIKey = drivers.APIKeyFromEnv(m.APIKeyEnv)
		data.Model.APIKeyEnv = m.APIKeyEnv
		data.Model.Context = m.Limits.Context
		data.Model.Output = m.Limits.Output
	}
	return data
}

func renderCommand(agent *config.Agent, data config.TemplateData) ([]string, error) {
	if agent == nil {
		return nil, nil
	}
	cmd, err := config.RenderSlice(agent.Driver.Command, data)
	if err != nil {
		return nil, fmt.Errorf("render driver.command: %w", err)
	}
	return cmd, nil
}

func (r *Runner) buildEnv(agent *config.Agent, model *drivers.ModelTarget, data config.TemplateData, skillDir string, j job) (map[string]string, error) {
	env := map[string]string{
		"AGORE_EVAL_RUN_ID":    r.run.ID,
		"AGORE_EVAL_CASE_ID":   j.cse.ID,
		"AGORE_EVAL_CELL":      j.cell.Label(),
		"AGORE_EVAL_WORKSPACE": data.Workspace,
	}
	if model != nil {
		env["AGORE_EVAL_MODEL"] = model.Ref
		env["AGORE_EVAL_MODEL_PROVIDER"] = model.Provider
		env["AGORE_EVAL_MODEL_ID"] = model.ID
		env["AGORE_EVAL_MODEL_PROTOCOL"] = model.Protocol
		env["AGORE_EVAL_MODEL_BASE_URL"] = model.BaseURL
		env["AGORE_EVAL_MODEL_API_KEY_ENV"] = model.APIKeyEnv
		if model.APIKey != "" {
			env["AGORE_EVAL_MODEL_API_KEY"] = model.APIKey
		}
	}
	if skillDir != "" {
		env["AGORE_EVAL_SKILL"] = j.cell.Skill
		env["AGORE_EVAL_SKILL_DIR"] = skillDir
	}
	if data.MCP.Name != "" {
		env["AGORE_EVAL_MCP"] = data.MCP.Name
		env["AGORE_EVAL_MCP_URL"] = data.MCP.URL
		env["AGORE_EVAL_MCP_CONFIG"] = data.MCP.ConfigPath
	}
	if agent != nil {
		if skillDir != "" && agent.Skills != nil && agent.Skills.Env != "" {
			env[agent.Skills.Env] = skillDir
		}
		if data.MCP.ConfigPath != "" && agent.MCP != nil && agent.MCP.Env != "" {
			env[agent.MCP.Env] = data.MCP.ConfigPath
		}
		for k, v := range agent.Driver.Env {
			rendered, err := config.Render(v, data)
			if err != nil {
				return nil, fmt.Errorf("render driver.env.%s: %w", k, err)
			}
			env[k] = rendered
		}
	}
	return env, nil
}

func (r *Runner) grade(ctx context.Context, j job, result *core.Result, data config.TemplateData, records []session.Record) ([]core.Score, error) {
	specs := make([]core.GraderSpec, 0, len(r.bench.Scorers))
	for _, spec := range r.bench.Scorers {
		args, err := config.RenderValue(spec.Args, data)
		if err != nil {
			return nil, fmt.Errorf("render scorer %q: %w", spec.Ref, err)
		}
		m, _ := args.(map[string]any)
		specs = append(specs, core.GraderSpec{ID: spec.ID, Ref: spec.Ref, Args: m})
	}
	gc := &core.GradeContext{
		Case:       j.cse,
		Result:     result,
		Final:      result.Final,
		Trajectory: trajectory.Build(records),
		Records:    records,
		Workspace:  data.Workspace,
		BaseDir:    r.bench.SourceDir,
		CacheDir:   filepath.Join(r.store.Dir, ".cache", "judge"),
		Artifacts:  result.Artifacts,
		Usage:      result.Usage,
		Pricing:    r.catalog,
		Judge:      drivers.NewJudge(r.catalog),
	}
	return graders.RunSpecs(ctx, specs, gc)
}

func statusFromScores(scores []core.Score) core.Status {
	if len(scores) == 0 {
		return core.StatusError
	}
	allSkipped := true
	anyError := false
	anyFail := false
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
	default:
		return core.StatusPassed
	}
}

func timeoutFor(agent *config.Agent) time.Duration {
	if agent == nil {
		return 0
	}
	if agent.Limits.TimeoutS > 0 {
		return time.Duration(agent.Limits.TimeoutS) * time.Second
	}
	if agent.Limits.WallClockS > 0 {
		return time.Duration(agent.Limits.WallClockS) * time.Second
	}
	return 0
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
		rec := records[i]
		if rec.Type != session.TypeWorkspaceSnapshot {
			continue
		}
		tree, _ := rec.Attrs[session.AttrWorkspaceTree].(string)
		if tree == "" {
			continue
		}
		return sess.Workspace.Restore(tree, ws)
	}
	return nil
}
