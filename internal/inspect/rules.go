package inspect

// Rule describes one stable validation rule. The IDs are part of the public
// JSON and SARIF contract, so they must not change casually.
type Rule struct {
	ID               string
	Name             string
	ShortDescription string
	FullDescription  string
	HelpURI          string
	Level            Severity
}

const helpBase = "https://github.com/agore-dev/agore-eval"

var rules = map[string]Rule{
	"config.read": {
		ID: "config.read", Name: "ReadEvaluation", Level: SeverityError,
		ShortDescription: "Read the Evaluation file",
		FullDescription:  "The Evaluation file must exist and be readable.",
		HelpURI:          helpBase + "#inspect",
	},
	"config.parse": {
		ID: "config.parse", Name: "ParseEvaluationYAML", Level: SeverityError,
		ShortDescription: "Parse the Evaluation YAML",
		FullDescription:  "The Evaluation file must be valid YAML with known fields.",
		HelpURI:          helpBase + "#inspect",
	},
	"config.load": {
		ID: "config.load", Name: "LoadDefinitions", Level: SeverityError,
		ShortDescription: "Load referenced definition files",
		FullDescription:  "Agents, providers, models, skills, and benchmarks referenced by the Evaluation must load.",
		HelpURI:          helpBase + "#inspect",
	},
	"eval.schema": {
		ID: "eval.schema", Name: "ValidateEvaluation", Level: SeverityError,
		ShortDescription: "Validate the Evaluation schema",
		FullDescription:  "API version, kind, metadata, axes, references, and execution rules must be valid.",
		HelpURI:          helpBase + "#inspect",
	},
	"config.hash": {
		ID: "config.hash", Name: "ComputeConfigHash", Level: SeverityError,
		ShortDescription: "Compute the configuration hash",
		FullDescription:  "The resolved configuration must be hashable for reproducibility.",
		HelpURI:          helpBase + "#inspect",
	},
	"eval.axes": {
		ID: "eval.axes", Name: "PlanMatrix", Level: SeverityError,
		ShortDescription: "Expand the Evaluation matrix",
		FullDescription:  "Base and matrix axes must expand into at least one executable cell.",
		HelpURI:          helpBase + "#inspect",
	},
	"benchmark.cases": {
		ID: "benchmark.cases", Name: "ExpandBenchmarkCases", Level: SeverityError,
		ShortDescription: "Expand benchmark cases",
		FullDescription:  "Local cases and dataset-backed cases must expand into a runnable case set.",
		HelpURI:          helpBase + "#inspect",
	},
	"benchmark.lock": {
		ID: "benchmark.lock", Name: "CheckBenchmarkLock", Level: SeverityWarning,
		ShortDescription: "Check the benchmark lock",
		FullDescription:  "A benchmark with external data should pin its data and local files with benchmark.lock.json.",
		HelpURI:          helpBase + "#inspect",
	},
	"catalog.models": {
		ID: "catalog.models", Name: "LoadModelCatalog", Level: SeverityError,
		ShortDescription: "Load the models.dev catalog",
		FullDescription:  "Models that reference models.dev need a catalog to resolve provider and protocol metadata.",
		HelpURI:          helpBase + "#inspect",
	},
	"model.resolve": {
		ID: "model.resolve", Name: "ResolveModel", Level: SeverityError,
		ShortDescription: "Resolve model definitions",
		FullDescription:  "Every model axis value must resolve to a provider, protocol, and model ID.",
		HelpURI:          helpBase + "#inspect",
	},
}

// RuleFor returns the catalog entry for id, or a stable fallback rule.
func RuleFor(id string) Rule {
	if r, ok := rules[id]; ok {
		return r
	}
	return Rule{
		ID: id, Name: id, Level: SeverityError,
		ShortDescription: id,
		FullDescription:  id,
		HelpURI:          helpBase + "#inspect",
	}
}
