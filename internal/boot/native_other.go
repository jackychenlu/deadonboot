//go:build !linux && !windows

package boot

import (
	"context"
	"os"
)

func newStage(context.Context, *Target, string) (stage, Machine, error) {
	return nil, Machine{}, &MachineError{"desktop games can be checked on Linux and Windows only. Web games work here"}
}

func exitOf(p *os.ProcessState) (int, string) { return p.ExitCode(), "" }
