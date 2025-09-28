package tracer

import (
	"encoding/json"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/holiman/uint256"
)

func makeTxStateDB(db ethdb.Database, accounts map[common.Address]types.Account) *state.StateDB {
	tdb := triedb.NewDatabase(db, &triedb.Config{Preimages: true})
	sdb := state.NewDatabase(tdb, nil)
	statedb, _ := state.New(types.EmptyRootHash, sdb)

	for addr, a := range accounts {
		statedb.SetCode(addr, a.Code)
		statedb.SetNonce(addr, a.Nonce, tracing.NonceChangeGenesis)
		statedb.SetBalance(addr, uint256.MustFromBig(a.Balance), tracing.BalanceIncreaseGenesisBalance)
		for k, v := range a.Storage {
			statedb.SetState(addr, k, v)
		}
	}

	// Commit and re-open to start with a clean state.
	root, _ := statedb.Commit(0, false, false)
	statedb, _ = state.New(root, sdb)
	return statedb
}

func PreStateDB(db ethdb.Database, txsPreState []byte) ([]*state.StateDB, error) {
	type TraceResp struct {
		Result map[common.Address]types.Account `json:"result"`
		TxHash string                           `json:"txHash"`
	}
	var resp []TraceResp
	if err := json.Unmarshal(txsPreState, &resp); err != nil {
		return nil, err
	}

	dbs := make([]*state.StateDB, len(resp))
	for i, txState := range resp {
		dbs[i] = makeTxStateDB(db, txState.Result)
	}

	return dbs, nil
}
