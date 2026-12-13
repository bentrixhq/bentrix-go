package engine

import (
	"context"

	"github.com/bentrixhq/bentrix-go"
)

// Door is this engine as a door of a workbench object (bentrix.OpenBench): the same Bench over the engine in this process
// as over a running Bentrix.
//
//	local, _ := engine.Open(workspace, store)
//	bench, _ := bentrix.OpenBench(ctx, local.Door(), nil)
func (l *Local) Door() bentrix.Door { return localDoor{l} }

type localDoor struct{ l *Local }

func (d localDoor) Call(_ context.Context, name string, args any) (any, error) {
	got, err := d.l.Call(name, args)
	if err != nil {
		return nil, err
	}
	return got, nil
}
