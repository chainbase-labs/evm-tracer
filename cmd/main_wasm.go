//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"errors"
	"syscall/js"

	"evm-tracer/tracer"
)

func registerCallbacks() {
	js.Global().Set("trace", js.FuncOf(trace))
}

func wrapError(err error) js.Value {
	res := map[string]any{"error": err.Error()}
	b, _ := json.Marshal(res)

	return js.ValueOf(string(b))
}

func wrapData(data any) js.Value {
	res := map[string]any{"data": data}
	b, _ := json.Marshal(res)

	return js.ValueOf(string(b))
}

// trace
// params: chain_id:int, rpcBlockString:string, rpcPrestateString:string, trace_type: string
func trace(this js.Value, args []js.Value) any {
	chainConfig, err := tracer.GetChainConfig(uint64(args[0].Int()))
	if err != nil {
		return wrapError(err)
	}

	rawBlock := args[1].String()
	rawPreState := args[2].String()
	traceType := args[3].String()

	ctx := context.Background()
	switch traceType {
	case "receiptTracer":
		_, receipts, err := tracer.TraceBlock(ctx, chainConfig, []byte(rawBlock), []byte(rawPreState), []string{"callTracer"})
		if err != nil {
			return wrapError(err)
		}
		return wrapData(receipts)
	case "callTracer", "flatCallTracer", "4byteTracer", "unigramTracer", "prestateTracer":
		results, _, err := tracer.TraceBlock(ctx, chainConfig, []byte(rawBlock), []byte(rawPreState), []string{traceType})
		if err != nil {
			return wrapError(err)
		}
		return wrapData(results)

	}

	return wrapError(errors.New("unknown trace_type"))
}

func main() {
	c := make(chan struct{})
	registerCallbacks()

	<-c
}
