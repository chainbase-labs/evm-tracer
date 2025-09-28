package custom

import (
	"encoding/json"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/eth/tracers"
	"github.com/ethereum/go-ethereum/params"
)

func init() {
	tracers.DefaultDirectory.Register("unigramTracer", newUnigramTracer, false)
}

type unigramTracer struct {
	opcode    map[string]int
	interrupt atomic.Bool
	reason    error
}

func newUnigramTracer(ctx *tracers.Context, cfg json.RawMessage, chainConfig *params.ChainConfig) (*tracers.Tracer, error) {
	t := &unigramTracer{
		opcode: make(map[string]int),
	}
	return &tracers.Tracer{
		Hooks: &tracing.Hooks{
			OnOpcode: t.OnOpcode,
		},
		GetResult: t.GetResult,
		Stop:      t.Stop,
	}, nil
}

func (t *unigramTracer) OnOpcode(pc uint64, op byte, gas, cost uint64, scope tracing.OpContext, rData []byte, depth int, err error) {
	if t.interrupt.Load() {
		return
	}
	opName := vm.OpCode(op).String()
	t.opcode[opName]++
}

func (t *unigramTracer) GetResult() (json.RawMessage, error) {
	res, err := json.Marshal(t.opcode)
	if err != nil {
		return nil, err
	}
	return res, t.reason
}

func (t *unigramTracer) Stop(err error) {
	t.reason = err
	t.interrupt.Store(true)
}
