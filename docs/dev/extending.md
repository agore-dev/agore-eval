# Extending

> Contributor engineering docs. The user-facing documentation lives at [eval.agore.dev](https://eval.agore.dev/en/docs); these pages describe the repository itself.

Use this guide when extending `agore-eval` with a new Agent execution driver (`internal/drivers`) or a new built-in scorer (`internal/graders`).

## Adding a built-in Driver

Using a minimal `echo` driver as an example, adding a driver takes three steps: implement the interface, register & allowlist it, and add end-to-end and unit tests.

### 1. Implement `Driver` in `internal/drivers`

The `Driver` interface has two methods: `Name() string` and `Run(ctx context.Context, rc *Context) (*core.Outcome, error)`:

```go
package drivers

import (
	"context"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

type Echo struct{}

func (Echo) Name() string { return "echo" }

func (Echo) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	start := time.Now()
	return &core.Outcome{
		Final: rc.Case.Input,
		Usage: core.Usage{LatencyMS: time.Since(start).Milliseconds()},
	}, nil
}
```

Follow three rules:

- Write only inside the job workspace (`rc.Command` and `rc.Env` are pre-rendered by `runner`; use `MergeEnv` for subprocess env and `internal/planes/llmproxy` for model recording).
- Put subject failures (non-zero exit, timeouts, upstream API errors) into `Outcome.Error`; return a Go `error` only for harness failures.
- Record session events via package-internal helpers `rc.record(rec)` or `rc.recordPayload(rec, payload)`.

### 2. Register in `drivers.New` and allowlist in config

Add a branch in `internal/drivers/driver.go` (`drivers.New`):

```go
case "echo":
	return Echo{}, nil
```

Allowlist the new `driver` value in `internal/config/load.go` (`validateAgent`; otherwise `./dx inspect` fails with `unsupported driver`. Multi-turn cases currently accept only `builtin` and `cli`):

```go
switch kind {
case "builtin", "cli", "echo":
```

### 3. Verify end-to-end and add unit tests

Create a temporary folder with minimal `agent.yaml` (`driver: echo`), `benchmark.yaml` (`exact: hello`), and `eval.yaml` (`agents` / `benchmark` / `base`), then run:

```bash
./dx inspect tmp-driver-check/eval.yaml
./dx eval eval tmp-driver-check/eval.yaml
rm -rf tmp-driver-check
```

Add unit tests in `internal/drivers` and run `./dx test ./internal/drivers && ./dx check`:

```go
func TestEcho(t *testing.T) {
	got, err := (Echo{}).Run(context.Background(), &Context{
		Case: core.CaseSpec{Input: "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Final != "hello" {
		t.Fatalf("final = %q", got.Final)
	}
}
```

---

## Adding a built-in Scorer

When an external `command` script is not enough, add a built-in scorer in `internal/graders`.

### 1. Register name and required argument validation

Add your `ref` to `known` and validate required arguments in `ValidateSpec` (`internal/graders/validate.go`):

```go
var known = map[string]struct{}{
	// ...
	"my_scorer": {},
}

// inside ValidateSpec
case "my_scorer":
	return require("value")
```

### 2. Implement the scoring branch in `Builtin.Grade`

Add your branch in `internal/graders/graders.go`:

```go
case "my_scorer":
	want := argString(b.Args, "value")
	pass = strings.TrimSpace(graderText(gc)) == strings.TrimSpace(want)
	rationale = "answer == " + want
```

- `graderText(gc)` reads extracted `gc.Result.Answer` first and falls back to `gc.Final`.
- `gc` also exposes `Case`, `Usage`, `Workspace`, `BaseDir`, `Records`, `Pricing`, and `Trajectory`.
- The base `core.Score` initializes `Status: "scored"` and `Confidence: 1`: set `Value = 1, Label = "pass"` on pass, `Label = "fail"` on fail, return Go `error` on runtime errors, or set both `Status` and `Label` to `skipped` when preconditions are missing.

### 3. Update `Kind` and `Dimensions` if needed

Programmatic `correctness` scorers use the `default` branches with no changes. Update `Builtin.Kind()` or `Builtin.Dimensions()` only for `trajectory`, `quality`, or LLM-backed scorers.

### 4. Add tests and update docs

Add validation, pass/fail, and classification tests in `internal/graders/graders_test.go`:

```go
func TestMyScorer(t *testing.T) {
	if err := ValidateSpec(core.GraderSpec{Ref: "my_scorer"}); err == nil {
		t.Fatal("missing value should fail validation")
	}
	cases := []struct {
		final string
		value float64
		label string
	}{
		{"hello", 1, "pass"},
		{"bye", 0, "fail"},
	}
	for _, tc := range cases {
		g := Builtin{Ref: "my_scorer", Args: map[string]any{"value": "hello"}}
		s, err := g.Grade(context.Background(), &core.GradeContext{Final: tc.final})
		if err != nil {
			t.Fatal(err)
		}
		if s.Value != tc.value || s.Label != tc.label {
			t.Fatalf("final %q: score = %+v", tc.final, s)
		}
		if s.Kind != string(core.GraderProgrammatic) || s.Dimension != "correctness" {
			t.Fatalf("final %q: kind/dimension = %s/%s", tc.final, s.Kind, s.Dimension)
		}
	}
}
```

Run `./dx test ./internal/graders && ./dx check`, and document the new `ref`, parameters, and semantics in [Drivers, scorers & metrics](https://eval.agore.dev/en/docs/reference/drivers-and-scorers).
