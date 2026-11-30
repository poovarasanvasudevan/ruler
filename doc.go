// Package ruler matches JSON events against EventBridge-style rules.
//
// It follows the match behavior of https://github.com/aws/event-ruler
// (rulesForJSONEvent): every field in a rule is combined with AND, values
// listed for one field are combined with OR, and fields drawn from an array
// must come from the same element. Rules are compiled once and then matched
// against many events.
//
//	m := ruler.New()
//	if err := m.AddRule("instance-running", `{
//	  "source": ["aws.ec2"],
//	  "detail": { "state": ["running"] }
//	}`); err != nil {
//	  log.Fatal(err)
//	}
//	names, err := m.RulesForJSONEvent(`{"source":"aws.ec2","detail":{"state":"running"}}`)
//
// The matcher evaluates compiled rule branches. Results line up with the Java
// library; unlike that library, match time grows with the number of rules.
package ruler
