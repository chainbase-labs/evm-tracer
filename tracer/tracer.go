package tracer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	_ "evm-tracer/tracer/custom"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/misc/eip4844"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/eth/tracers"
	"github.com/ethereum/go-ethereum/eth/tracers/logger"
	_ "github.com/ethereum/go-ethereum/eth/tracers/native"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rpc"
	"golang.org/x/sync/errgroup"
)

type TxTraceResult struct {
	TxHash common.Hash `json:"txHash"`
	Result interface{} `json:"result,omitempty"`
	Error  string      `json:"error,omitempty"`
}

// NewEVMBlockContext https://github.com/ethereum-optimism/op-geth/blob/optimism/core/evm.go#L46
func NewEVMBlockContext(header *types.Header, chainConfig *params.ChainConfig, statedb types.StateGetter) vm.BlockContext {
	var (
		baseFee        *big.Int
		blobBaseFee    *big.Int
		random         *common.Hash
		operatorCostFn types.OperatorCostFunc
	)

	getHashFn := func(uint64) common.Hash { return header.Hash() }

	if header.BaseFee != nil {
		baseFee = new(big.Int).Set(header.BaseFee)
	}
	if header.ExcessBlobGas != nil {
		blobBaseFee = eip4844.CalcBlobFee(chainConfig, header)
	}
	if header.Difficulty.Sign() == 0 {
		random = &header.MixDigest
	}
	if chainConfig.IsOptimismIsthmus(header.Time) {
		operatorCostFn = types.NewOperatorCostFunc(chainConfig, statedb)
	}

	return vm.BlockContext{
		CanTransfer: core.CanTransfer,
		Transfer:    core.Transfer,
		GetHash:     getHashFn,
		Coinbase:    header.Coinbase,
		BlockNumber: new(big.Int).Set(header.Number),
		Time:        header.Time,
		Difficulty:  new(big.Int).Set(header.Difficulty),
		BaseFee:     baseFee,
		BlobBaseFee: blobBaseFee,
		GasLimit:    header.GasLimit,
		Random:      random,

		// OP-Stack additions
		L1CostFunc:       types.NewL1CostFunc(chainConfig, statedb),
		OperatorCostFunc: operatorCostFn,
	}
}

// TraceTx https://github.com/ethereum-optimism/op-geth/blob/optimism/eth/tracers/api.go#L1044
func traceTx(ctx context.Context, tx *types.Transaction, msg *core.Message, txctx *tracers.Context, vmctx vm.BlockContext, statedb *state.StateDB, config *tracers.TraceConfig, precompiles vm.PrecompiledContracts, chainConfig *params.ChainConfig, header *types.Header) (interface{}, *types.Receipt, error) {
	vmctx = NewEVMBlockContext(header, chainConfig, statedb)

	var (
		tracer  *tracers.Tracer
		err     error
		timeout = 20 * time.Second
		usedGas uint64
	)

	if config == nil {
		config = &tracers.TraceConfig{}
	}
	// Default tracer is the struct logger
	if config.Tracer == nil {
		log := logger.NewStructLogger(config.Config)
		tracer = &tracers.Tracer{
			Hooks:     log.Hooks(),
			GetResult: log.GetResult,
			Stop:      log.Stop,
		}
	} else {
		tracer, err = tracers.DefaultDirectory.New(*config.Tracer, txctx, config.TracerConfig, chainConfig)
		if err != nil {
			return nil, nil, err
		}
	}

	tracingStateDB := state.NewHookedState(statedb, tracer.Hooks)
	evm := vm.NewEVM(vmctx, tracingStateDB, chainConfig, vm.Config{
		Tracer:                  tracer.Hooks,
		NoBaseFee:               true,
		EnablePreimageRecording: true,
	})
	if precompiles != nil {
		evm.SetPrecompiles(precompiles)
	}

	// Define a meaningful timeout of a single transaction trace
	if config.Timeout != nil {
		if timeout, err = time.ParseDuration(*config.Timeout); err != nil {
			return nil, nil, err
		}
	}
	deadlineCtx, cancel := context.WithTimeout(ctx, timeout)
	go func() {
		<-deadlineCtx.Done()
		if errors.Is(deadlineCtx.Err(), context.DeadlineExceeded) {
			tracer.Stop(errors.New("execution timeout"))
			// Stop evm execution. Note cancellation is not necessarily immediate.
			evm.Cancel()
		}
	}()
	defer cancel()

	// Call Prepare to clear out the statedb access list
	statedb.SetTxContext(txctx.TxHash, txctx.TxIndex)
	receipt, err := core.ApplyTransactionWithEVM(msg, new(core.GasPool).AddGas(msg.GasLimit), statedb, vmctx.BlockNumber, txctx.BlockHash, vmctx.Time, tx, &usedGas, evm)
	if err != nil {
		return nil, nil, fmt.Errorf("tracing failed: %w", err)
	}

	result, err := tracer.GetResult()

	return result, receipt, err
}

// TraceBlock https://github.com/ethereum-optimism/op-geth/blob/optimism/eth/tracers/api.go#L615
func traceBlock(ctx context.Context, block *types.Block, config *tracers.TraceConfig, txStateDBs []*state.StateDB, chainConfig *params.ChainConfig) ([]*TxTraceResult, types.Receipts, error) {
	if block.NumberU64() == 0 {
		return nil, nil, errors.New("genesis is not traceable")
	}

	// OP-Stack PreBedrock checks
	if chainConfig.IsOptimismPreBedrock(block.Number()) {
		return nil, nil, rpc.ErrNoHistoricalFallback
	}

	var (
		txs       = block.Transactions()
		blockHash = block.Hash()
		signer    = types.MakeSigner(chainConfig, block.Number(), block.Time())
		results   = make([]*TxTraceResult, len(txs))
		receipts  = make([]*types.Receipt, len(txs))
	)

	mu := sync.Mutex{}
	eg, ctx := errgroup.WithContext(ctx)
	for i, tx := range txs {
		eg.Go(func() error {
			// Generate the next state snapshot fast without tracing
			msg, _ := core.TransactionToMessage(tx, signer, block.BaseFee())
			txctx := &tracers.Context{
				BlockHash:   blockHash,
				BlockNumber: block.Number(),
				TxIndex:     i,
				TxHash:      tx.Hash(),
			}
			result, receipt, err := traceTx(ctx, tx, msg, txctx, vm.BlockContext{}, txStateDBs[i], config, nil, chainConfig, block.Header())
			if err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			results[i] = &TxTraceResult{TxHash: tx.Hash(), Result: result}
			receipts[i] = receipt

			return nil
		})
	}

	if err := eg.Wait(); err != nil {
		return nil, nil, err
	}

	// re-sort log index
	reLogIndex := uint(0)
	for txIdx, receipt := range receipts {
		for idx := range receipt.Logs {
			receipts[txIdx].Logs[idx].Index = reLogIndex
			reLogIndex++
		}
	}

	return results, receipts, nil
}

func DoCall(ctx context.Context, block *types.Block, statedb *state.StateDB, chainConfig *params.ChainConfig, to *common.Address, data []byte) (*core.ExecutionResult, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	blockCtx := NewEVMBlockContext(block.Header(), chainConfig, statedb)
	evm := vm.NewEVM(blockCtx, statedb, chainConfig, vm.Config{
		NoBaseFee: true,
	})

	gp := new(core.GasPool).AddGas(block.GasLimit())

	msg := &core.Message{
		To:               to,
		Data:             data,
		Value:            big.NewInt(0),
		GasPrice:         new(big.Int),
		GasFeeCap:        new(big.Int),
		GasTipCap:        new(big.Int),
		GasLimit:         gp.Gas(),
		SkipNonceChecks:  true,
		SkipFromEOACheck: true,
	}
	// Execute the message.
	result, err := core.ApplyMessage(evm, msg, gp)

	// If the timer caused an abort, return an appropriate error message
	if evm.Cancelled() {
		return nil, fmt.Errorf("execution aborted")
	}
	if err != nil {
		return result, fmt.Errorf("err: %w (supplied gas)", err)
	}
	return result, nil
}

func TraceBlock(ctx context.Context, chainConfig *params.ChainConfig, rawBlock, rawPreState []byte, tracerTypes []string) ([]*TxTraceResult, types.Receipts, error) {
	typeBlock, err := TypeBlock(rawBlock)
	if err != nil {
		return nil, nil, err
	}

	stateDB, err := PreStateDB(rawdb.NewMemoryDatabase(), rawPreState)
	if err != nil {
		return nil, nil, err
	}

	tracerConfig := make(map[string]any)
	for _, tracerType := range tracerTypes {
		switch tracerType {
		case "callTracer":
			tracerConfig[tracerType] = map[string]any{
				"withLog":     false,
				"onlyTopCall": false,
			}
		case "prestateTracer":
			tracerConfig[tracerType] = map[string]any{
				"diffMode":       true,
				"disableCode":    false,
				"disableStorage": false,
			}
		default:
			tracerConfig[tracerType] = map[string]any{}
		}
	}

	tracerConfigRaw, err := json.Marshal(tracerConfig)
	if err != nil {
		return nil, nil, err
	}

	var mux = "muxTracer"
	traceConfig := &tracers.TraceConfig{
		Tracer:       &mux,
		TracerConfig: tracerConfigRaw,
	}

	return traceBlock(ctx, typeBlock, traceConfig, stateDB, chainConfig)
}
