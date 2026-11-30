# event-ruler

Go library for matching JSON events to rules. The rule language is the one used by [Amazon EventBridge](https://docs.aws.amazon.com/eventbridge/latest/userguide/eb-event-patterns.html) and implemented by the Java library [aws/event-ruler](https://github.com/aws/event-ruler).

An event is a JSON object. A rule names fields and the values those fields may have. Fields in a rule are combined with AND. Values listed for one field are combined with OR. Extra fields on the event are ignored.

```go
package main

import (
	"fmt"
	"log"

	"ruler"
)

func main() {
	m := ruler.New()
	err := m.AddRule("instance-running", `{
	  "source": ["aws.ec2"],
	  "detail": { "state": ["running", "initializing"] }
	}`)
	if err != nil {
		log.Fatal(err)
	}

	names, err := m.RulesForJSONEvent(`{
	  "source": "aws.ec2",
	  "detail": { "state": "running", "instance-id": "i-abc" }
	}`)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(names) // [instance-running]
}
```

`RulesForJSONEvent` returns the matching rule names, sorted. Matching follows `rulesForJSONEvent` in the Java library, including array-consistent matching: two fields match together only when they can be satisfied by the same array elements.

This port evaluates each compiled rule. Match time grows with the number of rules. The Java library compiles rules into a byte automaton so match time does not.

## Install

The module path is `event-ruler` and the package name is `ruler`.

```bash
go get github.com/poovarasanvasudevan/ruler
```

From this repository:

```go
import "ruler"
```

## Usage

### Match many rules

Compile rules into a `Machine`, then test events against all of them.

```go
m := ruler.New()

if err := m.AddRule("ec2", `{"source":["aws.ec2"]}`); err != nil {
	log.Fatal(err)
}
if err := m.AddRule("s3", `{"source":["aws.s3"]}`); err != nil {
	log.Fatal(err)
}

names, err := m.RulesForJSONEvent(`{"source":"aws.ec2","detail":{"state":"running"}}`)
// names == []string{"ec2"}
```

`AddRule` and `DeleteRule` share a lock with matching, so one machine can be updated and queried from multiple goroutines. Pass `DeleteRule` the same rule JSON you passed to `AddRule`. Deleting a rule that was added twice removes one copy.

```go
m.DeleteRule("ec2", `{"source":["aws.ec2"]}`)
m.IsEmpty()
```

Adding the same name twice unions the rules. The name matches when either rule matches.

```go
m.AddRule("R1", `{"detail":{"c-count":[{"numeric":[">",0,"<=",5]}]}}`)
m.AddRule("R1", `{"detail":{"x-limit":[{"numeric":["=",301.8]}]}}`)
// "R1" matches a c-count of 2, or an x-limit of 301.8
```

### Match one rule

```go
ok, err := ruler.MatchesRule(eventJSON, ruleJSON)
```

This compiles the rule on every call. Use a `Machine` when the same rules are matched against many events.

### Check a rule

```go
if err := ruler.Check(ruleJSON); err != nil {
	// ruleJSON is not a valid rule
}
```

`Check` always rejects content after the rule's closing brace. A valid rule is one JSON object, optionally followed by whitespace.

## Rules by example

The sample event used below:

```json
{
  "version": "0",
  "id": "ddddd4-aaaa-7777-4444-345dd43cc333",
  "detail-type": "EC2 Instance State-change Notification",
  "source": "aws.ec2",
  "account": "012345679012",
  "time": "2017-10-02T16:24:49Z",
  "region": "us-east-1",
  "resources": [
    "arn:aws:ec2:us-east-1:123456789012:instance/i-000000aaaaaa00000"
  ],
  "detail": {
    "c-count": 5,
    "d-count": 3,
    "x-limit": 301.8,
    "source-ip": "10.0.0.33",
    "instance-id": "i-000000aaaaaa00000",
    "state": "running"
  }
}
```

Field values in a rule are always arrays. A field matches when the event value equals any entry in that array. When the event value is itself an array of strings or numbers, it matches when the two arrays share an element.

### Exact match

```json
{
  "detail-type": ["EC2 Instance State-change Notification"],
  "resources": ["arn:aws:ec2:us-east-1:123456789012:instance/i-000000aaaaaa00000"],
  "detail": { "state": ["initializing", "running"] }
}
```

This matches the sample. It also matches when `detail.state` is `"initializing"`. `true`, `false`, `null`, and JSON numbers are exact values too. The string `"true"` does not match the boolean `true`. The string `"5"` does not match the number `5`.

### Prefix and suffix

Prefix and suffix apply to strings.

```json
{ "time": [{ "prefix": "2017-10-02" }] }
```

```json
{ "source": [{ "suffix": "ec2" }] }
```

Case-insensitive forms:

```json
{ "source": [{ "prefix": { "equals-ignore-case": "AWS" } }] }
```

```json
{ "source": [{ "suffix": { "equals-ignore-case": "EC2" } }] }
```

```json
{ "source": [{ "equals-ignore-case": "AWS.EC2" }] }
```

`equals-ignore-case` compares the whole string. Prefix and suffix compare only the start or the end.

### Wildcard

`*` matches any run of characters, including an empty run. A pattern may contain many `*` characters. `**` is rejected. `\*` is a literal asterisk. `\\` is a literal backslash. A backslash before any other character is rejected.

```json
{ "source": [{ "wildcard": "aws.*" }] }
```

```json
{ "file": [{ "wildcard": "a\\*b" }] }
```

The second pattern matches the string `a*b`.

### Anything-but

Anything-but matches a value other than the one given. It accepts a string, a number, or a list that is entirely strings or entirely numbers. It also accepts prefix, suffix, equals-ignore-case, and wildcard filters.

```json
{ "detail": { "state": [{ "anything-but": "initializing" }] } }
```

```json
{ "detail": { "x-limit": [{ "anything-but": 123 }] } }
```

```json
{ "detail": { "state": [{ "anything-but": ["stopped", "overloaded"] }] } }
```

```json
{ "detail": { "x-limit": [{ "anything-but": [100, 200, 300] }] } }
```

```json
{ "detail": { "state": [{ "anything-but": { "prefix": "init" } }] } }
```

```json
{ "detail": { "state": [{ "anything-but": { "prefix": ["init", "error"] } }] } }
```

```json
{ "detail": { "instance-id": [{ "anything-but": { "suffix": "1234" } }] } }
```

```json
{ "detail": { "instance-id": [{ "anything-but": { "suffix": ["1234", "6789"] } }] } }
```

```json
{ "detail": { "state": [{ "anything-but": { "equals-ignore-case": "Stopped" } }] } }
```

```json
{ "detail": { "state": [{ "anything-but": { "equals-ignore-case": ["Stopped", "OverLoaded"] } }] } }
```

```json
{ "detail": { "state": [{ "anything-but": { "wildcard": "*/bin/*.jar" } }] } }
```

```json
{ "detail": { "state": [{ "anything-but": { "wildcard": ["*/bin/*.jar", "*/bin/*.class"] } }] } }
```

An empty prefix or suffix inside anything-but is rejected. A missing field does not match anything-but. Anything-but on a string still matches a number, a boolean, or null, because those values are not the excluded string. Anything-but on a number still matches a string.

### Numeric

Numeric filters apply to JSON numbers. Comparison uses IEEE-754 binary64, the same width as Java `double`. A number that is not an exact float64, such as an integer larger than 2^53, is compared as its literal text instead of as a magnitude.

One comparison:

```json
{ "detail": { "d-count": [{ "numeric": ["<", 10] }] } }
```

```json
{ "detail": { "x-limit": [{ "numeric": ["=", 3.018e2] }] } }
```

Two comparisons are a range. The first operator is `>` or `>=`. The second is `<` or `<=`. The lower bound must be less than the upper bound.

```json
{ "detail": { "c-count": [{ "numeric": [">", 0, "<=", 5] }] } }
```

Operators are `=`, `<`, `<=`, `>`, and `>=`.

### IP addresses

`cidr` matches an IP address string. IPv4 masks must be less than 32. IPv6 masks must be less than 128. A single host is written as a bare address, which is also matched as an IP rather than as a character-for-character string.

```json
{ "detail": { "source-ip": [{ "cidr": "10.0.0.0/24" }] } }
```

```json
{ "detail": { "source-ip": ["10.0.0.33"] } }
```

```json
{ "ip": [{ "cidr": "2001:db8::/32" }] }
```

`10.0.0.0/24` matches `10.0.0.0` through `10.0.0.255`.

### Exists

`exists` looks at leaf values: strings, numbers, booleans, and null. It does not treat an object or array as the field's value.

```json
{ "detail": { "c-count": [{ "exists": true }] } }
```

This matches when `detail.c-count` is a leaf, including when it is an array of leaves such as `[1, 2]` or `["red"]`.

```json
{ "detail": { "c-count": [{ "exists": false }] } }
```

This matches when `detail.c-count` is absent, an empty array, or an object. Both of these events match `exists: false` on `detail.c-count`:

```json
{ "detail": { "state": "running" } }
```

```json
{ "detail": { "c-count": { "c1": 100 } } }
```

Inside an array, `exists: false` is tested against the element already chosen by earlier fields. Field paths are compared in lexicographic order, so a field named `name` is fixed before a field named `state`.

```json
{ "items": { "name": ["other"], "state": [{ "exists": false }] } }
```

This matches `{"items":[{"name":"keep","state":"on"},{"name":"other"}]}` because the element whose name is `other` has no `state`.

### A rule with several filters

```json
{
  "time": [{ "prefix": "2017-10-02" }],
  "detail": {
    "state": [{ "anything-but": "initializing" }],
    "c-count": [{ "numeric": [">", 0, "<=", 5] }],
    "d-count": [{ "numeric": ["<", 10] }],
    "x-limit": [{ "anything-but": [100, 200, 300] }],
    "source-ip": [{ "cidr": "10.0.0.0/8" }]
  }
}
```

Every named field must match. Each array of values is an OR.

## And and or

Fields are AND by default. No `"and"` keyword is required.

There are two ways to get OR:

- Call `AddRule` more than once with the same name.
- Use `$or` inside the rule.

`$or` is an OR when all of these are true:

- Its value is an array.
- The array contains at least two objects.
- Fields inside those objects do not use reserved match names (`prefix`, `numeric`, `cidr`, `exists`, and the other match keywords).

```json
{
  "source": ["aws.cloudwatch"],
  "$or": [
    { "metricName": ["CPUUtilization", "ReadLatency"] },
    { "namespace": ["AWS/EC2", "AWS/ES"] }
  ]
}
```

This is `source` AND (`metricName` OR `namespace`).

`$or` can sit next to other fields, and it can be nested:

```json
{
  "source": ["aws.cloudwatch"],
  "$or": [
    { "metricName": ["CPUUtilization", "ReadLatency"] },
    {
      "metricType": ["MetricType"],
      "namespace": ["AWS/EC2", "AWS/ES"],
      "$or": [
        { "metricId": [1234] },
        { "spaceId": [1000] }
      ]
    },
    { "scope": ["Service"] }
  ]
}
```

Parallel `$or` groups are AND of ORs:

```json
{
  "$or": [
    { "metricName": ["CPUUtilization", "ReadLatency"] },
    { "namespace": ["AWS/EC2", "AWS/ES"] }
  ],
  "detail": {
    "$or": [
      { "source": ["aws.cloudwatch"] },
      { "detail-type": ["CloudWatch Alarm State Change"] }
    ]
  }
}
```

When `$or` is not an or-array, it is an ordinary field name. This rule matches an event that has a field literally named `$or`:

```json
{
  "source": ["aws.cloudwatch"],
  "$or": { "metric": ["CPU"] }
}
```

## JSON arrays

Array structure in the rule is flattened. This rule:

```json
{ "employees": { "firstName": ["Anna"] } }
```

matches an event whose `employees` value is an object or an array of objects, at any nesting depth:

```json
{
  "employees": [
    { "firstName": "John", "lastName": "Doe" },
    { "firstName": "Anna", "lastName": "Smith" },
    { "firstName": "Peter", "lastName": "Jones" }
  ]
}
```

Fields under the same array must come from one element. This matches, because Anna Smith is one person:

```json
{ "employees": { "firstName": ["Anna"], "lastName": ["Smith"] } }
```

This does not match. Anna and Jones are different elements:

```json
{ "employees": { "firstName": ["Anna"], "lastName": ["Jones"] } }
```

An array of scalars matches when any element is an accepted value:

```json
{ "resources": ["arn:two", "arn:three"] }
```

matches `{"resources":["arn:one","arn:two"]}`.

## Dotted keys

Nested objects and keys that already contain dots compile to the same path. These two rules are the same:

```json
{ "detail": { "state": { "status": ["running"] } } }
```

```json
{ "detail": { "state.status": ["running"] } }
```

Each matches both of these events:

```json
{ "detail": { "state": { "status": "running" } } }
```

```json
{ "detail": { "state.status": "running" } }
```

If one rule names the same path twice, the later value replaces the earlier one:

```json
{ "detail": { "state": ["running"] }, "detail.state": ["stopped"] }
```

This rule matches `"stopped"`. Build the machine with `ruler.WithDuplicatePathsOverridden(false)` to reject that rule instead.

## Patterns API

Build a rule in Go when the input is already field paths and matchers. Map keys are dotted paths. The slice for a path is OR. A second `AddPatternRule` with the same name is OR of the whole rule.

```go
cidr, err := ruler.CIDR("10.0.0.0/8")
if err != nil {
	log.Fatal(err)
}
count, err := ruler.Between(0, true, 5, false) // > 0 and <= 5
if err != nil {
	log.Fatal(err)
}
wild, err := ruler.Wildcard("i-*")
if err != nil {
	log.Fatal(err)
}
state, err := ruler.AnythingButStrings("initializing")
if err != nil {
	log.Fatal(err)
}

err = m.AddPatternRule("p", map[string][]ruler.Pattern{
	"source":             {ruler.ExactString("aws.ec2")},
	"detail.state":       {state},
	"detail.c-count":     {count},
	"detail.instance-id": {wild},
	"detail.source-ip":   {cidr},
	"detail.ready":       {ruler.ExactBool(true)},
	"detail.note":        {ruler.ExactNull()},
})
```

`Between` is one numeric range. Putting `GreaterThan` and `LessThanOrEqual` in the same slice is OR, not AND. Use `Between`, or a JSON `numeric` array, when both bounds must hold.

| Constructor | JSON equivalent |
| --- | --- |
| `ExactString`, `ExactNumber`, `ExactBool`, `ExactNull` | `"running"`, `5`, `true`, `null` |
| `Prefix`, `Suffix` | `{"prefix":"..."}`, `{"suffix":"..."}` |
| `PrefixEqualsIgnoreCase`, `SuffixEqualsIgnoreCase`, `EqualsIgnoreCase` | the `equals-ignore-case` forms |
| `Wildcard` | `{"wildcard":"..."}` |
| `AnythingButStrings`, `AnythingButNumbers` | `{"anything-but": ...}` |
| `AnythingButPrefix`, `AnythingButSuffix`, `AnythingButEqualsIgnoreCase`, `AnythingButWildcard` | anything-but filters |
| `NumericEquals`, `LessThan`, `LessThanOrEqual`, `GreaterThan`, `GreaterThanOrEqual`, `Between` | `{"numeric":[...]}` |
| `CIDR` | `{"cidr":"..."}` |
| `Exists(true)`, `Exists(false)` | `{"exists":true}`, `{"exists":false}` |

`DeletePatternRule` removes one copy of that pattern rule.

## Machine options

```go
m := ruler.New(
	ruler.WithTrailingContentIgnored(true),
	ruler.WithDuplicatePathsOverridden(false),
)
```

`WithTrailingContentIgnored` defaults to false. A rule must be one JSON object. Set it true only to reload rules that were stored when content after the closing brace was ignored. `Check` still rejects that content.

`WithDuplicatePathsOverridden` defaults to true. The later copy of a path wins. Set it false to reject a rule that names one path twice.

## What is rejected

- A rule that is not a JSON object
- An empty object or an empty value array
- A field whose value is a bare string, number, or boolean instead of an array
- Unknown match names
- More than one key inside a match expression
- Consecutive wildcard stars, or a bad wildcard escape
- IPv4 `/32` and IPv6 `/128`
- A numeric range whose lower bound is not below its upper bound
- A mixed list of strings and numbers inside anything-but
- An empty prefix or suffix inside anything-but
- An event that is not a single JSON object

A rule may contain at most 256 fields.
