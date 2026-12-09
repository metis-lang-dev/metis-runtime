// metis-plan asks a planning sandbox from the command line, in the metis shell's words (metispy `plan GOAL`):
//
//	metis-plan ARTIFACT [plan.yaml] < commands
//
// Each line is `assert ATOM`, `retract ATOM`, or `plan GOAL [with D:K ...] [without D:K ...] [within N] [as ROLE]
// [alternatives M]`. The world is the atoms asserted so far; a plan changes nothing. Two more lines, for a host or a
// model's tool: `vocabulary` prints what can be said as JSON, and `ask {JSON}` answers a question in plain fields
// (pkg/plan Question) over the world asserted so far.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/metis-lang-dev/metis-runtime/pkg/plan"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: metis-plan ARTIFACT [plan.yaml] < commands")
		os.Exit(2)
	}
	decl := ""
	if len(os.Args) > 2 {
		decl = os.Args[2]
	}
	pl, err := plan.Open(os.Args[1], decl)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer pl.Close()
	var world []string
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		verb, rest, _ := strings.Cut(strings.TrimSpace(in.Text()), " ")
		switch verb {
		case "assert":
			world = append(world, strings.TrimSpace(rest))
		case "retract":
			for i, a := range world {
				if a == strings.TrimSpace(rest) {
					world = append(world[:i], world[i+1:]...)
					break
				}
			}
		case "vocabulary":
			b, _ := json.Marshal(pl.Vocabulary())
			fmt.Println(string(b))
		case "ask":
			var q plan.Question
			if err := json.Unmarshal([]byte(rest), &q); err != nil {
				fmt.Println("not understood: " + err.Error())
				continue
			}
			r, err := pl.Ask(world, q)
			if err != nil {
				fmt.Println("cannot be planned as asked: " + err.Error())
				continue
			}
			fmt.Println(r.Brief())
		case "plan":
			q, err := plan.Parse(rest)
			if err != nil {
				fmt.Printf("usage: plan GOAL [with D:K ...] [without D:K ...] [within N] [as ROLE] [alternatives M] (%v)\n", err)
				continue
			}
			q.World = world
			r, err := pl.Plan(q)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(r.Text())
		}
	}
}
