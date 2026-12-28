package providerhttp

import (
	"encoding/json"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

func TestDeclarativeResponseCollectionMapping(t *testing.T) {
	op:=providerconfig.Operation{ResponseCollectionPath:"data.items",ResponseItemMapping:map[string]string{
		"id":"sku","product_id":"sku","available":"enabled","attributes":"spec",
	}}
	got,err:=normalizeResponse(op,[]byte(`{"data":{"items":[{"sku":"vm-1","enabled":true,"spec":{"cpu":2}}]}}`),true)
	if err!=nil { t.Fatal(err) }
	var result struct { Offers []map[string]any `json:"items"` }
	if err:=json.Unmarshal(got,&result); err!=nil { t.Fatal(err) }
	if len(result.Offers)!=1 || result.Offers[0]["product_id"]!="vm-1" { t.Fatalf("unexpected mapping: %s",got) }
}

func TestDeclarativeRequestMapping(t *testing.T) {
	payload,err:=requestPayload(providerconfig.Operation{RequestMapping:map[string]string{"sku":"offer.product_id","count":"request.quantity"}},map[string]any{"request":map[string]any{"quantity":2},"offer":map[string]any{"product_id":"vm-1"}})
	if err!=nil { t.Fatal(err) }
	object:=payload.(map[string]any)
	if object["sku"]!="vm-1" || object["count"]!=float64(2) { t.Fatalf("unexpected payload: %#v",object) }
}

func TestQueryParameterMapping(t *testing.T) {
	values,err:=queryParameters(providerconfig.Operation{QueryMapping:map[string]string{"region":"request.requirements.region","count":"request.quantity"}},map[string]any{"request":map[string]any{"requirements":map[string]any{"region":"us"},"quantity":2}})
	if err!=nil { t.Fatal(err) }
	if values["region"]!="us" || values["count"]!="2" { t.Fatalf("unexpected query mapping: %#v",values) }
}

func TestOptionalRequestMappingOmitsMissingAndPreservesTypes(t *testing.T) {
	op:=providerconfig.Operation{
		RequestMapping:map[string]string{"region":"request.requirements.region","plan":"offer.product_id"},
		OptionalRequestMapping:map[string]string{
			"enable_ipv6":"request.parameters.enable_ipv6",
			"ssh_key_ids":"request.parameters.ssh_key_ids",
			"snapshot_id":"request.parameters.snapshot_id",
		},
	}
	source:=map[string]any{
		"request":map[string]any{
			"requirements":map[string]any{"region":"nrt"},
			"parameters":map[string]any{"enable_ipv6":false,"ssh_key_ids":[]any{"key-1"}},
		},
		"offer":map[string]any{"product_id":"vc2-1c-1gb"},
	}
	payload,err:=requestPayload(op,source)
	if err!=nil { t.Fatal(err) }
	object:=payload.(map[string]any)
	if object["region"]!="nrt" || object["plan"]!="vc2-1c-1gb" { t.Fatalf("required fields missing: %#v",object) }
	if value,ok:=object["enable_ipv6"].(bool); !ok || value { t.Fatalf("boolean type/value not preserved: %#v",object["enable_ipv6"]) }
	if value,ok:=object["ssh_key_ids"].([]any); !ok || len(value)!=1 || value[0]!="key-1" { t.Fatalf("array type/value not preserved: %#v",object["ssh_key_ids"]) }
	if _,ok:=object["snapshot_id"]; ok { t.Fatalf("missing optional field should be omitted: %#v",object) }
}

func TestResponseMappingSupportsArrayIndex(t *testing.T) {
	op := providerconfig.Operation{ResponseMapping: map[string]string{
		"id": "InstanceIdSets.InstanceIdSet.0.InstanceId",
	}}
	got, err := normalizeResponse(op, []byte(`{"InstanceIdSets":{"InstanceIdSet":[{"InstanceId":"i-abc"}]}}`), false)
	if err != nil { t.Fatal(err) }
	var result map[string]any
	if err := json.Unmarshal(got, &result); err != nil { t.Fatal(err) }
	if result["id"] != "i-abc" { t.Fatalf("unexpected array mapping: %s", got) }
}


func TestDeclarativeResponseCollectionUsesConfiguredOutputName(t *testing.T) {
	op := providerconfig.Operation{
		ResponseCollectionPath: "instances",
		ResponseCollectionName: "resources",
		ResponseItemMapping: map[string]string{"id": "id", "status": "state"},
	}
	got, err := normalizeResponse(op, []byte(`{"instances":[{"id":"i-1","state":"active"}]}`), true)
	if err != nil { t.Fatal(err) }
	var result map[string]json.RawMessage
	if err := json.Unmarshal(got, &result); err != nil { t.Fatal(err) }
	if _, ok := result["resources"]; !ok { t.Fatalf("configured collection name missing: %s", got) }
	if _, ok := result["offers"]; ok { t.Fatalf("hard-coded offers key should not be present: %s", got) }
}

func TestResponseValueMappingsNormalizeNumericStatus(t *testing.T) {
	op:=providerconfig.Operation{
		ResponseMapping:map[string]string{"id":"data.id","status":"data.status"},
		ResponseValueMappings:map[string]map[string]string{"status":{"1":"active","0":"inactive"}},
	}
	got,err:=normalizeResponse(op,[]byte(`{"data":{"id":"proxy-1","status":1}}`),false)
	if err!=nil { t.Fatal(err) }
	var resource struct { ID string `json:"id"`; Status string `json:"status"` }
	if err:=json.Unmarshal(got,&resource); err!=nil { t.Fatal(err) }
	if resource.ID!="proxy-1" || resource.Status!="active" { t.Fatalf("unexpected normalized resource: %s",got) }
	unknown,err:=normalizeResponse(op,[]byte(`{"data":{"id":"proxy-1","status":9}}`),false)
	if err!=nil { t.Fatal(err) }
	if err:=json.Unmarshal(unknown,&resource); err==nil { t.Fatal("unknown numeric status must not silently normalize to an active state") }
}

func TestResponseUnixTimestampFieldsNormalizeSecondsAndMilliseconds(t *testing.T) {
	op:=providerconfig.Operation{
		ResponseMapping:map[string]string{"expires_at":"data.expiry"},
		ResponseUnixTimestampFields:[]string{"expires_at"},
	}
	for _,tc:=range []struct{input string; want string}{
		{`{"data":{"expiry":1800000000}}`,"2027-01-15T08:00:00Z"},
		{`{"data":{"expiry":1800000000000}}`,"2027-01-15T08:00:00Z"},
	} {
		got,err:=normalizeResponse(op,[]byte(tc.input),false)
		if err!=nil { t.Fatal(err) }
		var result struct { ExpiresAt string `json:"expires_at"` }
		if err:=json.Unmarshal(got,&result); err!=nil { t.Fatal(err) }
		if result.ExpiresAt!=tc.want { t.Fatalf("got %q, want %q",result.ExpiresAt,tc.want) }
	}
}


func TestFieldLabelsPreserveOriginalValuesAndSupportArrays(t *testing.T) {
	op:=providerconfig.Operation{ResponseCollectionPath:"data.items",ResponseCollectionName:"offers",ResponseItemMapping:map[string]string{
		"id":"id","region":"region","regions":"regions",
	},FieldLabels:map[string]map[string]string{
		"offers[].region":{"us-west-1":"美国西部","us-east-1":"美国东部"},
		"offers[].regions":{"eu-west-1":"欧洲西部","ap-south-1":"亚太南部"},
	}}
	got,err:=normalizeResponse(op,[]byte(`{"data":{"items":[{"id":"a","region":"us-west-1","regions":["eu-west-1","unknown"]},{"id":"b","region":"us-east-1","regions":["ap-south-1"]}]}}`),true)
	if err!=nil { t.Fatal(err) }
	var result map[string]any
	if err:=json.Unmarshal(got,&result);err!=nil { t.Fatal(err) }
	offers:=result["offers"].([]any)
	first:=offers[0].(map[string]any)
	if first["region"]!="us-west-1" { t.Fatalf("raw scalar value changed: %#v",first["region"]) }
	display:=result["_display"].(map[string]any)
	displayOffers:=display["offers"].([]any)
	firstDisplay:=displayOffers[0].(map[string]any)
	if firstDisplay["region"].(map[string]any)["label"]!="美国西部" { t.Fatalf("scalar label missing: %#v",firstDisplay) }
	labels:=firstDisplay["regions"].(map[string]any)["labels"].([]any)
	if len(labels)!=2 || labels[0]!="欧洲西部" || labels[1]!="unknown" { t.Fatalf("array labels should align and fall back to raw values: %#v",labels) }
}

func TestFieldLabelsSupportNestedObjectArrays(t *testing.T) {
	op:=providerconfig.Operation{ResponseMapping:map[string]string{"network":"data.network"},FieldLabels:map[string]map[string]string{
		"network.regions[].id":{"us-west-1":"美国西部","eu-west-1":"欧洲西部"},
		"network.regions[].types":{"premium":"优质线路","standard":"标准线路"},
	}}
	got,err:=normalizeResponse(op,[]byte(`{"data":{"network":{"regions":[{"id":"us-west-1","types":["premium","standard"]},{"id":"eu-west-1","types":["unknown"]}]}}}`),false)
	if err!=nil { t.Fatal(err) }
	var result map[string]any
	if err:=json.Unmarshal(got,&result);err!=nil { t.Fatal(err) }
	network:=result["_display"].(map[string]any)["network"].(map[string]any)
	regions:=network["regions"].([]any)
	first:=regions[0].(map[string]any)
	if first["id"].(map[string]any)["label"]!="美国西部" { t.Fatalf("nested object-array label missing: %#v",first) }
	types:=first["types"].(map[string]any)["labels"].([]any)
	if len(types)!=2 || types[0]!="优质线路" || types[1]!="标准线路" { t.Fatalf("nested scalar-array labels missing: %#v",types) }
	second:=regions[1].(map[string]any)
	if second["id"].(map[string]any)["label"]!="欧洲西部" { t.Fatalf("second nested label missing: %#v",second) }
}


func TestResponseCollectionPreservesMappedRootFields(t *testing.T) {
	op := providerconfig.Operation{
		ResponseMapping: map[string]string{"currency":"currency", "prices":"prices", "volume_discounts":"volume_discounts"},
		ResponseDefaults: map[string]any{"source":"provider"},
		ResponseCollectionPath: "isps",
		ResponseCollectionName: "offers",
		ResponseItemMapping: map[string]string{"id":"pool", "days":"days"},
	}
	got, err := normalizeResponse(op, []byte(`{"currency":"USD","prices":[{"days":1,"price_per_ip":0.99}],"volume_discounts":[{"from_ips":25,"percent_off":8}],"isps":[{"pool":"us-verizon","days":[1,7,30]}]}`), true)
	if err != nil { t.Fatal(err) }
	var result map[string]any
	if err := json.Unmarshal(got, &result); err != nil { t.Fatal(err) }
	if result["currency"] != "USD" || result["source"] != "provider" { t.Fatalf("root fields/defaults missing: %s", got) }
	if len(result["prices"].([]any)) != 1 || len(result["volume_discounts"].([]any)) != 1 { t.Fatalf("root arrays missing: %s", got) }
	offers := result["offers"].([]any)
	if len(offers) != 1 || offers[0].(map[string]any)["id"] != "us-verizon" { t.Fatalf("collection mapping missing: %s", got) }
}
