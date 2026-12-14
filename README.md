# Bentrix SDK for Go

The Go client of [Bentrix](https://bentrix.net) — charts, a replay laboratory and trading through your own MetaTrader — for a program or an agent.

It finds the Bentrix running on this computer through the agents folder Bentrix writes at every start, pairs with it under the name you give — the name you see in ☰ › Settings › **Agents**, where the pairing's permissions are set — and calls every tool of Bentrix's capability catalogue over MCP. Nothing is typed: no address, no key.

The client is generated from the catalogue of the Bentrix release it came with, and checks when it connects that the running Bentrix serves the same major version.

## What you need

Go 1.24 or later, and Bentrix open on the same computer.

## Install

The module is `github.com/bentrixhq/bentrix-go`, package `bentrix` - pure Go, no C toolchain:

```bash
go get github.com/bentrixhq/bentrix-go
```

## Connect

```go
import (
	"context"
	"fmt"
	"log"

	"github.com/bentrixhq/bentrix-go"
)

ctx := context.Background()
b, err := bentrix.Connect(ctx, &bentrix.ConnectOptions{Name: "my-agent"})
if err != nil {
	log.Fatal(err)
}
state, err := b.Workspace.GetState(ctx, bentrix.WorkspaceGetStateArgs{})
fmt.Println(state, err)
```

Every tool is a method taking a context and one arguments struct named after the tool; an optional field is a pointer, set with `bentrix.Ptr(value)`. A refusal is a `*bentrix.ToolError` carrying Bentrix's own sentence.

`ConnectOptions.Key` - or `BENTRIX_AGENT_KEY` - presents a key made on this computer (Settings › Agents › Add an agent, or one made on your account page): the key is the bearer, nothing is paired and `local.secret` is not read. Keep a key in your own secret store, never in a repository; it is the whole of the agent's access, and Settings › Agents lists it, narrows it and revokes it.

A key made on **another** computer (`bxr_...`, from that computer's Settings › Agents › Add an agent) goes through the engine library, `libbentrix`, which Bentrix's installer puts in its folder (`BENTRIX_FFI` names the file and `BENTRIX_FFI_DIR` its folder, if it is elsewhere): the library opens a sealed link to that computer and this client talks to it through a door on this one, so no application needs to run here. The same `key` argument and `BENTRIX_AGENT_KEY` carry it; the link ends with the process.

## The engine in your own process

The `engine` package (`github.com/bentrixhq/bentrix-go/engine`) and its Gym run Bentrix's engine inside your program, with no window. The engine is Bentrix's own library, `libbentrix`, which Bentrix's installer puts in its folder (`%LOCALAPPDATA%\Programs\BENTRIX\libbentrix.dll` on Windows) and the binding finds there; `BENTRIX_FFI` (the file) or `BENTRIX_FFI_DIR` (its folder) names another. It runs for a computer signed in to Bentrix with Plus or Pro; with Free, connect to the running application as above.

Two example programs, `walk` and `mcpbench`, link `libbentrix` when they are built, so `go build ./...` leaves them out; build or run one with its tag and the library's folder: `CGO_LDFLAGS=-L<folder> go run -tags engine ./walk <empty directory>`.

## Changes

**0.3.906** - the Go client was made Go's own and a workbench answers records. None of these can be kept beside the old one (Go has no alias for an import path or a struct field), so each is a plain break:

- The module is `github.com/bentrixhq/bentrix-go` (it was `bentrix`) and the client is its root package `bentrix` (it was `bentrix/mcp`), pure Go. The in-process engine moved to `github.com/bentrixhq/bentrix-go/engine` (it was `bentrix/bentrix`), so fetching the client needs no C toolchain.
- Initialisms are capitals: `SL`, `TP`, `OK()`, `URI`, `ID` (they were `Sl`, `Tp`, `Ok()`, `Uri`, `Id`) in every argument struct, option, method and enumerated word.
- `OpenBench(ctx, door, &bentrix.OpenOptions{...})` and `Connect(ctx, &bentrix.ConnectOptions{...})` take an options struct, nil for the defaults (they took `name string, raiseRefusals bool` and `name string`); `Connect` can now be given the agents folder.
- A workbench answers records, where it answered `any`: `Positions(ctx)` is `[]BenchPosition`, `Orders` `[]BenchOrder`, `Deals` `[]BenchDeal`, `Events` `[]BenchEvent`, `Account` `*BenchAccount`, `Quote` `*BenchQuote` (nil where there is none yet), `Step` `*BenchCandle` (nil where the clock moves no further; it was a `map[string]any`) and `Bars` `[]BenchCandle` (it was the rows as `[]any`). A field the engine may leave out is a pointer; an enumerated word is a string type with a constant for each word (`SideBuy`, `DealReasonSL`). `Close` and `Modify` take a `BenchPosition` or a `BenchOrder` as well as a ticket. The prefix is the package's: `Position` and `Event` are already its output constructors.
- The application's catalogue is on a new major line (5; it was 4), and a client refuses an application on another major line (`VerifyCatalogue`): install the module that matches the application. In the new line a few arguments of `marketwatch_set_view`, `settings_set` and `settings_get` that served a market view Bentrix no longer offers were removed; the methods this SDK generates follow, and the application refuses a removed argument.
- Every doc comment starts with the name it documents.

New: `ConnectOptions.Key` (and `bentrix.KeyOf`, `bentrix.KeyEnv`): a key is the bearer and nothing is paired, and a key for another computer (`bxr_...`) is carried by the engine library's link; `Connect` follows the account's agents folder when a signed-in Bentrix points at it (`CurrentAgentsDir`); the Scenario, Copy, Curriculum and Space builders.

## Documentation

Every method, its arguments, the permission it needs and what it answers: **https://bentrix.net/en/docs/sdk/go/**

## Licence

MIT — see [LICENSE](https://github.com/bentrixhq/bentrix-go/blob/main/LICENSE). It covers this source code only: Bentrix's engine library (`libbentrix`) and the Bentrix application are Bentrix's own, under their own terms.
