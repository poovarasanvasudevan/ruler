package ruler

import (
	"reflect"
	"strings"
	"testing"
)

const sampleEvent = `{
  "version": "0",
  "id": "ddddd4-aaaa-7777-4444-345dd43cc333",
  "detail-type": "EC2 Instance State-change Notification",
  "source": "aws.ec2",
  "account": "012345679012",
  "time": "2017-10-02T16:24:49Z",
  "region": "us-east-1",
  "resources": ["arn:aws:ec2:us-east-1:123456789012:instance/i-000000aaaaaa00000"],
  "detail": {
    "c-count": 5,
    "d-count": 3,
    "x-limit": 301.8,
    "source-ip": "10.0.0.33",
    "instance-id": "i-000000aaaaaa00000",
    "state": "running"
  }
}`

func TestSampleEventRules(t *testing.T) {
	cases := []struct {
		name  string
		rule  string
		match bool
	}{
		{
			name: "exact nested and array intersection",
			rule: `{
			  "detail-type": ["EC2 Instance State-change Notification"],
			  "resources": ["arn:aws:ec2:us-east-1:123456789012:instance/i-000000aaaaaa00000"],
			  "detail": {"state": ["initializing", "running"]}
			}`,
			match: true,
		},
		{
			name:  "prefix",
			rule:  `{"time":[{"prefix":"2017-10-02"}]}`,
			match: true,
		},
		{
			name:  "prefix ignore case",
			rule:  `{"source":[{"prefix":{"equals-ignore-case":"AWS"}}]}`,
			match: true,
		},
		{
			name:  "prefix ignore case does not match the middle",
			rule:  `{"source":[{"prefix":{"equals-ignore-case":"EC2"}}]}`,
			match: false,
		},
		{
			name:  "suffix",
			rule:  `{"source":[{"suffix":"ec2"}]}`,
			match: true,
		},
		{
			name:  "suffix ignore case",
			rule:  `{"source":[{"suffix":{"equals-ignore-case":"EC2"}}]}`,
			match: true,
		},
		{
			name:  "equals ignore case",
			rule:  `{"source":[{"equals-ignore-case":"AWS.EC2"}]}`,
			match: true,
		},
		{
			name:  "wildcard",
			rule:  `{"source":[{"wildcard":"aws.*"}]}`,
			match: true,
		},
		{
			name:  "wildcard escaped asterisk does not match a star pattern",
			rule:  `{"source":[{"wildcard":"aws.\\*"}]}`,
			match: false,
		},
		{
			name:  "anything-but string",
			rule:  `{"detail":{"state":[{"anything-but":"initializing"}]}}`,
			match: true,
		},
		{
			name:  "anything-but misses the excluded string",
			rule:  `{"detail":{"state":[{"anything-but":"running"}]}}`,
			match: false,
		},
		{
			name:  "anything-but string list",
			rule:  `{"detail":{"state":[{"anything-but":["stopped","overloaded"]}]}}`,
			match: true,
		},
		{
			name:  "anything-but number",
			rule:  `{"detail":{"x-limit":[{"anything-but":123}]}}`,
			match: true,
		},
		{
			name:  "anything-but number list excludes 301.8",
			rule:  `{"detail":{"x-limit":[{"anything-but":[100,200,301.8]}]}}`,
			match: false,
		},
		{
			name:  "anything-but prefix",
			rule:  `{"detail":{"state":[{"anything-but":{"prefix":"init"}}]}}`,
			match: true,
		},
		{
			name:  "anything-but prefix list",
			rule:  `{"detail":{"state":[{"anything-but":{"prefix":["run","init"]}}]}}`,
			match: false,
		},
		{
			name:  "anything-but suffix",
			rule:  `{"detail":{"instance-id":[{"anything-but":{"suffix":"1234"}}]}}`,
			match: true,
		},
		{
			name:  "anything-but suffix list hit",
			rule:  `{"detail":{"instance-id":[{"anything-but":{"suffix":["00000","6789"]}}]}}`,
			match: false,
		},
		{
			name:  "anything-but ignore case",
			rule:  `{"detail":{"state":[{"anything-but":{"equals-ignore-case":"Stopped"}}]}}`,
			match: true,
		},
		{
			name:  "anything-but ignore case list hit",
			rule:  `{"detail":{"state":[{"anything-but":{"equals-ignore-case":["Stopped","RUNNING"]}}]}}`,
			match: false,
		},
		{
			name:  "anything-but wildcard",
			rule:  `{"source":[{"anything-but":{"wildcard":"aws.s3"}}]}`,
			match: true,
		},
		{
			name:  "anything-but wildcard list hit",
			rule:  `{"source":[{"anything-but":{"wildcard":["aws.s3","aws.*"]}}]}`,
			match: false,
		},
		{
			name: "numeric range",
			rule: `{
			  "detail": {
			    "c-count": [{"numeric":[">",0,"<=",5]}],
			    "d-count": [{"numeric":["<",10]}],
			    "x-limit": [{"numeric":["=",3.018e2]}]
			  }
			}`,
			match: true,
		},
		{
			name:  "numeric lower bound is exclusive",
			rule:  `{"detail":{"c-count":[{"numeric":[">",5]}]}}`,
			match: false,
		},
		{
			name:  "cidr",
			rule:  `{"detail":{"source-ip":[{"cidr":"10.0.0.0/24"}]}}`,
			match: true,
		},
		{
			name:  "cidr miss",
			rule:  `{"detail":{"source-ip":[{"cidr":"192.168.0.0/16"}]}}`,
			match: false,
		},
		{
			name:  "bare ip address",
			rule:  `{"detail":{"source-ip":["10.0.0.33"]}}`,
			match: true,
		},
		{
			name:  "exists true",
			rule:  `{"detail":{"c-count":[{"exists":true}]}}`,
			match: true,
		},
		{
			name:  "exists false on a present leaf",
			rule:  `{"detail":{"c-count":[{"exists":false}]}}`,
			match: false,
		},
		{
			name:  "exists false on a missing leaf",
			rule:  `{"detail":{"missing":[{"exists":false}]}}`,
			match: true,
		},
		{
			name: "complex",
			rule: `{
			  "time": [{"prefix":"2017-10-02"}],
			  "detail": {
			    "state": [{"anything-but":"initializing"}],
			    "c-count": [{"numeric":[">",0,"<=",5]}],
			    "d-count": [{"numeric":["<",10]}],
			    "x-limit": [{"anything-but":[100,200,300]}],
			    "source-ip": [{"cidr":"10.0.0.0/8"}]
			  }
			}`,
			match: true,
		},
		{
			name:  "extra event fields are ignored",
			rule:  `{"source":["aws.ec2"]}`,
			match: true,
		},
		{
			name:  "missing required field",
			rule:  `{"detail":{"state":["stopped"]}}`,
			match: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MatchesRule(sampleEvent, tc.rule)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.match {
				t.Fatalf("match = %v, want %v", got, tc.match)
			}
		})
	}
}

func TestOrRelationship(t *testing.T) {
	event := `{
	  "source": "aws.cloudwatch",
	  "metricName": "CPUUtilization",
	  "namespace": "AWS/S3",
	  "detail": {"source": "aws.ec2", "metricId": 1234}
	}`
	rule := `{
	  "source": ["aws.cloudwatch"],
	  "$or": [
	    {"metricName": ["CPUUtilization", "ReadLatency"]},
	    {"metricType": ["MetricType"], "namespace": ["AWS/EC2", "AWS/ES"]},
	    {"scope": ["Service"]}
	  ]
	}`
	if ok, err := MatchesRule(event, rule); err != nil || !ok {
		t.Fatalf("top-level or: ok=%v err=%v", ok, err)
	}

	nested := `{
	  "source": ["aws.cloudwatch"],
	  "$or": [
	    {"metricName": ["ReadLatency"]},
	    {
	      "namespace": ["AWS/S3"],
	      "$or": [
	        {"metricId": [1]},
	        {"detail": {"metricId": [1234]}}
	      ]
	    }
	  ]
	}`
	if ok, err := MatchesRule(event, nested); err != nil || !ok {
		t.Fatalf("nested or: ok=%v err=%v", ok, err)
	}

	// $or as a real field name is kept when it is not an or-array of objects.
	legacyEvent := `{"source":"aws.cloudwatch","$or":{"metric":"CPU"}}`
	legacyRule := `{"source":["aws.cloudwatch"],"$or":{"metric":["CPU"]}}`
	if ok, err := MatchesRule(legacyEvent, legacyRule); err != nil || !ok {
		t.Fatalf("legacy $or field: ok=%v err=%v", ok, err)
	}

	parallel := `{
	  "$or": [
	    {"metricName": ["CPUUtilization"]},
	    {"namespace": ["AWS/EC2"]}
	  ],
	  "detail": {
	    "$or": [
	      {"source": ["aws.ec2"]},
	      {"detail-type": ["CloudWatch Alarm State Change"]}
	    ]
	  }
	}`
	if ok, err := MatchesRule(event, parallel); err != nil || !ok {
		t.Fatalf("parallel or: ok=%v err=%v", ok, err)
	}
}

func TestSameNameIsOr(t *testing.T) {
	m := New()
	if err := m.AddRule("R1", `{"detail":{"c-count":[{"numeric":[">",0,"<=",5]}]}}`); err != nil {
		t.Fatal(err)
	}
	if err := m.AddRule("R1", `{"detail":{"x-limit":[{"numeric":["=",301.8]}]}}`); err != nil {
		t.Fatal(err)
	}
	names, err := m.RulesForJSONEvent(`{"detail":{"c-count":2}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"R1"}) {
		t.Fatalf("c-count: %v", names)
	}
	names, err = m.RulesForJSONEvent(`{"detail":{"x-limit":301.8}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"R1"}) {
		t.Fatalf("x-limit: %v", names)
	}
	names, err = m.RulesForJSONEvent(`{"detail":{"c-count":9,"x-limit":1}}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Fatalf("neither: %v", names)
	}
}

func TestDeleteRule(t *testing.T) {
	m := New()
	rule := `{"source":["aws.ec2"]}`
	if err := m.AddRule("a", rule); err != nil {
		t.Fatal(err)
	}
	if err := m.AddRule("a", rule); err != nil {
		t.Fatal(err)
	}
	if err := m.AddRule("b", rule); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteRule("a", rule); err != nil {
		t.Fatal(err)
	}
	names, err := m.RulesForJSONEvent(`{"source":"aws.ec2"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"a", "b"}) {
		t.Fatalf("after one delete: %v", names)
	}
	if err := m.DeleteRule("a", rule); err != nil {
		t.Fatal(err)
	}
	names, err = m.RulesForJSONEvent(`{"source":"aws.ec2"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"b"}) {
		t.Fatalf("after second delete: %v", names)
	}
	if m.IsEmpty() {
		t.Fatal("machine should still hold b")
	}
}

func TestArrayConsistency(t *testing.T) {
	event := `{
	  "employees": [
	    {"firstName": "John", "lastName": "Doe"},
	    {"firstName": "Anna", "lastName": "Smith"},
	    {"firstName": "Peter", "lastName": "Jones"}
	  ]
	}`
	anna, err := MatchesRule(event, `{"employees":{"firstName":["Anna"]}}`)
	if err != nil || !anna {
		t.Fatalf("anna alone: %v %v", anna, err)
	}
	same, err := MatchesRule(event, `{"employees":{"firstName":["Anna"],"lastName":["Smith"]}}`)
	if err != nil || !same {
		t.Fatalf("same element: %v %v", same, err)
	}
	split, err := MatchesRule(event, `{"employees":{"firstName":["Anna"],"lastName":["Jones"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if split {
		t.Fatal("fields from different array elements matched")
	}

	nested := `{"employees":[[{"firstName":"Anna","lastName":"Smith"}],[{"firstName":"Peter","lastName":"Jones"}]]}`
	ok, err := MatchesRule(nested, `{"employees":{"firstName":["Anna"],"lastName":["Smith"]}}`)
	if err != nil || !ok {
		t.Fatalf("nested same element: %v %v", ok, err)
	}
	ok, err = MatchesRule(nested, `{"employees":{"firstName":["Anna"],"lastName":["Jones"]}}`)
	if err != nil || ok {
		t.Fatalf("nested different elements: %v %v", ok, err)
	}

	resources, err := MatchesRule(
		`{"resources":["arn:one","arn:two"]}`,
		`{"resources":["arn:two","arn:three"]}`,
	)
	if err != nil || !resources {
		t.Fatalf("array intersection: %v %v", resources, err)
	}
}

func TestExistsOnArraysAndObjects(t *testing.T) {
	// c-count is an object, so it is not a leaf. exists:false matches.
	event := `{
	  "detail": {
	    "state": "running",
	    "c-count": {"c1": 100}
	  }
	}`
	ok, err := MatchesRule(event, `{"detail":{"c-count":[{"exists":false}]}}`)
	if err != nil || !ok {
		t.Fatalf("exists false on object: %v %v", ok, err)
	}
	ok, err = MatchesRule(event, `{"detail":{"c-count":[{"exists":true}]}}`)
	if err != nil || ok {
		t.Fatalf("exists true on object: %v %v", ok, err)
	}

	// The positive field sorts before the absent field, so the choice of
	// array element is fixed before exists:false is tested.
	items := `{"items":[{"name":"keep","state":"on"},{"name":"other"}]}`
	ok, err = MatchesRule(items, `{"items":{"name":["other"],"state":[{"exists":false}]}}`)
	if err != nil || !ok {
		t.Fatalf("exists false on the matching element: %v %v", ok, err)
	}
	ok, err = MatchesRule(items, `{"items":{"name":["keep"],"state":[{"exists":false}]}}`)
	if err != nil || ok {
		t.Fatalf("exists false where the leaf is present: %v %v", ok, err)
	}

	ok, err = MatchesRule(`{"detail":{"tags":[]}}`, `{"detail":{"tags":[{"exists":false}]}}`)
	if err != nil || !ok {
		t.Fatalf("empty array is not a leaf: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"detail":{"tags":["red"]}}`, `{"detail":{"tags":[{"exists":true}]}}`)
	if err != nil || !ok {
		t.Fatalf("array of strings is a leaf: %v %v", ok, err)
	}
}

func TestJSONLiteralsAndDots(t *testing.T) {
	ok, err := MatchesRule(`{"on":true,"empty":null,"n":5}`, `{"on":[true],"empty":[null],"n":[5]}`)
	if err != nil || !ok {
		t.Fatalf("literals: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"on":"true"}`, `{"on":[true]}`)
	if err != nil || ok {
		t.Fatalf("string true is not boolean true: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"detail":{"state":{"status":"running"}}}`, `{"detail":{"state.status":["running"]}}`)
	if err != nil || !ok {
		t.Fatalf("dotted rule key: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"detail":{"state.status":"running"}}`, `{"detail":{"state":{"status":["running"]}}}`)
	if err != nil || !ok {
		t.Fatalf("dotted event key: %v %v", ok, err)
	}
}

func TestNumberTextAndTypes(t *testing.T) {
	// 2^53+1 is not an exact float64, so the rule matches the literal digits only.
	huge := "9007199254740993"
	ok, err := MatchesRule(`{"n":`+huge+`}`, `{"n":[`+huge+`]}`)
	if err != nil || !ok {
		t.Fatalf("huge literal: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"n":9007199254740992}`, `{"n":[`+huge+`]}`)
	if err != nil || ok {
		t.Fatalf("rounded huge number should not match: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"n":5.0}`, `{"n":[5]}`)
	if err != nil || !ok {
		t.Fatalf("5.0 matches numeric 5: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"n":"5"}`, `{"n":[5]}`)
	if err != nil || ok {
		t.Fatalf("string 5 does not match number 5: %v %v", ok, err)
	}

	// A string anything-but excludes that string and still matches other JSON types.
	ok, err = MatchesRule(`{"n":5}`, `{"n":[{"anything-but":"five"}]}`)
	if err != nil || !ok {
		t.Fatalf("anything-but string vs number: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"n":"five"}`, `{"n":[{"anything-but":"five"}]}`)
	if err != nil || ok {
		t.Fatalf("anything-but excludes the string: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"s":"kept"}`, `{"s":[{"anything-but":5}]}`)
	if err != nil || !ok {
		t.Fatalf("anything-but number vs string: %v %v", ok, err)
	}
}

func TestIPv6(t *testing.T) {
	ok, err := MatchesRule(
		`{"ip":"2001:db8::1"}`,
		`{"ip":[{"cidr":"2001:db8::/32"}]}`,
	)
	if err != nil || !ok {
		t.Fatalf("ipv6 hit: %v %v", ok, err)
	}
	ok, err = MatchesRule(
		`{"ip":"2001:db9::1"}`,
		`{"ip":[{"cidr":"2001:db8::/32"}]}`,
	)
	if err != nil || ok {
		t.Fatalf("ipv6 miss: %v %v", ok, err)
	}
}

func TestRuleValidation(t *testing.T) {
	bad := []string{
		`[]`,
		`{"a":[]}`,
		`{}`,
		`{"a":"x"}`,
		`{"a":[{"wildcard":"a**b"}]}`,
		`{"a":[{"wildcard":"a\\q"}]}`,
		`{"a":[{"cidr":"10.0.0.0/32"}]}`,
		`{"a":[{"cidr":"2001:db8::/128"}]}`,
		`{"a":[{"numeric":[">",5,"<",5]}]}`,
		`{"a":[{"anything-but":["x",1]}]}`,
		`{"a":[{"anything-but":{"prefix":""}}]}`,
		`{"a":[{"nope":"x"}]}`,
		`{"a":[1]}{"b":[2]}`,
	}
	for _, rule := range bad {
		if err := Check(rule); err == nil {
			t.Fatalf("Check accepted %s", rule)
		}
	}
	if err := Check(`{"a":[1]}`); err != nil {
		t.Fatal(err)
	}
	if err := Check(`{"a":[1]}  `); err != nil {
		t.Fatal(err)
	}

	m := New(WithTrailingContentIgnored(true))
	if err := m.AddRule("r", `{"a":[1]}{"ignored":true}`); err != nil {
		t.Fatal(err)
	}
	names, err := m.RulesForJSONEvent(`{"a":1}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"r"}) {
		t.Fatalf("%v", names)
	}

	strict := New(WithDuplicatePathsOverridden(false))
	err = strict.AddRule("r", `{"detail":{"state":["running"]},"detail.state":["stopped"]}`)
	if err == nil || !strings.Contains(err.Error(), "detail.state") {
		t.Fatalf("duplicate path error = %v", err)
	}
}

func TestDuplicatePathOverride(t *testing.T) {
	ok, err := MatchesRule(`{"detail":{"state":"stopped"}}`, `{"detail":{"state":["running"]},"detail.state":["stopped"]}`)
	if err != nil || !ok {
		t.Fatalf("later path wins: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"detail":{"state":"running"}}`, `{"detail":{"state":["running"]},"detail.state":["stopped"]}`)
	if err != nil || ok {
		t.Fatalf("earlier path was overridden: %v %v", ok, err)
	}
}

func TestPatternAPI(t *testing.T) {
	m := New()
	cidr, err := CIDR("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	lower, err := GreaterThan(0)
	if err != nil {
		t.Fatal(err)
	}
	upper, err := LessThanOrEqual(5)
	if err != nil {
		t.Fatal(err)
	}
	wild, err := Wildcard(`i-*`)
	if err != nil {
		t.Fatal(err)
	}
	but, err := AnythingButStrings("initializing")
	if err != nil {
		t.Fatal(err)
	}
	err = m.AddPatternRule("p", map[string][]Pattern{
		"source":             {ExactString("aws.ec2")},
		"detail.state":       {but},
		"detail.c-count":     {lower, upper},
		"detail.instance-id": {wild},
		"detail.source-ip":   {cidr},
		"detail.flag":        {ExactBool(true), ExactNull()},
	})
	if err != nil {
		t.Fatal(err)
	}
	names, err := m.RulesForJSONEvent(`{
	  "source": "aws.ec2",
	  "detail": {"state":"running","c-count":2,"instance-id":"i-abc","source-ip":"10.1.2.3","flag":true}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"p"}) {
		t.Fatalf("%v", names)
	}
}

func TestSeveralRules(t *testing.T) {
	m := New()
	rules := map[string]string{
		"ec2":  `{"source":["aws.ec2"],"detail":{"state":["running"]}}`,
		"s3":   `{"source":["aws.s3"]}`,
		"any":  `{"account":[{"prefix":"0123"}]}`,
		"none": `{"source":["aws.lambda"]}`,
	}
	for name, rule := range rules {
		if err := m.AddRule(name, rule); err != nil {
			t.Fatal(err)
		}
	}
	names, err := m.RulesForJSONEvent(sampleEvent)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"any", "ec2"}) {
		t.Fatalf("%v", names)
	}
}

func TestExistsFalseOrderingAndOrValue(t *testing.T) {
	// "items.a" sorts before "items.z", so exists:false is tested before a
	// specific element is chosen. A leaf named a on any element blocks it.
	event := `{"items":[{"a":1,"z":"keep"},{"z":"drop"}]}`
	ok, err := MatchesRule(event, `{"items":{"a":[{"exists":false}],"z":["drop"]}}`)
	if err != nil || ok {
		t.Fatalf("absence is tested before later fields: %v %v", ok, err)
	}

	rule := `{"foo":["a"],"bar":[{"exists":false},"1"]}`
	ok, err = MatchesRule(`{"foo":"a"}`, rule)
	if err != nil || !ok {
		t.Fatalf("missing bar: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"foo":"a","bar":"1"}`, rule)
	if err != nil || !ok {
		t.Fatalf("bar equals 1: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"foo":"a","bar":"2"}`, rule)
	if err != nil || ok {
		t.Fatalf("bar is a different string: %v %v", ok, err)
	}
}

func TestDeleteOrRemovesEveryBranch(t *testing.T) {
	m := New()
	rule := `{"$or":[{"a":["x"]},{"b":["y"]}]}`
	if err := m.AddRule("r", rule); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteRule("r", rule); err != nil {
		t.Fatal(err)
	}
	if !m.IsEmpty() {
		t.Fatal("or rule was not removed")
	}
}

func TestCIDRBoundaries(t *testing.T) {
	rule := `{"ip":[{"cidr":"10.0.0.0/24"}]}`
	for _, ip := range []string{"10.0.0.0", "10.0.0.255"} {
		ok, err := MatchesRule(`{"ip":"`+ip+`"}`, rule)
		if err != nil || !ok {
			t.Fatalf("%s: %v %v", ip, ok, err)
		}
	}
	ok, err := MatchesRule(`{"ip":"10.0.1.0"}`, rule)
	if err != nil || ok {
		t.Fatalf("outside cidr: %v %v", ok, err)
	}
	// A one-element $or is not an or-relationship. It is a field named $or.
	ok, err = MatchesRule(`{"$or":"10.0.0.8"}`, `{"$or":[{"cidr":"10.0.0.0/24"}]}`)
	if err != nil || !ok {
		t.Fatalf("legacy cidr field: %v %v", ok, err)
	}
}

func TestWildcardAndPrefixEdges(t *testing.T) {
	ok, err := MatchesRule(`{"s":"SimpleStorageService"}`, `{"s":[{"wildcard":"Simple*Service"}]}`)
	if err != nil || !ok {
		t.Fatalf("wildcard: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"s":"a*b"}`, `{"s":[{"wildcard":"a\\*b"}]}`)
	if err != nil || !ok {
		t.Fatalf("escaped star: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"s":"a\\b"}`, `{"s":[{"wildcard":"a\\\\b"}]}`)
	if err != nil || !ok {
		t.Fatalf("escaped backslash: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"s":"PrefixRest"}`, `{"s":[{"prefix":"Prefix"}]}`)
	if err != nil || !ok {
		t.Fatalf("prefix: %v %v", ok, err)
	}
	ok, err = MatchesRule(`{"n":12}`, `{"n":[{"prefix":"1"}]}`)
	if err != nil || ok {
		t.Fatalf("prefix does not match numbers: %v %v", ok, err)
	}
}
