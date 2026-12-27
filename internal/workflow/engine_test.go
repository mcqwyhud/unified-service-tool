package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

type fakeRunner struct {
	effects map[string]string
	results map[string][]json.RawMessage
	failures map[string]int
	calls   []string
}

func (f *fakeRunner) OperationEffect(name string) (string, error) {
	effect, ok := f.effects[name]
	if !ok { return "", fmt.Errorf("unknown operation %s", name) }
	return effect, nil
}

func (f *fakeRunner) RunOperation(_ context.Context, name string, input json.RawMessage) (json.RawMessage, error) {
	f.calls = append(f.calls, name)
	if f.failures[name] > 0 {
		f.failures[name]--
		return nil, errors.New("temporary read failure")
	}
	queue := f.results[name]
	if len(queue) == 0 { return json.RawMessage(`{}`), nil }
	result := queue[0]
	f.results[name] = queue[1:]
	return result, nil
}

func TestExecutePassesNamedStepOutputIntoNextStep(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"lookup":"read", "details":"read"},
		results: map[string][]json.RawMessage{
			"lookup": {json.RawMessage(`{"id":"order-1","state":"ready"}`)},
			"details": {json.RawMessage(`{"resource_id":"vm-1"}`)},
		},
	}
	definition := Definition{Version:"1", Steps:[]Step{
		{ID:"order", Operation:"lookup", Input:map[string]any{"ref":"{{input.order_ref}}"}},
		{ID:"resource", Operation:"details", Input:map[string]any{"order_id":"{{steps.order.id}}"}},
	}, Output:map[string]any{"order":"{{steps.order.id}}","resource":"{{steps.resource.resource_id}}"}}
	result, err := Execute(context.Background(), definition, json.RawMessage(`{"order_ref":"customer-order"}`), runner, Options{})
	if err != nil { t.Fatal(err) }
	encoded, _ := json.Marshal(result.Output)
	if string(encoded) != `{"order":"order-1","resource":"vm-1"}` { t.Fatalf("unexpected output: %s", encoded) }
	if len(runner.calls) != 2 { t.Fatalf("expected two operations, got %v", runner.calls) }
}

func TestExecuteRejectsWriteBeforeCallingOperation(t *testing.T) {
	runner := &fakeRunner{effects:map[string]string{"charge":"write"},results:map[string][]json.RawMessage{}}
	definition := Definition{Version:"1",Steps:[]Step{{ID:"charge",Operation:"charge"}},Output:map[string]any{"ok":true}}
	_, err := Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{})
	if err == nil { t.Fatal("expected write authorization error") }
	if len(runner.calls) != 0 { t.Fatalf("write operation ran before authorization: %v",runner.calls) }
}

func TestExecuteAuthorizesWriteBeforeCallingOperation(t *testing.T) {
	runner := &fakeRunner{effects:map[string]string{"charge":"write"},results:map[string][]json.RawMessage{"charge":{json.RawMessage(`{"accepted":true}`)}}}
	authorized := false
	definition := Definition{Version:"1",Steps:[]Step{{ID:"charge",Operation:"charge"}},Output:map[string]any{"accepted":"{{steps.charge.accepted}}"}}
	_, err := Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{Authorize:func(_, effect string) error {
		authorized = true
		if effect != "write" { return errors.New("wrong effect") }
		return nil
	}})
	if err != nil { t.Fatal(err) }
	if !authorized || len(runner.calls) != 1 { t.Fatalf("authorization/call mismatch: authorized=%v calls=%v",authorized,runner.calls) }
}

func TestExecutePollsOnlyReadOperation(t *testing.T) {
	runner := &fakeRunner{
		effects:map[string]string{"status":"read"},
		results:map[string][]json.RawMessage{"status":{
			json.RawMessage(`{"state":"pending"}`),
			json.RawMessage(`{"state":"done"}`),
		}},
	}
	definition := Definition{Version:"1",Steps:[]Step{{
		ID:"wait_status",Operation:"status",
		Poll:&PollPolicy{IntervalText:"1ms",TimeoutText:"1s",MaxAttempts:3,Until:Condition{Path:"state",Equals:"done"}},
	}},Output:map[string]any{"state":"{{steps.wait_status.state}}"}}
	_, err := Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{})
	if err != nil { t.Fatal(err) }
	if len(runner.calls) != 2 { t.Fatalf("expected two polls, got %v",runner.calls) }
}


func TestExecuteRetriesReadAndHonorsCondition(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"lookup":"read", "details":"read"},
		failures: map[string]int{"lookup":1},
		results: map[string][]json.RawMessage{
			"lookup": {json.RawMessage(`{"id":"account-1","enabled":true}`)},
			"details": {json.RawMessage(`{"value":"loaded"}`)},
		},
	}
	definition := Definition{Version:"1",Steps:[]Step{
		{ID:"account",Operation:"lookup",Retry:&RetryPolicy{MaxAttempts:2,IntervalText:"0s"}},
		{ID:"details",Operation:"details",When:&Condition{Path:"steps.account.enabled",Equals:true},Input:map[string]any{"id":"{{steps.account.id}}"}},
	},Output:map[string]any{"value":"{{steps.details.value}}"}}
	_, err := Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{})
	if err != nil { t.Fatal(err) }
	if len(runner.calls) != 3 { t.Fatalf("expected one retry and conditional step, got %v",runner.calls) }
}

func TestDefinitionRejectsDuplicateStepIDsAndUnboundedRetries(t *testing.T) {
	for _, definition := range []Definition{
		{Version:"1",Steps:[]Step{{ID:"same",Operation:"read"},{ID:"same",Operation:"read"}},Output:map[string]any{"ok":true}},
		{Version:"1",Steps:[]Step{{ID:"read",Operation:"read",Retry:&RetryPolicy{MaxAttempts:99}}},Output:map[string]any{"ok":true}},
	} {
		if err := definition.Validate(); err == nil { t.Fatalf("expected invalid definition: %+v",definition) }
	}
}

func TestForEachReadOnly(t *testing.T) {
    runner := &fakeRunner{effects: map[string]string{"details":"read"}, results: map[string][]json.RawMessage{
        "details": {json.RawMessage(`{"id":"a"}`), json.RawMessage(`{"id":"b"}`)},
    }}
    definition := Definition{Version:"1", Steps:[]Step{{ID:"details", Operation:"details", ForEach:"input.ids", Input:map[string]any{"id":"{{item}}"}}}, Output:"{{steps.details}}"}
    result, err := Execute(context.Background(), definition, json.RawMessage(`{"ids":["a","b"]}`), runner, Options{})
    if err != nil { t.Fatal(err) }
    encoded, _ := json.Marshal(result.Output)
    if string(encoded) != `[{"id":"a"},{"id":"b"}]` || len(runner.calls) != 2 { t.Fatalf("unexpected result %s calls %v", encoded, runner.calls) }
}

func TestForEachRejectsWrites(t *testing.T) {
    runner := &fakeRunner{effects:map[string]string{"charge":"write"}}
    definition := Definition{Version:"1", Steps:[]Step{{ID:"charge", Operation:"charge", ForEach:"input.ids"}}, Output:true}
    _, err := Execute(context.Background(), definition, json.RawMessage(`{"ids":["a"]}`), runner, Options{Authorize:func(_, _ string) error { return nil }})
    if err == nil || len(runner.calls) != 0 { t.Fatalf("expected rejection before write, err=%v calls=%v", err, runner.calls) }
}
