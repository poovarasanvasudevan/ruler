package main

import (
	"fmt"
	"log"

	"event-ruler"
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
	names, err := m.RulesForJSONEvent(`{"source":"aws.ec2","detail":{"state":"running"}}`)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(names)
}
