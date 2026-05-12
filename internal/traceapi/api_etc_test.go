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
	"context"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rpc"
)

// Tests that the traced block rewards are the ones the chain pays under
// ECIP-1017, for miners and uncle miners, in every era.
func TestBlockRewardsECIP1017(t *testing.T) {
	config := *params.TestChainConfig
	config.TerminalTotalDifficulty = nil
	config.ECIP1017EraRounds = big.NewInt(4)

	const blocks = 12 // three eras
	var (
		miner = func(n uint64) common.Address { return common.BigToAddress(new(big.Int).SetUint64(0x1000 + n)) }
		uncle = func(n uint64) common.Address { return common.BigToAddress(new(big.Int).SetUint64(0x2000 + n)) }
	)
	backend := newTestBackend(t, blocks, &core.Genesis{Config: &config, GasLimit: 30_000_000}, func(i int, b *core.BlockGen) {
		number := b.Number().Uint64()
		b.SetCoinbase(miner(number))
		if number >= 3 && number%2 == 1 {
			b.AddUncle(&types.Header{
				ParentHash: b.PrevBlock(i - 2).Hash(),
				Number:     new(big.Int).SetUint64(number - 1),
				Coinbase:   uncle(number),
			})
		}
	})
	defer backend.teardown()

	statedb, err := backend.chain.State()
	if err != nil {
		t.Fatal(err)
	}
	for n := uint64(1); n <= blocks; n++ {
		frames, err := NewAPI(backend).Block(context.Background(), rpc.BlockNumber(n))
		if err != nil {
			t.Fatal(err)
		}
		if want := 1 + len(backend.chain.GetBlockByNumber(n).Uncles()); len(frames) != want {
			t.Fatalf("block %d: have %d reward traces, want %d", n, len(frames), want)
		}
		for i, frame := range frames {
			author, kind := miner(n), "block"
			if i > 0 {
				author, kind = uncle(n), "uncle"
			}
			action := frame.Action.(rewardAction)
			if action.Author != author || action.RewardType != kind {
				t.Fatalf("block %d: have %s reward of %x, want %s reward of %x", n, action.RewardType, action.Author, kind, author)
			}
			if have, want := action.Value.ToInt(), statedb.GetBalance(author).ToBig(); have.Cmp(want) != 0 {
				t.Errorf("block %d: %s reward mismatch: have %d, want %d", n, kind, have, want)
			}
		}
	}
}
