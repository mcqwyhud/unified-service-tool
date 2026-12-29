package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sort"
	"strings"
	"time"
)

// Definition describes a provider-neutral workflow. It contains no business-specific
// operation names; those are supplied by provider configuration.
type Definition struct {
 InputSchema map[string]any `json:"input_schema,omitempty" yaml:"input_schema,omitempty"`
	Version string `json:"version" yaml:"version"`
	Steps   []Step         `json:"steps" yaml:"steps"`
	Output  any `json:"output" yaml:"output"`
}

type Step struct {
	ID        string         `json:"id" yaml:"id"`
	Operation string         `json:"operation" yaml:"operation"`
	// ForEach resolves an array path in the workflow context. Only read operations may be repeated.
	ForEach string `json:"for_each,omitempty" yaml:"for_each,omitempty"`
	ForEachValues []any `json:"for_each_values,omitempty" yaml:"for_each_values,omitempty"`
	// ForEachMatrix expands declared dimensions into a bounded Cartesian request matrix.
	ForEachMatrix map[string][]any `json:"for_each_matrix,omitempty" yaml:"for_each_matrix,omitempty"`
	Collect string `json:"collect,omitempty" yaml:"collect,omitempty"`
	CollectItemFields map[string]string `json:"collect_item_fields,omitempty" yaml:"collect_item_fields,omitempty"`
	CollectItemIDFrom []string `json:"collect_item_id_from,omitempty" yaml:"collect_item_id_from,omitempty"`
	// CollectRootFields preserves invariant fields from each response once beside collected items.
	CollectRootFields map[string]string `json:"collect_root_fields,omitempty" yaml:"collect_root_fields,omitempty"`
	// Group collected items into parent records and attach source results as configurable child variants.
	CollectGroupBy []string `json:"collect_group_by,omitempty" yaml:"collect_group_by,omitempty"`
	CollectGroupIDFrom []string `json:"collect_group_id_from,omitempty" yaml:"collect_group_id_from,omitempty"`
	CollectGroupExcludeFields []string `json:"collect_group_exclude_fields,omitempty" yaml:"collect_group_exclude_fields,omitempty"`
	CollectVariantPath string `json:"collect_variant_path,omitempty" yaml:"collect_variant_path,omitempty"`
	CollectVariantIDFrom []string `json:"collect_variant_id_from,omitempty" yaml:"collect_variant_id_from,omitempty"`
	CollectVariantFields map[string]string `json:"collect_variant_fields,omitempty" yaml:"collect_variant_fields,omitempty"`
	Input     map[string]any `json:"input,omitempty" yaml:"input,omitempty"`
	When      *Condition     `json:"when,omitempty" yaml:"when,omitempty"`
	Retry     *RetryPolicy   `json:"retry,omitempty" yaml:"retry,omitempty"`
	Poll      *PollPolicy    `json:"poll,omitempty" yaml:"poll,omitempty"`
	WaitText  string         `json:"wait,omitempty" yaml:"wait,omitempty"`
	OnError   string         `json:"on_error,omitempty" yaml:"on_error,omitempty"`
	Join      *JoinPolicy    `json:"join,omitempty" yaml:"join,omitempty"`
}

// JoinPolicy performs a provider-neutral in-memory join between two arrays in workflow context.
type JoinPolicy struct {
	Left        string   `json:"left" yaml:"left"`
	Right       string   `json:"right" yaml:"right"`
	LeftKeys    []string `json:"left_keys" yaml:"left_keys"`
	RightKeys   []string `json:"right_keys" yaml:"right_keys"`
	Type        string   `json:"type" yaml:"type"`
	Cardinality string   `json:"cardinality" yaml:"cardinality"`
	Target      string   `json:"target" yaml:"target"`
}

type Condition struct {
	Path  string `json:"path" yaml:"path"`
	Equals any   `json:"equals" yaml:"equals"`
}

type RetryPolicy struct {
	MaxAttempts int           `json:"max_attempts" yaml:"max_attempts"`
	Interval    time.Duration `json:"-" yaml:"-"`
	IntervalText string       `json:"interval" yaml:"interval"`
}

type PollPolicy struct {
	Interval     time.Duration `json:"-" yaml:"-"`
	IntervalText string        `json:"interval" yaml:"interval"`
	Timeout      time.Duration `json:"-" yaml:"-"`
	TimeoutText  string        `json:"timeout" yaml:"timeout"`
	Until        Condition     `json:"until" yaml:"until"`
	MaxAttempts  int           `json:"max_attempts,omitempty" yaml:"max_attempts,omitempty"`
}

// OperationRunner executes exactly one configured provider operation and returns
// its declared effect. The engine never infers an operation's side effects.
type OperationRunner interface {
	OperationEffect(string) (string, error)
	RunOperation(context.Context, string, json.RawMessage) (json.RawMessage, error)
}

// Authorize is supplied by the calling business service. It must reject writes
// unless the caller is a trusted business entry point that performed its checks.
type Authorize func(operation, effect string) error

type Event struct {
	StepID string
	Status string
	Err    error
}

type Observer func(Event)

type Options struct {
	Authorize Authorize
	Observe   Observer
}

type Result struct {
	Output       any  `json:"output"`
	WriteStarted bool `json:"write_started"`
}

// ExecutionError records whether any write operation was started before a workflow
// failed. Callers use this to distinguish safe precondition failures from unknown outcomes.
type ExecutionError struct {
	StepID       string
	WriteStarted bool
	Err          error
}

func (e *ExecutionError) Error() string { return fmt.Sprintf("workflow step %s: %v", e.StepID, e.Err) }
func (e *ExecutionError) Unwrap() error { return e.Err }

func (d Definition) Validate() error {
	if d.Version != "1" {
		return fmt.Errorf("unsupported workflow version %q", d.Version)
	}
	if len(d.Steps) == 0 || len(d.Steps) > 100 {
		return errors.New("workflow must contain between 1 and 100 steps")
	}
	if d.Output == nil {
		return errors.New("workflow output mapping is required")
	}
	seen := map[string]bool{}
	for i, step := range d.Steps {
		if !validName(step.ID) || seen[step.ID] {
			return fmt.Errorf("step %d has an invalid or duplicate id %q", i, step.ID)
		}
		seen[step.ID] = true
		if step.Join == nil && !validName(step.Operation) {
			return fmt.Errorf("step %s has an invalid operation name", step.ID)
		}
		if step.Join != nil {
			if step.Operation != "" || step.ForEach != "" || step.ForEachValues != nil || step.ForEachMatrix != nil || step.Collect != "" || step.Retry != nil || step.Poll != nil || step.WaitText != "" || step.OnError != "" || step.When != nil {
				return fmt.Errorf("step %s join cannot be combined with an operation, iteration, collection, retry, poll, wait, or on_error", step.ID)
			}
			j := step.Join
			if !validContextPath(j.Left) || !validContextPath(j.Right) || !validContextPath(j.Target) || len(j.LeftKeys) == 0 || len(j.LeftKeys) != len(j.RightKeys) {
				return fmt.Errorf("step %s join requires valid left/right/target paths and matching non-empty key lists", step.ID)
			}
			if j.Type != "left" && j.Type != "inner" { return fmt.Errorf("step %s join.type must be left or inner", step.ID) }
			if j.Cardinality != "one" && j.Cardinality != "many" { return fmt.Errorf("step %s join.cardinality must be one or many", step.ID) }
			for _, p := range append(append([]string{}, j.LeftKeys...), j.RightKeys...) { if !validContextPath(p) { return fmt.Errorf("step %s join has an invalid key path", step.ID) } }
		}
		if step.ForEach != "" && (strings.TrimSpace(step.ForEach) != step.ForEach || strings.Contains(step.ForEach, "..")) {
            return fmt.Errorf("step %s has an invalid for_each path", step.ID)
        }
        if step.ForEach != "" && (step.ForEachValues != nil || step.ForEachMatrix != nil) {
            return fmt.Errorf("step %s must use only one iteration source", step.ID)
        }
        if step.ForEachValues != nil && step.ForEachMatrix != nil {
            return fmt.Errorf("step %s must use either for_each_values or for_each_matrix, not both", step.ID)
        }
        if len(step.ForEachValues) > 1000 {
            return fmt.Errorf("step %s for_each_values exceeds 1000 items", step.ID)
        }
        if step.ForEachMatrix != nil {
            if len(step.ForEachMatrix) == 0 { return fmt.Errorf("step %s for_each_matrix must declare at least one dimension", step.ID) }
            count := 1
            for name, values := range step.ForEachMatrix {
                if !validName(name) || len(values) == 0 { return fmt.Errorf("step %s for_each_matrix dimensions require valid names and non-empty values", step.ID) }
                if count > 1000/len(values) { return fmt.Errorf("step %s for_each_matrix exceeds 1000 combinations", step.ID) }
                count *= len(values)
            }
        }
        if step.Collect != "" {
            if step.ForEach == "" && step.ForEachValues == nil && step.ForEachMatrix == nil {
                return fmt.Errorf("step %s collect requires for_each or for_each_values", step.ID)
            }
            if strings.TrimSpace(step.Collect) != step.Collect || strings.HasPrefix(step.Collect, ".") || strings.HasSuffix(step.Collect, ".") || strings.Contains(step.Collect, "..") {
                return fmt.Errorf("step %s has an invalid collect path", step.ID)
            }
            if step.OnError == "continue" {
                return fmt.Errorf("step %s cannot ignore errors while collecting a complete result", step.ID)
            }
        }
        if len(step.CollectRootFields) > 0 {
            if step.Collect == "" { return fmt.Errorf("step %s collect_root_fields requires collect", step.ID) }
            for target, source := range step.CollectRootFields {
                if !validContextPath(target) || !validContextPath(source) {
                    return fmt.Errorf("step %s has an invalid collect_root_fields mapping", step.ID)
                }
            }
        }
        if len(step.CollectItemFields) > 0 || len(step.CollectItemIDFrom) > 0 {
            if step.Collect == "" {
                return fmt.Errorf("step %s collect_item_fields and collect_item_id_from require collect", step.ID)
            }
            for target, source := range step.CollectItemFields {
                if !validContextPath(target) || !validContextPath(source) {
                    return fmt.Errorf("step %s has an invalid collect_item_fields mapping", step.ID)
                }
            }
            for _, source := range step.CollectItemIDFrom {
                if !validContextPath(source) {
                    return fmt.Errorf("step %s has an invalid collect_item_id_from path", step.ID)
                }
            }
        }
        if len(step.CollectGroupBy) > 0 || len(step.CollectGroupIDFrom) > 0 || step.CollectVariantPath != "" || len(step.CollectVariantIDFrom) > 0 || len(step.CollectVariantFields) > 0 || len(step.CollectGroupExcludeFields) > 0 {
            if step.Collect == "" || len(step.CollectGroupBy) == 0 || len(step.CollectGroupIDFrom) == 0 || step.CollectVariantPath == "" || len(step.CollectVariantIDFrom) == 0 || len(step.CollectVariantFields) == 0 {
                return fmt.Errorf("step %s grouping requires collect, collect_group_by, collect_group_id_from, collect_variant_path, collect_variant_id_from, and collect_variant_fields", step.ID)
            }
            if !validContextPath(step.CollectVariantPath) { return fmt.Errorf("step %s has an invalid collect_variant_path", step.ID) }
            for _, source := range append(append([]string{}, step.CollectGroupBy...), step.CollectGroupIDFrom...) {
                if !validContextPath(source) { return fmt.Errorf("step %s has an invalid collect grouping path", step.ID) }
            }
            for _, source := range step.CollectVariantIDFrom {
                if !validContextPath(source) { return fmt.Errorf("step %s has an invalid collect_variant_id_from path", step.ID) }
            }
            for target, source := range step.CollectVariantFields {
                if !validContextPath(target) || !validContextPath(source) { return fmt.Errorf("step %s has an invalid collect_variant_fields mapping", step.ID) }
            }
            for _, path := range step.CollectGroupExcludeFields {
                if !validContextPath(path) { return fmt.Errorf("step %s has an invalid collect_group_exclude_fields path", step.ID) }
            }
        }
        if step.OnError != "" && step.OnError != "fail" && step.OnError != "continue" {
			return fmt.Errorf("step %s on_error must be fail or continue", step.ID)
		}
		if step.When != nil && (step.When.Path == "" || strings.TrimSpace(step.When.Path) != step.When.Path) {
			return fmt.Errorf("step %s has an invalid condition path", step.ID)
		}
		if step.Retry != nil && (step.Retry.MaxAttempts < 1 || step.Retry.MaxAttempts > 5) {
			return fmt.Errorf("step %s retry.max_attempts must be between 1 and 5", step.ID)
		}
		if step.Poll != nil {
			if step.Poll.Until.Path == "" || step.Poll.MaxAttempts < 1 || step.Poll.MaxAttempts > 120 {
				return fmt.Errorf("step %s poll requires until.path and max_attempts between 1 and 120", step.ID)
			}
			if step.Retry != nil {
				return fmt.Errorf("step %s cannot combine retry and poll", step.ID)
			}
		}
		if step.WaitText != "" {
			delay, err := time.ParseDuration(step.WaitText)
			if err != nil || delay < 0 || delay > 10*time.Minute { return fmt.Errorf("step %s wait must be between 0 and 10m", step.ID) }
		}
		if step.Retry != nil && step.Retry.IntervalText != "" {
			delay, err := time.ParseDuration(step.Retry.IntervalText)
			if err != nil || delay < 0 || delay > 2*time.Minute { return fmt.Errorf("step %s retry.interval must be between 0 and 2m", step.ID) }
		}
		if step.Poll != nil {
			interval, intervalErr := time.ParseDuration(step.Poll.IntervalText)
			timeout, timeoutErr := time.ParseDuration(step.Poll.TimeoutText)
			if intervalErr != nil || interval < 0 || interval > 2*time.Minute { return fmt.Errorf("step %s poll.interval must be between 0 and 2m", step.ID) }
			if timeoutErr != nil || timeout <= 0 || timeout > 10*time.Minute { return fmt.Errorf("step %s poll.timeout must be between 0 and 10m", step.ID) }
		}
	}
	return nil
}

func Execute(ctx context.Context, definition Definition, input json.RawMessage, runner OperationRunner, options Options) (Result, error) {
	if runner == nil {
		return Result{}, errors.New("workflow operation runner is required")
	}
	if err := definition.Validate(); err != nil {
		return Result{}, err
	}
	var initial any = map[string]any{}
	if len(input) > 0 {
		if err := json.Unmarshal(input, &initial); err != nil {
			return Result{}, fmt.Errorf("decode workflow input: %w", err)
		}
	}
	root := map[string]any{"input": initial, "steps": map[string]any{}}
	writeStarted := false

	for _, step := range definition.Steps {
		if err := ctx.Err(); err != nil {
			return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err}
		}
		if step.When != nil {
			actual, ok := lookup(root, step.When.Path)
			if !ok || !equalJSON(actual, step.When.Equals) {
				emit(options, Event{StepID: step.ID, Status: "skipped"})
				continue
			}
		}
		if step.Join != nil {
			joined, err := executeJoin(root, step.Join)
			if err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err} }
			root["steps"].(map[string]any)[step.ID] = joined
			emit(options, Event{StepID: step.ID, Status: "succeeded"})
			continue
		}
		if step.WaitText != "" {
			delay, _ := time.ParseDuration(step.WaitText)
			if err := wait(ctx, delay); err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err} }
		}
		if step.ForEach != "" || step.ForEachValues != nil || step.ForEachMatrix != nil {
            var items []any
            if step.ForEachMatrix != nil {
                var matrixErr error
                items, matrixErr = expandForEachMatrix(step.ForEachMatrix)
                if matrixErr != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: matrixErr} }
            } else if step.ForEachValues != nil {
                items = step.ForEachValues
            } else {
                values, ok := lookup(root, step.ForEach)
                var isArray bool
                items, isArray = values.([]any)
                if !ok || !isArray {
                    return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: errors.New("for_each requires an array of at most 1000 items")}
                }
            }
            if len(items) > 1000 {
                return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: errors.New("for_each requires an array of at most 1000 items")}
            }
            effect, err := runner.OperationEffect(step.Operation)
            if err != nil || effect != "read" {
                return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: errors.New("for_each requires a read-only operation")}
            }
            results := make([]any, 0, len(items))
            collected := make([]any, 0)
            rootFields := make(map[string]any, len(step.CollectRootFields))
            rootFieldsSet := false
            grouped := make(map[string]map[string]any)
            groupOrder := make([]string, 0)
            for index, item := range items {
                if err := ctx.Err(); err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err} }
                itemRoot := make(map[string]any, len(root)+2)
                for k, v := range root { itemRoot[k] = v }
                itemRoot["item"], itemRoot["index"] = item, index
                mapped, err := render(step.Input, itemRoot)
                if err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("for_each input: %w", err)} }
                payload, err := json.Marshal(mapped)
                if err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err} }
                result, _, _, err := runStep(ctx, step, payload, runner, options)
                if err != nil {
                    if step.OnError == "continue" { results = append(results, nil); emit(options, Event{StepID: step.ID, Status: "failed_ignored", Err: err}); continue }
                    return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err}
                }
                var decoded any
                if err := json.Unmarshal(result, &decoded); err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("invalid JSON result: %w", err)} }
                if step.Collect != "" {
                    if len(step.CollectRootFields) > 0 {
                        for target, source := range step.CollectRootFields {
                            value, found := lookup(decoded, source)
                            if !found { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_root_fields source %q was not found", source)} }
                            if rootFieldsSet {
                                if !equalJSON(rootFields[target], value) { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_root_fields value %q changed between responses", target)} }
                            } else {
                                rootFields[target] = value
                            }
                        }
                        rootFieldsSet = true
                    }
                    collection, found := lookup(decoded, step.Collect);
                    entries, isArray := collection.([]any)
                    if !found || !isArray {
                        return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect path %q must resolve to an array", step.Collect)}
                    }
                    if len(collected)+len(entries) > 10000 {
                        return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: errors.New("collected result exceeds 10000 items")}
                    }
                    for offerIndex, entry := range entries {
                        if len(step.CollectItemFields) == 0 && len(step.CollectItemIDFrom) == 0 && len(step.CollectGroupBy) == 0 {
                            collected = append(collected, entry)
                            continue
                        }
                        offer, isObject := entry.(map[string]any)
                        if !isObject {
                            return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: errors.New("collect item enrichment requires each collected item to be an object")}
                        }
                        offerRoot := make(map[string]any, len(itemRoot)+2)
                        for key, value := range itemRoot { offerRoot[key] = value }
                        offerRoot["offer"], offerRoot["offer_index"] = offer, offerIndex
                        for target, source := range step.CollectItemFields {
                            value, found := lookup(offerRoot, source)
                            if !found {
                                return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_item_fields source %q was not found", source)}
                            }
                            setObjectPath(offer, target, value)
                        }
                        if len(step.CollectItemIDFrom) > 0 {
                            parts := make([]string, 0, len(step.CollectItemIDFrom))
                            for _, source := range step.CollectItemIDFrom {
                                value, found := lookup(offerRoot, source)
                                if !found || value == nil {
                                    return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_item_id_from source %q was not found", source)}
                                }
                                parts = append(parts, fmt.Sprint(value))
                            }
                            offer["id"] = strings.Join(parts, ":")
                        }
                        if len(step.CollectGroupBy) == 0 {
                            collected = append(collected, offer)
                        } else {
                            groupParts := make([]string, 0, len(step.CollectGroupBy))
                            for _, path := range step.CollectGroupBy {
                                value, found := lookup(offerRoot, path)
                                if !found || value == nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_group_by source %q was not found", path)} }
                                groupParts = append(groupParts, fmt.Sprint(value))
                            }
                            groupKey := strings.Join(groupParts, "\x1f")
                            group := grouped[groupKey]
                            if group == nil {
                                encoded, encodeErr := json.Marshal(offer)
                                if encodeErr != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: encodeErr} }
                                if decodeErr := json.Unmarshal(encoded, &group); decodeErr != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: decodeErr} }
                                for _, path := range step.CollectGroupExcludeFields { deleteObjectPath(group, path) }
                                idParts := make([]string, 0, len(step.CollectGroupIDFrom))
                                for _, path := range step.CollectGroupIDFrom {
                                    value, found := lookup(offerRoot, path)
                                    if !found || value == nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_group_id_from source %q was not found", path)} }
                                    idParts = append(idParts, fmt.Sprint(value))
                                }
                                group["id"] = strings.Join(idParts, ":")
                                grouped[groupKey] = group
                                groupOrder = append(groupOrder, groupKey)
                            }
                            variant := map[string]any{}
                            variantIDParts := make([]string, 0, len(step.CollectVariantIDFrom))
                            for _, path := range step.CollectVariantIDFrom {
                                value, found := lookup(offerRoot, path)
                                if !found || value == nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_variant_id_from source %q was not found", path)} }
                                variantIDParts = append(variantIDParts, fmt.Sprint(value))
                            }
                            variant["id"] = strings.Join(variantIDParts, ":")
                            for target, source := range step.CollectVariantFields {
                                value, found := lookup(offerRoot, source)
                                if !found { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("collect_variant_fields source %q was not found", source)} }
                                setObjectPath(variant, target, value)
                            }
                            existing, _ := lookup(group, step.CollectVariantPath)
                            variants, _ := existing.([]any)
                            duplicate := false
                            for _, prior := range variants {
                                priorMap, ok := prior.(map[string]any)
                                if ok && fmt.Sprint(priorMap["id"]) == variant["id"] {
                                    if !equalJSON(priorMap, variant) { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("conflicting duplicate variant %q in group %q", variant["id"], groupKey)} }
                                    duplicate = true
                                    break
                                }
                            }
                            if !duplicate { variants = append(variants, variant) }
                            setObjectPath(group, step.CollectVariantPath, variants)
                        }
                    }
                } else {
                    results = append(results, decoded)
                }
            }
            if step.Collect != "" {
                if len(step.CollectGroupBy) > 0 {
                    collected = make([]any, 0, len(groupOrder))
                    for _, key := range groupOrder { collected = append(collected, grouped[key]) }
                }
                if len(step.CollectRootFields) > 0 {
                    root["steps"].(map[string]any)[step.ID] = map[string]any{"items": collected, "root_fields": rootFields}
                } else {
                    root["steps"].(map[string]any)[step.ID] = collected
                }
            } else {
                root["steps"].(map[string]any)[step.ID] = results
            }
            emit(options, Event{StepID: step.ID, Status: "succeeded"})
            continue
        }
        mapped, err := render(step.Input, root)
		if err != nil {
			emit(options, Event{StepID: step.ID, Status: "failed", Err: err})
			return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("input: %w", err)}
		}
		payload, err := json.Marshal(mapped)
		if err != nil { return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("encode input: %w", err)} }
		result, effect, attemptedWrite, err := runStep(ctx, step, payload, runner, options)
		writeStarted = writeStarted || attemptedWrite
		if err != nil {
			if step.OnError == "continue" && effect == "read" {
				emit(options, Event{StepID: step.ID, Status: "failed_ignored", Err: err})
				continue
			}
			emit(options, Event{StepID: step.ID, Status: "failed", Err: err})
			return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: err}
		}
		var decoded any
		if err := json.Unmarshal(result, &decoded); err != nil {
			return Result{}, &ExecutionError{StepID: step.ID, WriteStarted: writeStarted, Err: fmt.Errorf("invalid JSON result: %w", err)}
		}
		root["steps"].(map[string]any)[step.ID] = decoded
		emit(options, Event{StepID: step.ID, Status: "succeeded"})
	}
	finalOutput, err := render(definition.Output, root)
	if err != nil { return Result{}, &ExecutionError{WriteStarted: writeStarted, Err: fmt.Errorf("workflow output: %w", err)} }
	return Result{Output: finalOutput, WriteStarted: writeStarted}, nil
}

func runStep(ctx context.Context, step Step, input json.RawMessage, runner OperationRunner, options Options) (json.RawMessage, string, bool, error) {
	if step.Poll != nil {
		result, err := poll(ctx, step, input, runner, options)
		return result, "read", false, err
	}
	attempts := 1
	if step.Retry != nil { attempts = step.Retry.MaxAttempts }
	var last error
	effect, err := runner.OperationEffect(step.Operation)
	if err != nil { return nil, "", false, err }
	if effect != "read" {
		if options.Authorize == nil { return nil, effect, false, fmt.Errorf("operation %q has effect %q; no write authorization was provided", step.Operation, effect) }
		if err := options.Authorize(step.Operation, effect); err != nil { return nil, effect, false, err }
	}
	attemptedWrite := false
	for i := 0; i < attempts; i++ {
		if effect != "read" { attemptedWrite = true }
		result, err := runner.RunOperation(ctx, step.Operation, input)
		if err == nil { return result, effect, attemptedWrite, nil }
		last = err
		if effect != "read" || i+1 == attempts { break }
		delay := time.Duration(0)
		if step.Retry != nil && step.Retry.IntervalText != "" { delay, _ = time.ParseDuration(step.Retry.IntervalText) }
		if err := wait(ctx, delay); err != nil { return nil, effect, attemptedWrite, err }
	}
	return nil, effect, attemptedWrite, last
}

func poll(ctx context.Context, step Step, input json.RawMessage, runner OperationRunner, options Options) (json.RawMessage, error) {
	policy := step.Poll
	interval, _ := time.ParseDuration(policy.IntervalText)
	timeout, _ := time.ParseDuration(policy.TimeoutText)
	if timeout <= 0 || interval < 0 { return nil, errors.New("poll timeout must be positive and interval non-negative") }
	pollCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	effect, err := runner.OperationEffect(step.Operation)
	if err != nil { return nil, err }
	if effect != "read" { return nil, fmt.Errorf("poll operation %q must be read-only", step.Operation) }
	if options.Authorize != nil {
		if err := options.Authorize(step.Operation, effect); err != nil { return nil, err }
	}
	for attempt := 0; attempt < policy.MaxAttempts; attempt++ {
		result, err := runner.RunOperation(pollCtx, step.Operation, input)
		if err != nil { return nil, err }
		var decoded any
		if err := json.Unmarshal(result, &decoded); err != nil { return nil, err }
		if actual, ok := lookup(decoded, policy.Until.Path); ok && equalJSON(actual, policy.Until.Equals) {
			return result, nil
		}
		if attempt+1 < policy.MaxAttempts {
			if err := wait(pollCtx, interval); err != nil { return nil, err }
		}
	}
	if err := pollCtx.Err(); err != nil { return nil, err }
	return nil, errors.New("poll reached max_attempts before the condition was met")
}


func expandForEachMatrix(dimensions map[string][]any) ([]any, error) {
	if len(dimensions) == 0 {
		return nil, errors.New("for_each_matrix must declare at least one dimension")
	}
	keys := make([]string, 0, len(dimensions))
	count := 1
	for key, values := range dimensions {
		if !validName(key) || len(values) == 0 {
			return nil, fmt.Errorf("for_each_matrix dimension %q must have a valid name and non-empty values", key)
		}
		if count > 1000/len(values) {
			return nil, errors.New("for_each_matrix exceeds 1000 combinations")
		}
		count *= len(values)
		keys = append(keys, key)
	}
	sort.Strings(keys)
	combinations := []any{map[string]any{}}
	for _, key := range keys {
		next := make([]any, 0, len(combinations)*len(dimensions[key]))
		for _, existing := range combinations {
			base := existing.(map[string]any)
			for _, value := range dimensions[key] {
				item := make(map[string]any, len(base)+1)
				for name, current := range base { item[name] = current }
				item[key] = value
				next = append(next, item)
			}
		}
		combinations = next
	}
	return combinations, nil
}

// RenderOutput evaluates a YAML-declared final output expression against operation context.
func RenderOutput(value any, root map[string]any) (any, error) { return render(value, root) }

func render(value any, root map[string]any) (any, error) { return renderScoped(value, root, nil) }

func renderScoped(value any, root map[string]any, scope map[string]any) (any, error) {
	switch v := value.(type) {
	case map[string]any:
		if len(v) == 1 {
			if raw, ok := v["$let"]; ok {
				spec, ok := raw.(map[string]any)
				if !ok { return nil, errors.New("$let requires an object") }
				name, ok := spec["as"].(string)
				if !ok || !validName(name) { return nil, errors.New("$let.as must be a valid local variable name") }
				value, exists := spec["value"]
				if !exists { return nil, errors.New("$let.value is required") }
				body, exists := spec["in"]
				if !exists { return nil, errors.New("$let.in is required") }
				bound, err := renderScoped(value, root, scope)
				if err != nil { return nil, err }
				child := make(map[string]any, len(scope)+1)
				for key, current := range scope { child[key] = current }
				child[name] = bound
				return renderScoped(body, root, child)
			}
			if raw, ok := v["$map"]; ok {
				spec, ok := raw.(map[string]any); if !ok { return nil, errors.New("$map requires an object") }
				from, err := renderScoped(spec["from"], root, scope); if err != nil { return nil, err }
				items, ok := from.([]any); if !ok { return nil, errors.New("$map.from must resolve to an array") }
				name, ok := spec["as"].(string); if !ok || !validName(name) { return nil, errors.New("$map.as must be a valid local variable name") }
				if len(items) > 10000 { return nil, errors.New("$map exceeds 10000 items") }
				out := make([]any, 0, len(items))
				for _, item := range items {
					child := make(map[string]any, len(scope)+1); for key, current := range scope { child[key] = current }; child[name] = item
					rendered, err := renderScoped(spec["value"], root, child); if err != nil { return nil, err }; out = append(out, rendered)
				}
				return out, nil
			}
			if raw, ok := v["$flat_map"]; ok {
				spec, ok := raw.(map[string]any); if !ok { return nil, errors.New("$flat_map requires an object") }
				from, err := renderScoped(spec["from"], root, scope); if err != nil { return nil, err }
				items, ok := from.([]any); if !ok { return nil, errors.New("$flat_map.from must resolve to an array") }
				name, ok := spec["as"].(string); if !ok || !validName(name) { return nil, errors.New("$flat_map.as must be a valid local variable name") }
				if len(items) > 10000 { return nil, errors.New("$flat_map exceeds 10000 input items") }
				out := make([]any, 0)
				for _, item := range items {
					child := make(map[string]any, len(scope)+1); for key, current := range scope { child[key] = current }; child[name] = item
					rendered, err := renderScoped(spec["value"], root, child); if err != nil { return nil, err }
					children, ok := rendered.([]any); if !ok { return nil, errors.New("$flat_map.value must resolve to an array") }
					if len(out)+len(children)>10000 { return nil, errors.New("$flat_map output exceeds 10000 items") }
					out = append(out, children...)
				}
				return out, nil
			}
			if raw, ok := v["$unique"]; ok {
				spec, ok := raw.(map[string]any); if !ok { return nil, errors.New("$unique requires an object") }
				from, err := renderScoped(spec["from"], root, scope); if err != nil { return nil, err }
				items, ok := from.([]any); if !ok { return nil, errors.New("$unique.from must resolve to an array") }
				path, ok := spec["select"].(string); if !ok || !validContextPath(path) { return nil, errors.New("$unique.select must be a valid path") }
				out := make([]any, 0, len(items)); seen := map[string]bool{}
				for i, item := range items {
					selected, found := lookup(item, path); if !found { return nil, fmt.Errorf("$unique.select path %q is missing on item %d", path, i) }
					key, err := json.Marshal(selected); if err != nil { return nil, err }; if !seen[string(key)] { seen[string(key)] = true; out = append(out, selected) }
				}
				return out, nil
			}
			if raw, ok := v["$get"]; ok {
				spec, ok := raw.(map[string]any); if !ok { return nil, errors.New("$get requires an object") }
				from, err := renderScoped(spec["from"], root, scope); if err != nil { return nil, err }
				path, ok := spec["path"].(string); if !ok || !validContextPath(path) { return nil, errors.New("$get.path must be a valid path") }
				if result, found := lookup(from, path); found { return result, nil }
				if fallback, exists := spec["default"]; exists { return renderScoped(fallback, root, scope) }
				return nil, fmt.Errorf("$get path %q was not found and no default was provided", path)
			}
			if raw, ok := v["$lookup"]; ok {
				spec, ok := raw.(map[string]any); if !ok { return nil, errors.New("$lookup requires an object") }
				from, err := renderScoped(spec["from"], root, scope); if err != nil { return nil, err }
				dictionary, ok := from.(map[string]any); if !ok { return nil, errors.New("$lookup.from must resolve to an object") }
				keyValue, err := renderScoped(spec["key"], root, scope); if err != nil { return nil, err }
				key := ""
				switch typed := keyValue.(type) {
				case string:
					key = typed
				case float64:
					key = strconv.FormatFloat(typed, 'f', -1, 64)
				case int:
					key = strconv.Itoa(typed)
				case int64:
					key = strconv.FormatInt(typed, 10)
				case bool:
					key = strconv.FormatBool(typed)
				default:
					return nil, errors.New("$lookup.key must resolve to a scalar value")
				}
				if result, found := dictionary[key]; found { return result, nil }
				if fallback, exists := spec["default"]; exists { return renderScoped(fallback, root, scope) }
				return nil, fmt.Errorf("$lookup key %q was not found and no default was provided", key)
			}
			if raw, ok := v["$index"]; ok {
				spec, ok := raw.(map[string]any); if !ok { return nil, errors.New("$index requires an object") }
				valuesRaw, err := renderScoped(spec["values"], root, scope); if err != nil { return nil, err }
				values, ok := valuesRaw.([]any); if !ok { return nil, errors.New("$index.values must resolve to an array") }
				target, err := renderScoped(spec["value"], root, scope); if err != nil { return nil, err }
				targetKey, err := json.Marshal(target); if err != nil { return nil, err }
				for i, candidate := range values { key, err := json.Marshal(candidate); if err != nil { return nil, err }; if string(key) == string(targetKey) { return i, nil } }
				return nil, fmt.Errorf("$index value %v was not found", target)
			}
		}
		out := make(map[string]any, len(v)); for k, item := range v { rendered, err := renderScoped(item, root, scope); if err != nil { return nil, err }; out[k] = rendered }; return out, nil
	case []any:
		out := make([]any, len(v)); for i, item := range v { rendered, err := renderScoped(item, root, scope); if err != nil { return nil, err }; out[i] = rendered }; return out, nil
	case string:
		if strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}") && strings.Count(v, "{{") == 1 && strings.Count(v, "}}") == 1 {
			path := strings.TrimSpace(v[2:len(v)-2]); if scope != nil { if local, ok := lookup(scope, path); ok { return local, nil } }
			result, ok := lookup(root, path); if !ok { return nil, fmt.Errorf("template path %q was not found", path) }; return result, nil
		}
		return renderInterpolatedString(v, root, scope)
	default: return value, nil
	}
}

// renderInterpolatedString replaces placeholders embedded in a larger string.
// A placeholder occupying the entire string is handled above so its native type is preserved.
func renderInterpolatedString(value string, root map[string]any, scope map[string]any) (string, error) {
	var out strings.Builder
	for len(value) > 0 {
		start := strings.Index(value, "{{")
		if start < 0 { out.WriteString(value); break }
		out.WriteString(value[:start])
		value = value[start+2:]
		end := strings.Index(value, "}}")
		if end < 0 { out.WriteString("{{"); out.WriteString(value); break }
		path := strings.TrimSpace(value[:end])
		if path == "" { return "", errors.New("template path cannot be empty") }
		var resolved any
		var found bool
		if scope != nil { resolved, found = lookup(scope, path) }
		if !found { resolved, found = lookup(root, path) }
		if !found { return "", fmt.Errorf("template path %q was not found", path) }
		switch resolved.(type) {
		case nil, map[string]any, []any:
			return "", fmt.Errorf("template path %q must resolve to a scalar when embedded in text", path)
		}
		out.WriteString(fmt.Sprint(resolved))
		value = value[end+2:]
	}
	return out.String(), nil
}

func lookup(root any, path string) (any, bool) {
	current := root
	for _, part := range strings.Split(path, ".") {
		switch node := current.(type) {
		case map[string]any:
			value, ok := node[part]; if !ok { return nil, false }; current = value
		case []any:
			index, err := strconv.Atoi(part); if err != nil || index < 0 || index >= len(node) { return nil, false }; current = node[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func equalJSON(a, b any) bool {
	aa, errA := json.Marshal(a); bb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(aa) == string(bb)
}

func validName(value string) bool {
	if value == "" || len(value) > 63 { return false }
	for i, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (i > 0 && (r == '_' || r == '-'))) { return false }
	}
	return true
}

func emit(options Options, event Event) {
	if options.Observe != nil { options.Observe(event) }
}

func wait(ctx context.Context, duration time.Duration) error {
	if duration <= 0 { return ctx.Err() }
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select { case <-ctx.Done(): return ctx.Err(); case <-timer.C: return nil }
}


func validContextPath(value string) bool {
	if value == "" || strings.TrimSpace(value) != value || strings.HasPrefix(value, ".") || strings.HasSuffix(value, ".") || strings.Contains(value, "..") { return false }
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') { return false }
	}
	return true
}

func deleteObjectPath(object map[string]any, path string) {
    parts := strings.Split(path, ".")
    current := object
    for _, part := range parts[:len(parts)-1] {
        next, ok := current[part].(map[string]any)
        if !ok { return }
        current = next
    }
    delete(current, parts[len(parts)-1])
}

func setObjectPath(object map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	current := object
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok { next = map[string]any{}; current[part] = next }
		current = next
	}
	current[parts[len(parts)-1]] = value
}

func setJoinObjectPath(object map[string]any, path string, value any) error {
	parts := strings.Split(path, ".")
	current := object
	for _, part := range parts[:len(parts)-1] {
		raw, exists := current[part]
		if exists {
			next, ok := raw.(map[string]any)
			if !ok { return fmt.Errorf("join target path %q conflicts with existing non-object field %q", path, part) }
			current = next
			continue
		}
		next := map[string]any{}
		current[part] = next
		current = next
	}
	last := parts[len(parts)-1]
	if _, exists := current[last]; exists { return fmt.Errorf("join target path %q already exists", path) }
	current[last] = value
	return nil
}


func executeJoin(root any, policy *JoinPolicy) ([]any, error) {
	leftValue, ok := lookup(root, policy.Left)
	if !ok { return nil, fmt.Errorf("join left path %q was not found", policy.Left) }
	rightValue, ok := lookup(root, policy.Right)
	if !ok { return nil, fmt.Errorf("join right path %q was not found", policy.Right) }
	left, ok := leftValue.([]any)
	if !ok { return nil, fmt.Errorf("join left path %q must be an array", policy.Left) }
	right, ok := rightValue.([]any)
	if !ok { return nil, fmt.Errorf("join right path %q must be an array", policy.Right) }
	index := make(map[string][]any, len(right))
	for i, item := range right {
		object, ok := item.(map[string]any)
		if !ok { return nil, fmt.Errorf("join right item %d must be an object", i) }
		key, err := joinCompositeKey(object, policy.RightKeys)
		if err != nil { return nil, fmt.Errorf("join right item %d: %w", i, err) }
		index[key] = append(index[key], item)
	}
	out := make([]any, 0, len(left))
	for i, item := range left {
		object, ok := item.(map[string]any)
		if !ok { return nil, fmt.Errorf("join left item %d must be an object", i) }
		key, err := joinCompositeKey(object, policy.LeftKeys)
		if err != nil { return nil, fmt.Errorf("join left item %d: %w", i, err) }
		matches := index[key]
		if policy.Cardinality == "one" && len(matches) > 1 { return nil, fmt.Errorf("join expected at most one right match for left item %d but found %d", i, len(matches)) }
		if len(matches) == 0 && policy.Type == "inner" { continue }
		copyValue, err := cloneJSONValue(object)
		if err != nil { return nil, fmt.Errorf("copy join left item %d: %w", i, err) }
		copyObject := copyValue.(map[string]any)
		if _, exists := lookup(copyObject, policy.Target); exists { return nil, fmt.Errorf("join target path %q already exists on left item %d", policy.Target, i) }
		if policy.Cardinality == "many" {
			copied := make([]any, 0, len(matches))
			for _, match := range matches { value, err := cloneJSONValue(match); if err != nil { return nil, err }; copied = append(copied, value) }
			if err := setJoinObjectPath(copyObject, policy.Target, copied); err != nil { return nil, err }
		} else if len(matches) == 1 {
			value, err := cloneJSONValue(matches[0]); if err != nil { return nil, err }
			if err := setJoinObjectPath(copyObject, policy.Target, value); err != nil { return nil, err }
		}
		out = append(out, copyObject)
	}
	return out, nil
}

func joinCompositeKey(object map[string]any, paths []string) (string, error) {
	parts := make([]string, 0, len(paths))
	for _, path := range paths {
		value, ok := lookup(object, path)
		if !ok || value == nil { return "", fmt.Errorf("join key path %q is missing or null", path) }
		switch value.(type) { case map[string]any, []any: return "", fmt.Errorf("join key path %q must be a scalar", path) }
		encoded, err := json.Marshal(value); if err != nil { return "", err }
		parts = append(parts, string(encoded))
	}
	return strings.Join(parts, "\x1f"), nil
}

func cloneJSONValue(value any) (any, error) {
	encoded, err := json.Marshal(value); if err != nil { return nil, err }
	var cloned any
	if err := json.Unmarshal(encoded, &cloned); err != nil { return nil, err }
	return cloned, nil
}
