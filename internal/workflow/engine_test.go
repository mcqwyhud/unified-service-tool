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
	inputs  []json.RawMessage
}

func (f *fakeRunner) OperationEffect(name string) (string, error) {
	effect, ok := f.effects[name]
	if !ok { return "", fmt.Errorf("unknown operation %s", name) }
	return effect, nil
}

func (f *fakeRunner) RunOperation(_ context.Context, name string, input json.RawMessage) (json.RawMessage, error) {
	f.calls = append(f.calls, name)
	f.inputs = append(f.inputs, append(json.RawMessage(nil), input...))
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


func TestRenderEmbeddedScalarPlaceholders(t *testing.T) {
	root := map[string]any{"option": float64(30), "unit": "天", "enabled": true}
	for input, want := range map[string]string{
		"{{option}} 天": "30 天",
		"使用期限 {{option}} 天": "使用期限 30 天",
		"{{option}} {{unit}}": "30 天",
		"UDP {{enabled}}": "UDP true",
	} {
		got, err := render(input, root)
		if err != nil { t.Fatalf("render %q: %v", input, err) }
		if got != want { t.Fatalf("render %q = %#v, want %q", input, got, want) }
	}
}

func TestRenderWholePlaceholderPreservesNativeType(t *testing.T) {
	root := map[string]any{"option": float64(30)}
	got, err := render("{{option}}", root)
	if err != nil { t.Fatal(err) }
	if got != float64(30) { t.Fatalf("whole placeholder must preserve numeric type, got %#v (%T)", got, got) }
}

func TestRenderEmbeddedPlaceholderRejectsMissingAndCompositeValues(t *testing.T) {
	for _, root := range []map[string]any{
		{"option": map[string]any{"days": 30}},
		{"option": []any{30, 90}},
		{},
	} {
		if _, err := render("期限 {{option}} 天", root); err == nil { t.Fatalf("expected embedded placeholder error for %#v", root) }
	}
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


func TestForEachStaticValuesCollectsNestedOfferArrays(t *testing.T) {
	results := make([]json.RawMessage, 8)
	for i := range results {
		results[i] = json.RawMessage(`{"offers":[{"id":"region-a"},{"id":"region-b"}]}`)
	}
	runner := &fakeRunner{
		effects: map[string]string{"discover": "read"},
		results: map[string][]json.RawMessage{"discover": results},
	}
	combinations := []any{
		map[string]any{"proxy_format":"StaticNativeISPIP","days":30},
		map[string]any{"proxy_format":"StaticNativeISPIP","days":90},
		map[string]any{"proxy_format":"StaticNativeISPIP","days":180},
		map[string]any{"proxy_format":"StaticNativeISPIP","days":360},
		map[string]any{"proxy_format":"StaticBroadcastISPIP","days":30},
		map[string]any{"proxy_format":"StaticBroadcastISPIP","days":90},
		map[string]any{"proxy_format":"StaticBroadcastISPIP","days":180},
		map[string]any{"proxy_format":"StaticBroadcastISPIP","days":360},
	}
	definition := Definition{
		Version: "1",
		Steps: []Step{{
			ID: "discover",
			Operation: "discover",
			ForEachValues: combinations,
			Input: map[string]any{"parameters": "{{item}}"},
			Collect: "offers",
			CollectItemFields: map[string]string{"attributes.proxy_format.value":"item.proxy_format","attributes.term_days.value":"item.days"},
			CollectItemIDFrom: []string{"item.proxy_format","item.days","offer.id"},
		}},
		Output: map[string]any{"offers": "{{steps.discover}}"},
	}
	result, err := Execute(context.Background(), definition, json.RawMessage(`{}`), runner, Options{})
	if err != nil { t.Fatal(err) }
	encoded, err := json.Marshal(result.Output)
	if err != nil { t.Fatal(err) }
	var output struct { Offers []map[string]any `json:"offers"` }
	if err := json.Unmarshal(encoded, &output); err != nil { t.Fatal(err) }
	if len(runner.calls) != 8 { t.Fatalf("expected 8 provider calls, got %d", len(runner.calls)) }
	if len(output.Offers) != 16 { t.Fatalf("expected 16 flattened offers, got %d: %s", len(output.Offers), encoded) }
	if output.Offers[0]["id"] != "StaticNativeISPIP:30:region-a" {
		t.Fatalf("expected combination-specific offer id, got %#v", output.Offers[0]["id"])
	}
	attributes := output.Offers[0]["attributes"].(map[string]any)
	if attributes["proxy_format"].(map[string]any)["value"] != "StaticNativeISPIP" || attributes["term_days"].(map[string]any)["value"] != float64(30) {
		t.Fatalf("expected iteration parameters to be attached to each offer, got %#v", attributes)
	}
	var firstInput map[string]any
	if err := json.Unmarshal(runner.inputs[0], &firstInput); err != nil { t.Fatal(err) }
	parameters := firstInput["parameters"].(map[string]any)
	if parameters["proxy_format"] != "StaticNativeISPIP" || parameters["days"] != float64(30) {
		t.Fatalf("unexpected first combination input: %#v", firstInput)
	}
	var lastInput map[string]any
	if err := json.Unmarshal(runner.inputs[7], &lastInput); err != nil { t.Fatal(err) }
	lastParameters := lastInput["parameters"].(map[string]any)
	if lastParameters["proxy_format"] != "StaticBroadcastISPIP" || lastParameters["days"] != float64(360) {
		t.Fatalf("unexpected last combination input: %#v", lastInput)
	}
}


func TestForEachMatrixExpandsDimensionsWithoutHandEnumeratingCombinations(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"discover": "read"},
		results: map[string][]json.RawMessage{"discover": {
			json.RawMessage(`{"ok":true}`), json.RawMessage(`{"ok":true}`),
			json.RawMessage(`{"ok":true}`), json.RawMessage(`{"ok":true}`),
		}},
	}
	definition := Definition{
		Version: "1",
		Steps: []Step{{
			ID: "matrix", Operation: "discover",
			ForEachMatrix: map[string][]any{
				"proxy_format": {"native", "broadcast"},
				"days": {30, 90},
			},
			Input: map[string]any{"parameters": "{{item}}"},
		}},
		Output: map[string]any{"results": "{{steps.matrix}}"},
	}
	if err := definition.Validate(); err != nil { t.Fatal(err) }
	if _, err := Execute(context.Background(), definition, json.RawMessage(`{}`), runner, Options{}); err != nil { t.Fatal(err) }
	if len(runner.calls) != 4 { t.Fatalf("expected 4 calls, got %d", len(runner.calls)) }
	got := map[string]bool{}
	for _, raw := range runner.inputs {
		var input map[string]map[string]any
		if err := json.Unmarshal(raw, &input); err != nil { t.Fatal(err) }
		p := input["parameters"]
		got[fmt.Sprintf("%v:%v", p["proxy_format"], p["days"])] = true
	}
	for _, want := range []string{"native:30", "native:90", "broadcast:30", "broadcast:90"} {
		if !got[want] { t.Fatalf("missing matrix combination %s: %#v", want, got) }
	}
}

func TestForEachMatrixRejectsEmptyAndOversizedDimensions(t *testing.T) {
	for _, matrix := range []map[string][]any{
		{},
		{"region": {}},
		{"a": make([]any, 101), "b": make([]any, 10)},
	} {
		definition := Definition{Version: "1", Steps: []Step{{ID: "matrix", Operation: "discover", ForEachMatrix: matrix}}, Output: map[string]any{"ok": true}}
		if err := definition.Validate(); err == nil { t.Fatalf("expected invalid matrix to be rejected: %#v", matrix) }
	}
}

func TestForEachCollectRejectsInvalidCollectionAndIterationSources(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"discover":"read"},
		results: map[string][]json.RawMessage{"discover": {json.RawMessage(`{"offers":"not-an-array"}`)}},
	}
	definition := Definition{
		Version:"1",
		Steps:[]Step{{ID:"discover",Operation:"discover",ForEachValues:[]any{"one"},Input:map[string]any{},Collect:"offers"}},
		Output:map[string]any{"offers":"{{steps.discover}}"},
	}
	if _, err := Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{}); err == nil {
		t.Fatal("expected collect to reject a non-array response")
	}
	invalid := Definition{
		Version:"1",
		Steps:[]Step{{ID:"discover",Operation:"discover",ForEach:"input.ids",ForEachValues:[]any{"one"},Input:map[string]any{},Collect:"offers"}},
		Output:map[string]any{"offers":"{{steps.discover}}"},
	}
	if err := invalid.Validate(); err == nil { t.Fatal("expected mutually exclusive iteration sources to be rejected") }
}


func TestForEachCollectGroupsProductsAndMergesVariants(t *testing.T) {
    runner := &fakeRunner{
        effects: map[string]string{"discover":"read"},
        results: map[string][]json.RawMessage{
            "discover": {
                json.RawMessage(`{"offers":[{"id":"us","name":"United States","attributes":{"purchase_price":{"value":2}}}]}`),
                json.RawMessage(`{"offers":[{"id":"us","name":"United States","attributes":{"purchase_price":{"value":3}}},{"id":"ca","name":"Canada","attributes":{"purchase_price":{"value":4}}}]}`),
            },
        },
    }
    definition := Definition{
        Version:"1",
        Steps:[]Step{{
            ID:"discover", Operation:"discover",
            ForEachValues:[]any{map[string]any{"format":"native","days":30},map[string]any{"format":"broadcast","days":90}},
            Input:map[string]any{"parameters":"{{item}}"}, Collect:"offers",
            CollectGroupBy:[]string{"offer.id"}, CollectGroupIDFrom:[]string{"offer.id"},
            CollectGroupExcludeFields:[]string{"attributes.purchase_price"},
            CollectVariantPath:"skus", CollectVariantIDFrom:[]string{"item.format","item.days"},
            CollectVariantFields:map[string]string{"specs.format":"item.format","specs.days":"item.days","purchase_price.value":"offer.attributes.purchase_price.value"},
        }},
        Output:map[string]any{"products":"{{steps.discover}}"},
    }
    result, err := Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{})
    if err != nil { t.Fatal(err) }
    encoded, _ := json.Marshal(result.Output)
    expected := `{"products":[{"attributes":{},"id":"us","name":"United States","skus":[{"id":"native:30","purchase_price":{"value":2},"specs":{"days":30,"format":"native"}},{"id":"broadcast:90","purchase_price":{"value":3},"specs":{"days":90,"format":"broadcast"}}]},{"attributes":{},"id":"ca","name":"Canada","skus":[{"id":"broadcast:90","purchase_price":{"value":4},"specs":{"days":90,"format":"broadcast"}}]}]}`
    if string(encoded) != expected { t.Fatalf("unexpected grouped output: %s", encoded) }
}


func TestJoinOneToManyUsesCompositeKeysAndPreservesLeftRows(t *testing.T) {
	runner := &fakeRunner{effects: map[string]string{}}
	definition := Definition{Version: "1", Steps: []Step{{
		ID: "joined",
		Join: &JoinPolicy{
			Left: "input.isps", Right: "input.prices",
			LeftKeys: []string{"pool_id", "days"}, RightKeys: []string{"pool", "term"},
			Type: "left", Cardinality: "many", Target: "price_options",
		},
	}}, Output: "{{steps.joined}}"}
	input := json.RawMessage(`{"isps":[{"pool_id":"a","days":30},{"pool_id":"b","days":30}],"prices":[{"pool":"a","term":30,"amount":2},{"pool":"a","term":30,"amount":3}]}`)
	result, err := Execute(context.Background(), definition, input, runner, Options{})
	if err != nil { t.Fatal(err) }
	encoded, _ := json.Marshal(result.Output)
	expected := `[{"days":30,"pool_id":"a","price_options":[{"amount":2,"pool":"a","term":30},{"amount":3,"pool":"a","term":30}]},{"days":30,"pool_id":"b","price_options":[]}]`
	if string(encoded) != expected { t.Fatalf("unexpected join result: %s", encoded) }
}

func TestJoinInnerAndOneToOneRejectsAmbiguousMatches(t *testing.T) {
	root := map[string]any{"steps": map[string]any{
		"left": []any{map[string]any{"id": "a"}, map[string]any{"id": "b"}},
		"right": []any{map[string]any{"ref": "a", "value": 1}, map[string]any{"ref": "a", "value": 2}},
	}}
	policy := &JoinPolicy{Left:"steps.left", Right:"steps.right", LeftKeys:[]string{"id"}, RightKeys:[]string{"ref"}, Type:"inner", Cardinality:"one", Target:"detail"}
	if _, err := executeJoin(root, policy); err == nil { t.Fatal("expected one-to-one join to reject duplicate matches") }
	policy.Cardinality = "many"
	joined, err := executeJoin(root, policy)
	if err != nil { t.Fatal(err) }
	if len(joined) != 1 { t.Fatalf("inner join should drop unmatched rows, got %d", len(joined)) }
}

func TestJoinValidationRejectsInvalidKeyConfiguration(t *testing.T) {
	definition := Definition{Version:"1", Steps:[]Step{{ID:"join", Join:&JoinPolicy{
		Left:"steps.left", Right:"steps.right", LeftKeys:[]string{"id"}, RightKeys:[]string{"ref","other"},
		Type:"left", Cardinality:"many", Target:"matched",
	}}}, Output:map[string]any{"items":"{{steps.join}}"}}
	if err := definition.Validate(); err == nil { t.Fatal("expected mismatched key lists to be rejected") }
}


func TestExecuteJoinsIndependentArraysOneToMany(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"isps":"read", "prices":"read"},
		results: map[string][]json.RawMessage{
			"isps": {json.RawMessage(`[{"pool":"pool-a","isp":"ISP A"},{"pool":"pool-b","isp":"ISP B"}]`)},
			"prices": {json.RawMessage(`[{"pool_id":"pool-a","days":7,"price":2},{"pool_id":"pool-a","days":30,"price":5},{"pool_id":"pool-b","days":7,"price":3}]`)},
		},
	}
	definition := Definition{Version:"1", Steps:[]Step{
		{ID:"isps", Operation:"isps"},
		{ID:"prices", Operation:"prices"},
		{ID:"attach_prices", Join:&JoinPolicy{
			Left:"steps.isps", Right:"steps.prices",
			LeftKeys:[]string{"pool"}, RightKeys:[]string{"pool_id"},
			Type:"left", Cardinality:"many", Target:"price_options",
		}},
	}, Output:map[string]any{"products":"{{steps.attach_prices}}"}}
	result, err := Execute(context.Background(), definition, json.RawMessage(`{}`), runner, Options{})
	if err != nil { t.Fatal(err) }
	encoded, err := json.Marshal(result.Output)
	if err != nil { t.Fatal(err) }
	expected := `{"products":[{"isp":"ISP A","pool":"pool-a","price_options":[{"days":7,"pool_id":"pool-a","price":2},{"days":30,"pool_id":"pool-a","price":5}]},{"isp":"ISP B","pool":"pool-b","price_options":[{"days":7,"pool_id":"pool-b","price":3}]}]}`
	if string(encoded) != expected { t.Fatalf("unexpected join output: %s", encoded) }
	if len(runner.calls) != 2 { t.Fatalf("join step must not call provider operations: %v", runner.calls) }
}

func TestExecuteJoinRejectsDuplicateOneToOneMatches(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"left":"read", "right":"read"},
		results: map[string][]json.RawMessage{
			"left": {json.RawMessage(`[{"id":"a"}]`)},
			"right": {json.RawMessage(`[{"ref":"a"},{"ref":"a"}]`)},
		},
	}
	definition := Definition{Version:"1", Steps:[]Step{
		{ID:"left", Operation:"left"},
		{ID:"right", Operation:"right"},
		{ID:"join", Join:&JoinPolicy{Left:"steps.left",Right:"steps.right",LeftKeys:[]string{"id"},RightKeys:[]string{"ref"},Type:"left",Cardinality:"one",Target:"price"}},
	}, Output:"{{steps.join}}"}
	if _, err := Execute(context.Background(), definition, json.RawMessage(`{}`), runner, Options{}); err == nil {
		t.Fatal("expected duplicate one-to-one join matches to fail")
	}
}

func TestDefinitionRejectsConditionalJoin(t *testing.T) {
	definition := Definition{Version:"1", Steps:[]Step{{
		ID:"join",
		Join:&JoinPolicy{Left:"steps.a",Right:"steps.b",LeftKeys:[]string{"id"},RightKeys:[]string{"id"},Type:"left",Cardinality:"one",Target:"match"},
		When:&Condition{Path:"input.enabled",Equals:true},
	}}, Output:true}
	if err := definition.Validate(); err == nil { t.Fatal("expected conditional join to be rejected") }
}


func TestExecuteJoinDoesNotOverwriteExistingTarget(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"left":"read", "right":"read"},
		results: map[string][]json.RawMessage{
			"left": {json.RawMessage(`[{"id":"a","prices":"keep-existing"}]`)},
			"right": {json.RawMessage(`[{"ref":"a","price":10}]`)},
		},
	}
	definition := Definition{Version:"1", Steps:[]Step{
		{ID:"left",Operation:"left"},
		{ID:"right",Operation:"right"},
		{ID:"join",Join:&JoinPolicy{Left:"steps.left",Right:"steps.right",LeftKeys:[]string{"id"},RightKeys:[]string{"ref"},Type:"left",Cardinality:"many",Target:"prices"}},
	},Output:"{{steps.join}}"}
	if _,err:=Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{});err==nil {
		t.Fatal("expected join target collision to fail rather than overwrite existing data")
	}
}


func TestGenericOutputExpressionsMapUniqueAndIndex(t *testing.T) {
	runner := &fakeRunner{effects: map[string]string{"catalog":"read"}, results: map[string][]json.RawMessage{
		"catalog": {json.RawMessage(`{"records":[{"region":"US","id":"a","price":4.8},{"region":"JP","id":"b","price":8.8},{"region":"US","id":"c","price":5.2}]}`)},
	}}
	unique := map[string]any{"$unique":map[string]any{"from":"{{steps.catalog.records}}","select":"region"}}
	definition := Definition{Version:"1", Steps:[]Step{{ID:"catalog",Operation:"catalog"}}, Output:map[string]any{
		"data":map[string]any{"$map":map[string]any{
			"from":"{{steps.catalog.records}}","as":"record",
			"value":[]any{
				map[string]any{"$index":map[string]any{"values":unique,"value":"{{record.region}}"}},
				"{{record.id}}","{{record.price}}",
			},
		}},
		"regions":map[string]any{"$map":map[string]any{"from":unique,"as":"region","value":"{{region}}"}},
	}}
	result,err:=Execute(context.Background(),definition,json.RawMessage(`{}`),runner,Options{})
	if err!=nil { t.Fatal(err) }
	encoded,err:=json.Marshal(result.Output); if err!=nil { t.Fatal(err) }
	var output map[string]any; if err:=json.Unmarshal(encoded,&output); err!=nil { t.Fatal(err) }
	rows:=output["data"].([]any)
	if len(rows)!=3 { t.Fatalf("expected three source rows, got %s",encoded) }
	first:=rows[0].([]any); second:=rows[1].([]any); third:=rows[2].([]any)
	if first[0]!=float64(0)||second[0]!=float64(1)||third[0]!=float64(0) { t.Fatalf("unexpected indexes: %#v",rows) }
	regions:=output["regions"].([]any)
	if len(regions)!=2||regions[0]!="US"||regions[1]!="JP" { t.Fatalf("unique must preserve first-seen order: %#v",regions) }
	if first[2]!=float64(4.8) { t.Fatalf("native numeric value was not preserved: %#v",first) }
}

func TestGenericOutputExpressionsFlatMapFlattensNestedArrays(t *testing.T) {
	root:=map[string]any{"steps":map[string]any{"parents":[]any{
		map[string]any{"id":"p1","children":[]any{map[string]any{"id":"a"},map[string]any{"id":"b"}}},
		map[string]any{"id":"p2","children":[]any{map[string]any{"id":"c"}}},
	}}}
	expression:=map[string]any{"$flat_map":map[string]any{
		"from":"{{steps.parents}}","as":"parent",
		"value":map[string]any{"$map":map[string]any{
			"from":"{{parent.children}}","as":"child",
			"value":[]any{"{{parent.id}}","{{child.id}}"},
		}},
	}}
	got,err:=render(expression,root);if err!=nil{t.Fatal(err)}
	rows:=got.([]any)
	if len(rows)!=3 { t.Fatalf("expected three flattened rows, got %#v",rows) }
	if rows[0].([]any)[0]!="p1"||rows[2].([]any)[1]!="c" { t.Fatalf("unexpected flattened rows: %#v",rows) }
}

func TestGenericOutputExpressionsGetAndLookup(t *testing.T) {
	root:=map[string]any{"record":map[string]any{"region":"US","price":12,"status":float64(0)}}
	value:=map[string]any{
		"present":map[string]any{"$get":map[string]any{"from":"{{record}}","path":"price","default":0}},
		"missing":map[string]any{"$get":map[string]any{"from":"{{record}}","path":"unknown","default":nil}},
		"label":map[string]any{"$lookup":map[string]any{"from":map[string]any{"US":"美国"},"key":"{{record.region}}","default":"{{record.region}}"}},
		"numeric":map[string]any{"$lookup":map[string]any{"from":map[string]any{"0":"不支持"},"key":"{{record.status}}"}},
	}
	got,err:=render(value,root);if err!=nil{t.Fatal(err)}
	result:=got.(map[string]any)
	if result["present"]!=12 || result["missing"]!=nil || result["label"]!="美国" || result["numeric"]!="不支持" { t.Fatalf("unexpected get/lookup result: %#v",result) }
}

func TestGenericOutputExpressionsRejectMissingIndexAndInvalidMapSource(t *testing.T) {
	root:=map[string]any{"steps":map[string]any{"items":[]any{map[string]any{"region":"US"}}}}
	_,err:=render(map[string]any{"$index":map[string]any{"values":[]any{"US"},"value":"CA"}},root)
	if err==nil { t.Fatal("expected missing index value to fail") }
	_,err=render(map[string]any{"$map":map[string]any{"from":"{{steps.missing}}","as":"item","value":"{{item}}"}},root)
	if err==nil { t.Fatal("expected invalid map source to fail") }
}

func TestExecuteCollectsInvariantRootFieldsSeparately(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"discover":"read"},
		results: map[string][]json.RawMessage{"discover":{
			json.RawMessage(`{"currency":"USD","prices":[{"days":1,"price":0.99}],"offers":[{"id":"pool-a","days":1}]}`),
			json.RawMessage(`{"currency":"USD","prices":[{"days":1,"price":0.99}],"offers":[{"id":"pool-a","days":7}]}`),
		}},
	}
	definition := Definition{Version:"1", Steps:[]Step{{
		ID:"catalog", Operation:"discover",
		ForEachValues: []any{map[string]any{"days":1}, map[string]any{"days":7}},
		Input: map[string]any{"days":"{{item.days}}"},
		Collect:"offers",
		CollectRootFields: map[string]string{"currency":"currency","prices":"prices"},
	}}, Output: map[string]any{
		"items":"{{steps.catalog.items}}",
		"pricing":"{{steps.catalog.root_fields}}",
	}}
	result, err := Execute(context.Background(), definition, json.RawMessage(`{}`), runner, Options{})
	if err != nil { t.Fatal(err) }
	encoded, err := json.Marshal(result.Output)
	if err != nil { t.Fatal(err) }
	var output map[string]any
	if err := json.Unmarshal(encoded, &output); err != nil { t.Fatal(err) }
	items := output["items"].([]any)
	pricing := output["pricing"].(map[string]any)
	if len(items) != 2 || pricing["currency"] != "USD" || len(pricing["prices"].([]any)) != 1 {
		t.Fatalf("unexpected collected output: %s", encoded)
	}
}

func TestExecuteRejectsChangingCollectedRootFields(t *testing.T) {
	runner := &fakeRunner{
		effects: map[string]string{"discover":"read"},
		results: map[string][]json.RawMessage{"discover":{
			json.RawMessage(`{"currency":"USD","offers":[]}`),
			json.RawMessage(`{"currency":"EUR","offers":[]}`),
		}},
	}
	definition := Definition{Version:"1", Steps:[]Step{{
		ID:"catalog", Operation:"discover",
		ForEachValues: []any{map[string]any{"days":1}, map[string]any{"days":7}},
		Collect:"offers", CollectRootFields:map[string]string{"currency":"currency"},
	}}, Output:map[string]any{"items":"{{steps.catalog.items}}"}}
	if _, err := Execute(context.Background(), definition, json.RawMessage(`{}`), runner, Options{}); err == nil {
		t.Fatal("expected inconsistent root fields to fail")
	}
}


func TestGenericOutputExpressionLetBindsOnceAndScopesLocally(t *testing.T) {
	root := map[string]any{"steps": map[string]any{"items": []any{map[string]any{"region": "US", "id": "a"}, map[string]any{"region": "JP", "id": "b"}, map[string]any{"region": "US", "id": "c"}}}}
	expression := map[string]any{"$let": map[string]any{"as": "records", "value": map[string]any{"$map": map[string]any{"from": "{{steps.items}}", "as": "item", "value": map[string]any{"region": "{{item.region}}", "id": "{{item.id}}"}}}, "in": map[string]any{"rows": map[string]any{"$map": map[string]any{"from": "{{records}}", "as": "record", "value": "{{record.id}}"}}, "regions": map[string]any{"$unique": map[string]any{"from": "{{records}}", "select": "region"}}}}}
	got, err := render(expression, root); if err != nil { t.Fatal(err) }
	result := got.(map[string]any); rows := result["rows"].([]any); regions := result["regions"].([]any)
	if len(rows) != 3 || rows[0] != "a" || rows[2] != "c" { t.Fatalf("unexpected rows: %#v", rows) }
	if len(regions) != 2 || regions[0] != "US" || regions[1] != "JP" { t.Fatalf("unexpected regions: %#v", regions) }
	if _, err := render("{{records}}", root); err == nil { t.Fatal("let binding must not leak outside its expression") }
}

func TestGenericOutputExpressionLetRejectsInvalidBindings(t *testing.T) {
	for _, spec := range []map[string]any{{"as": "", "value": 1, "in": "{{value}}"}, {"as": "value", "in": "{{value}}"}, {"as": "value", "value": 1}} {
		if _, err := render(map[string]any{"$let": spec}, map[string]any{}); err == nil { t.Fatalf("expected invalid let expression to fail: %#v", spec) }
	}
}