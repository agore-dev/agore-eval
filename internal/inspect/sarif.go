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
	Results            []sarifResult                    `json:"results,omitempty"`
	Properties         map[string]any                   `json:"properties,omitempty"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name            string      `json:"name"`
	SemanticVersion string      `json:"semanticVersion,omitempty"`
	InformationURI  string      `json:"informationUri,omitempty"`
	Rules           []sarifRule `json:"rules,omitempty"`
}

type sarifRule struct {
	ID                   string                 `json:"id"`
	Name                 string                 `json:"name,omitempty"`
	ShortDescription     sarifText              `json:"shortDescription"`
	FullDescription      *sarifText             `json:"fullDescription,omitempty"`
	HelpURI              string                 `json:"helpUri,omitempty"`
	DefaultConfiguration sarifRuleConfiguration `json:"defaultConfiguration"`
}

type sarifRuleConfiguration struct {
	Level string `json:"level"`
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

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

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

type sarifText struct {
	Text string `json:"text"`
}

// RenderSARIF emits SARIF 2.1.0. Failed checks become results, warnings become
// warning results, passed checks only contribute rule metadata, and skipped
// checks become invocation notifications.
func RenderSARIF(r *Report) ([]byte, error) {
	ids := make([]string, 0, len(r.Validation.Checks))
	seen := map[string]bool{}
	for _, c := range r.Validation.Checks {
		if !seen[c.ID] {
			seen[c.ID] = true
			ids = append(ids, c.ID)
		}
	}
	sort.Strings(ids)
	rules := make([]sarifRule, 0, len(ids))
	index := make(map[string]int, len(ids))
	for i, id := range ids {
		rule := RuleFor(id)
		index[id] = i
		full := sarifText{Text: rule.FullDescription}
		rules = append(rules, sarifRule{
			ID:                   rule.ID,
			Name:                 rule.Name,
			ShortDescription:     sarifText{Text: rule.ShortDescription},
			FullDescription:      &full,
			HelpURI:              rule.HelpURI,
			DefaultConfiguration: sarifRuleConfiguration{Level: string(rule.Level)},
		})
	}

	var results []sarifResult
	var notifications []sarifNotification
	for _, c := range r.Validation.Checks {
		switch c.Status {
		case StatusFailed, StatusWarning:
			level := string(c.Severity)
			if level == "" {
				level = string(RuleFor(c.ID).Level)
			}
			result := sarifResult{
				RuleID:  c.ID,
				Level:   level,
				Message: sarifText{Text: c.Message},
				Properties: map[string]any{
					"check":  c.ID,
					"status": string(c.Status),
				},
			}
			if idx, ok := index[c.ID]; ok {
				i := idx
				result.RuleIndex = &i
			}
			if c.Location != nil && c.Location.Path != "" {
				uri, baseID := artifactLocation(r.Environment.Paths.Workspace, c.Location.Path)
				loc := sarifLocation{PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{
						URI:       uri,
						URIBaseID: baseID,
					},
				}}
				if c.Location.StartLine > 0 {
					loc.PhysicalLocation.Region = &sarifRegion{
						StartLine:   c.Location.StartLine,
						StartColumn: c.Location.StartColumn,
						EndLine:     c.Location.EndLine,
						EndColumn:   c.Location.EndColumn,
					}
				}
				result.Locations = []sarifLocation{loc}
			}
			locPath := ""
			if c.Location != nil {
				locPath = relativePath(r.Environment.Paths.Workspace, c.Location.Path)
			}
			sum := sha256.Sum256([]byte(c.ID + "\x00" + locPath + "\x00" + c.Message))
			result.PartialFingerprints = map[string]string{"agore/v1": fmt.Sprintf("%x", sum)}
			results = append(results, result)
		case StatusSkipped:
			notifications = append(notifications, sarifNotification{
				Level:   "note",
				Message: sarifText{Text: c.ID + ": " + c.Message},
			})
		}
	}

	workspace := r.Environment.Paths.Workspace
	base := map[string]sarifArtifactLocation{}
	var wd *sarifArtifactLocation
	if workspace != "" {
		base["%SRCROOT%"] = sarifArtifactLocation{URI: fileURI(workspace) + "/"}
		wd = &sarifArtifactLocation{URI: fileURI(workspace)}
	}
	props := map[string]any{
		"valid":    r.Validation.Valid,
		"checks":   r.Validation.Summary.Total,
		"passed":   r.Validation.Summary.Passed,
		"warnings": r.Validation.Summary.Warnings,
		"failed":   r.Validation.Summary.Failed,
		"skipped":  r.Validation.Summary.Skipped,
	}
	if b := r.Environment.Benchmark; b != nil {
		props["benchmark"] = b.Name
		props["cases"] = b.Cases
	}
	inv := sarifInvocation{
		CommandLine:                strings.Join(append([]string{r.Command.Path}, r.Command.Args...), " "),
		Arguments:                  r.Command.Args,
		WorkingDirectory:           wd,
		ExecutionSuccessful:        r.Validation.ExitCode == 0,
		ExitCode:                   r.Validation.ExitCode,
		StartTimeUTC:               r.Command.StartedAt.UTC().Format(time.RFC3339),
		EndTimeUTC:                 r.Command.FinishedAt.UTC().Format(time.RFC3339),
		ToolExecutionNotifications: notifications,
	}
	run := sarifRun{
		Tool: sarifTool{Driver: sarifDriver{
			Name:            "agore-eval",
			SemanticVersion: r.Command.Version,
			InformationURI:  helpBase,
			Rules:           rules,
		}},
		Invocations:        []sarifInvocation{inv},
		OriginalURIBaseIDs: base,
		ColumnKind:         "unicodeCodePoints",
		Results:            results,
		Properties:         props,
	}
	log := sarifLog{Schema: sarifSchema, Version: "2.1.0", Runs: []sarifRun{run}}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(log); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
