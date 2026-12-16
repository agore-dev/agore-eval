package inspect

type Rule struct {
	ID               string
	Name             string
	ShortDescription string
	FullDescription  string
	HelpURI          string
	Level            Severity
}

const helpBase = "https://eval.agore.dev/docs/inspect"

var rules = map[string]Rule{
	"config.read":     {ID: "config.read", Name: "ReadEvaluation", Level: SeverityError, ShortDescription: "Read the evaluation file", FullDescription: "The evaluation file must exist and be readable.", HelpURI: helpBase},
	"config.parse":    {ID: "config.parse", Name: "ParseEvaluationYAML", Level: SeverityError, ShortDescription: "Parse the evaluation YAML", FullDescription: "The evaluation file must be valid YAML with known fields.", HelpURI: helpBase},
	"config.load":     {ID: "config.load", Name: "LoadDefinitions", Level: SeverityError, ShortDescription: "Load referenced definition files", FullDescription: "Agents, models, skills, MCPs, and benchmarks must load.", HelpURI: helpBase},
	"eval.schema":     {ID: "eval.schema", Name: "ValidateEvaluation", Level: SeverityError, ShortDescription: "Validate the evaluation schema", FullDescription: "Names, axes, references, and execution rules must be valid.", HelpURI: helpBase},
	"config.hash":     {ID: "config.hash", Name: "ComputeConfigHash", Level: SeverityError, ShortDescription: "Compute the configuration hash", FullDescription: "The resolved configuration must be hashable for reproducibility.", HelpURI: helpBase},
	"eval.axes":       {ID: "eval.axes", Name: "PlanMatrix", Level: SeverityError, ShortDescription: "Expand the evaluation matrix", FullDescription: "Base and matrix axes must expand into executable cells.", HelpURI: helpBase},
	"benchmark.cases": {ID: "benchmark.cases", Name: "ExpandBenchmarkCases", Level: SeverityError, ShortDescription: "Expand benchmark cases", FullDescription: "Local cases and dataset-backed cases must expand into a runnable case set.", HelpURI: helpBase},
	"benchmark.lock":  {ID: "benchmark.lock", Name: "CheckBenchmarkLock", Level: SeverityWarning, ShortDescription: "Check the benchmark lock", FullDescription: "A benchmark with external data should pin its data and local files with benchmark.lock.json.", HelpURI: helpBase},
	"catalog.models":  {ID: "catalog.models", Name: "LoadModelCatalog", Level: SeverityError, ShortDescription: "Load the models.dev catalog", FullDescription: "Models referencing models.dev need a catalog to resolve metadata.", HelpURI: helpBase},
	"model.resolve":   {ID: "model.resolve", Name: "ResolveModel", Level: SeverityError, ShortDescription: "Resolve model definitions", FullDescription: "Every model axis value must resolve to a provider, protocol, and model ID.", HelpURI: helpBase},
}

func RuleFor(id string) Rule {
	if r, ok := rules[id]; ok { return r }
	return Rule{ID: id, Name: id, Level: SeverityError, ShortDescription: id, FullDescription: id, HelpURI: helpBase}
}
