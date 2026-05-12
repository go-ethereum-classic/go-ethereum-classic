// Copyright 2026 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package traceapi

import (
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/eth/tracers/parity"
	"github.com/ethereum/go-ethereum/params"
)

// ecip1017RewardTraces returns the reward traces of the miner of a block and of
// its uncle miners, under the ECIP-1017 monetary policy.
func ecip1017RewardTraces(config *params.ChainConfig, block *types.Block) []*parity.Frame {
	minerReward, uncleRewards := ethash.ECIP1017BlockReward(config, block.Header(), block.Uncles())

	results := []*parity.Frame{{
		Type:         "reward",
		Action:       rewardAction{block.Coinbase(), (*hexutil.Big)(minerReward.ToBig()), "block"},
		TraceAddress: []uint64{},
	}}
	for i, uncle := range block.Uncles() {
		results = append(results, &parity.Frame{
			Type:         "reward",
			Action:       rewardAction{uncle.Coinbase, (*hexutil.Big)(uncleRewards[i].ToBig()), "uncle"},
			TraceAddress: []uint64{},
		})
	}
	localizeTrace(results, block, nil, nil)
	return results
}
