// The Go MCP client's walk against a running Bentrix (bentrix --serve over the CI tape): it finds the
// application and pairs with nothing typed, reads its state through the generated surface, reads a
// resource by its template, and runs the same Gym episode every binding runs - through the agents'
// tools, over the wire - printed as JSON for sdk/python/tests/test_crosslang.py.
//
// Put the CI practice workbench first in the first laboratory before running this walk.
//
//	LOCALAPPDATA=<the serve's> go run ./mcpwalk
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/bentrixhq/bentrix-go"
)

func check(held bool, what string) {
	if !held {
		fmt.Fprintln(os.Stderr, "FAILED:", what)
		os.Exit(1)
	}
}

func must[T any](v T, err error) T {
	check(err == nil, fmt.Sprint(err))
	return v
}

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func practiceBench(state map[string]any) (string, error) {
	labs, _ := state["laboratories"].([]any)
	if len(labs) == 0 {
		return "", errors.New("the walk needs a laboratory containing the CI practice workbench")
	}
	benches, _ := obj(labs[0])["benches"].([]any)
	if len(benches) == 0 {
		return "", errors.New("the first laboratory needs the CI practice workbench as its first workbench")
	}
	uri, _ := obj(benches[0])["uri"].(string)
	if strings.TrimSpace(uri) == "" {
		return "", errors.New("the first workbench has no URI in the workspace state")
	}
	return uri, nil
}

func main() {
	ctx := context.Background()
	b := must(bentrix.Connect(ctx, &bentrix.ConnectOptions{Name: "go-walk"}))
	state := obj(must(b.Workspace.GetState(ctx, bentrix.WorkspaceGetStateArgs{})))
	bench := must(practiceBench(state))
	book := obj(must(b.Trade.Book(ctx, bentrix.TradeBookArgs{Bench: bench})))
	_, isList := book["positions"].([]any)
	check(isList, fmt.Sprint("the book did not read: ", book))
	_, err := b.Call(ctx, "no_such_tool", nil)
	check(err != nil && strings.Contains(err.Error(), "no_such_tool"), fmt.Sprint("a refusal did not say its tool: ", err))

	made := obj(must(b.Strategy.EnvMake(ctx, bentrix.StrategyEnvMakeArgs{Bench: bench, Interval: bentrix.Ptr("H1"), Window: bentrix.Ptr(int64(8)), Episode: bentrix.Ptr("window"), EpisodeBars: bentrix.Ptr(int64(12))})))
	env := made["env"].(string)
	start := obj(must(b.Strategy.EnvReset(ctx, bentrix.StrategyEnvResetArgs{Env: env, Seed: bentrix.Ptr(int64(5))})))
	check(len(obj(start["obs"])["market"].([]any)) == 8, "the observation is not shaped as declared")
	info := obj(start["info"])
	rewards := []float64{}
	hashes := []string{info["ledger_hash"].(string)}
	for _, a := range []int{1, 1, 2, 0, 2, 2, 1, 0, 1, 2, 0, 1} {
		s := obj(must(b.Strategy.EnvStep(ctx, bentrix.StrategyEnvStepArgs{Env: env, Action: a})))
		rewards = append(rewards, s["reward"].(float64))
		hashes = append(hashes, obj(s["info"])["ledger_hash"].(string))
		if s["terminated"].(bool) || s["truncated"].(bool) {
			break
		}
	}
	must(b.Strategy.EnvClose(ctx, bentrix.StrategyEnvCloseArgs{Env: env}))
	// A tool's own refusal (isError), not a request the wire refused.
	_, err = b.Strategy.EnvStep(ctx, bentrix.StrategyEnvStepArgs{Env: env, Action: 0})
	var refusal *bentrix.ToolError
	check(errors.As(err, &refusal) && strings.Contains(refusal.Msg, "No environment"), fmt.Sprint("a closed environment's step was not refused in its words: ", err))
	distinct := map[string]bool{}
	for _, h := range hashes {
		distinct[h] = true
	}
	check(len(distinct) > 1, "the episode traded nothing")
	// encoding/json writes a float64 in the shortest digits that read back as the same double.
	out, _ := json.Marshal(map[string]any{"start_ms": int64(info["start_ms"].(float64)), "rewards": rewards, "hashes": hashes})
	fmt.Println(string(out))
	fmt.Println("PASS")
}
