package inspect

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}
type sarifRun struct {
	Tool               sarifTool                        `json:"tool"`
	Invocations        []sarifInvocation                `json:"invocations,omitempty"`
	OriginalURIBaseIDs map[string]sarifArtifactLocation `json:"originalUriBaseIds,omitempty"`
	ColumnKind         string                           `json:"columnKind,omitempty"`
	Results            []sarifResult                    `json:"results"`
	Properties         map[string]any                   `json:"properties,omitempty"`
}
type sarifTool struct { Driver sarifDriver `json:"driver"` }
type sarifDriver struct {
	Name            string      `json:"name"`
	SemanticVersion string      `json:"semanticVersion,omitempty"`
	InformationURI  string      `json:"informationUri,omitempty"`
	Rules           []sarifRule `json:"rules,omitempty"`
}
type sarifRule struct {
	ID                   string     `json:"id"`
	Name                 string     `json:"name,omitempty"`
	ShortDescription     sarifText  `json:"shortDescription"`
	FullDescription      *sarifText `json:"fullDescription,omitempty"`
	HelpURI              string     `json:"helpUri,omitempty"`
	DefaultConfiguration struct {
		Level string `json:"level"`
	} `json:"defaultConfiguration"`
}
type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	RuleIndex           *int              `json:"ruleIndex,omitempty"`
	Level               string            `json:"level"`
	Message             sarifText         `json:"message"`
	Locations           []sarifLocation   `json:"locations,omitempty"`
	PartialFingerprints map[string]string `json:"partialFingerprints,omitempty"`
	Properties          map[string]any    `json:"properties,omitempty"`
}
type sarifText struct { Text string `json:"text"` }
type sarifLocation struct { PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"` }
type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}
type sarifArtifactLocation struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId,omitempty"`
}
type sarifRegion struct {
	StartLine   int `json:"startLine,omitempty"`
	StartColumn int `json:"startColumn,omitempty"`
	EndLine     int `json:"endLine,omitempty"`
	EndColumn   int `json:"endColumn,omitempty"`
}
type sarifInvocation struct {
	CommandLine                string                 `json:"commandLine,omitempty"`
	Arguments                  []string               `json:"arguments,omitempty"`
	WorkingDirectory           *sarifArtifactLocation `json:"workingDirectory,omitempty"`
	ExecutionSuccessful        bool                   `json:"executionSuccessful"`
	ExitCode                   int                    `json:"exitCode"`
	StartTimeUTC               string                 `json:"startTimeUtc,omitempty"`
	EndTimeUTC                 string                 `json:"endTimeUtc,omitempty"`
	ToolExecutionNotifications []sarifNotification    `json:"toolExecutionNotifications,omitempty"`
}
type sarifNotification struct {
	Level   string    `json:"level"`
	Message sarifText `json:"message"`
}

func RenderSARIF(r *Report) ([]byte, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, c := range r.Validation.Checks {
		if !seen[c.ID] {
			seen[c.ID] = true
			ids = append(ids, c.ID)
		}
	}
	sort.Strings(ids)
	rules := make([]sarifRule, 0, len(ids))
	index := map[string]int{}
	for i, id := range ids {
		rule := RuleFor(id)
		index[id] = i
		full := sarifText{rule.FullDescription}
		rules = append(rules, sarifRule{ID: rule.ID, Name: rule.Name, ShortDescription: sarifText{rule.ShortDescription}, FullDescription: &full, HelpURI: rule.HelpURI, DefaultConfiguration: struct {
			Level string `json:"level"`
		}{string(rule.Level)}})
	}
	var results []sarifResult
	var notes []sarifNotification
	ws := r.Environment.Paths.Workspace
	for _, c := range r.Validation.Checks {
		switch c.Status {
		case StatusFailed, StatusWarning:
			level := string(c.Severity)
			if level == "" { level = string(RuleFor(c.ID).Level) }
			msg := c.Message
			if msg == "" { msg = string(c.Status) }
			res := sarifResult{RuleID: c.ID, Level: level, Message: sarifText{msg}, Properties: map[string]any{"check": c.ID, "status": string(c.Status)}}
			if idx, ok := index[c.ID]; ok {
				i := idx
				res.RuleIndex = &i
			}
			locPath, line := "", 0
			if c.Location != nil && c.Location.Path != "" {
				uri, baseID := artifactLocation(ws, c.Location.Path)
				locPath = uri
				pp := sarifPhysicalLocation{ArtifactLocation: sarifArtifactLocation{URI: uri, URIBaseID: baseID}}
				if c.Location.StartLine > 0 {
					col := c.Location.StartColumn
					if col < 1 { col = 1 }
					line = c.Location.StartLine
					region := &sarifRegion{StartLine: line, StartColumn: col}
					if c.Location.EndLine >= line { region.EndLine = c.Location.EndLine }
					if c.Location.EndColumn > 0 { region.EndColumn = c.Location.EndColumn }
					pp.Region = region
				}
				res.Locations = []sarifLocation{{PhysicalLocation: pp}}
			}
			sum := sha256.Sum256([]byte(c.ID + "\x00" + locPath + "\x00" + fmt.Sprint(line) + "\x00" + msg))
			res.PartialFingerprints = map[string]string{"primaryLocationLineHash": fmt.Sprintf("%x", sum[:8])}
			results = append(results, res)
		case StatusSkipped:
			notes = append(notes, sarifNotification{"note", sarifText{c.ID + ": " + c.Message}})
		}
	}
	base := map[string]sarifArtifactLocation{}
	var wd *sarifArtifactLocation
	if ws != "" {
		base["%SRCROOT%"] = sarifArtifactLocation{URI: fileURI(ws) + "/"}
		wd = &sarifArtifactLocation{URI: fileURI(ws)}
	}
	props := map[string]any{"valid": r.Validation.Valid, "checks": r.Validation.Summary.Total, "passed": r.Validation.Summary.Passed,
		"warnings": r.Validation.Summary.Warnings, "failed": r.Validation.Summary.Failed, "skipped": r.Validation.Summary.Skipped}
	if b := r.Environment.Benchmark; b != nil { props["benchmark"], props["cases"] = b.Name, b.Cases }
	inv := sarifInvocation{CommandLine: strings.Join(append([]string{r.Command.Path}, r.Command.Args...), " "), Arguments: r.Command.Args, WorkingDirectory: wd,
		ExecutionSuccessful: r.Validation.ExitCode == 0, ExitCode: r.Validation.ExitCode,
		StartTimeUTC: r.Command.StartedAt.UTC().Format(time.RFC3339), EndTimeUTC: r.Command.FinishedAt.UTC().Format(time.RFC3339), ToolExecutionNotifications: notes}
	run := sarifRun{Tool: sarifTool{sarifDriver{Name: "agore-eval", SemanticVersion: r.Command.Version, InformationURI: "https://eval.agore.dev", Rules: rules}},
		Invocations: []sarifInvocation{inv}, OriginalURIBaseIDs: base, ColumnKind: "utf16CodeUnits", Results: results, Properties: props}
	if results == nil { results = []sarifResult{} }
	run.Results = results
	log := sarifLog{sarifSchema, "2.1.0", []sarifRun{run}}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(log); err != nil { return nil, err }
	return buf.Bytes(), nil
}
