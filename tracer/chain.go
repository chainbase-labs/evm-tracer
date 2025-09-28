package tracer

import (
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/superchain"
)

func GetChainConfig(chainID uint64) (*params.ChainConfig, error) {
	// ETH
	switch chainID {
	case 1:
		return params.MainnetChainConfig, nil
	case 11155111:
		return params.SepoliaChainConfig, nil
	case 17000:
		return params.HoleskyChainConfig, nil
	case 560048:
		return params.HoodiChainConfig, nil
	}

	// OP Stack
	chain, err := superchain.GetChain(chainID)
	if err != nil {
		return nil, err
	}

	chainConfig, err := chain.Config()
	if err != nil {
		return nil, err
	}

	return params.LoadOPStackChainConfig(chainConfig)
}
