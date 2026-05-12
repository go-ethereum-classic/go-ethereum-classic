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

package ethash

import (
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// ECIP1017BlockReward returns the reward of the winner of a block, its uncle
// inclusion rewards included, and the reward of the miner of each uncle, under
// the ECIP-1017 monetary policy. The config must have ECIP1017EraRounds set.
func ECIP1017BlockReward(config *params.ChainConfig, header *types.Header, uncles []*types.Header) (*uint256.Int, []*uint256.Int) {
	blockReward := FrontierBlockReward

	era := getBlockEra(header.Number, config.ECIP1017EraRounds)
	wr := getBlockWinnerRewardByEra(era, blockReward)                    // wr "winner reward". 5, 4, 3.2, 2.56, ...
	wurs := getBlockWinnerRewardForUnclesByEra(era, uncles, blockReward) // wurs "winner uncle rewards"
	wr.Add(wr, wurs)

	// Reward uncle miners.
	uncleRewards := make([]*uint256.Int, len(uncles))
	for i, uncle := range uncles {
		ur := getBlockUncleRewardByEra(era, header, uncle, blockReward)
		uncleRewards[i] = ur
	}

	return wr, uncleRewards
}
