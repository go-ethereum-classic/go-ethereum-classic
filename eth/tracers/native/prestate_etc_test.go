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

package native

import (
	"encoding/json"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/core/vm/program"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/eth/tracers"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// TestPrestateTracerWasp checks that the prestate tracer applies EIP-7702 and
// EIP-6780 from the Wasp fork on, and not before.
func TestPrestateTracerWasp(t *testing.T) {
	var (
		contract  = common.HexToAddress("0xc0")
		delegated = common.HexToAddress("0xde")
		target    = common.HexToAddress("0x7a")
		wasp      = new(big.Int).Add(params.ClassicChainConfig.SpiralBlock, big.NewInt(100))
		config    = *params.ClassicChainConfig
	)
	config.WaspBlock = wasp

	trace := func(t *testing.T, to common.Address, code []byte, block *big.Int, cfg string) json.RawMessage {
		t.Helper()
		statedb, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
		if err != nil {
			t.Fatal(err)
		}
		statedb.SetCode(contract, code, tracing.CodeChangeUnspecified)
		statedb.SetBalance(contract, uint256.NewInt(1), tracing.BalanceChangeUnspecified)
		statedb.SetCode(delegated, types.AddressToEIP7702Delegation(target), tracing.CodeChangeUnspecified)
		statedb.SetCode(target, []byte{byte(vm.STOP)}, tracing.CodeChangeUnspecified)
		statedb.Finalise(config.Rules(block, false, 0))

		tracer, err := newPrestateTracer(new(tracers.Context), json.RawMessage(cfg), &config)
		if err != nil {
			t.Fatal(err)
		}
		// Before Wasp, calling the delegated account runs its designator, which
		// is not valid code. The prestate is collected all the same.
		runtime.Call(to, nil, &runtime.Config{
			ChainConfig: &config,
			BlockNumber: block,
			GasLimit:    1_000_000,
			State:       statedb,
			EVMConfig:   vm.Config{Tracer: tracer.Hooks},
		})
		res, err := tracer.GetResult()
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, tt := range []struct {
		name   string
		block  *big.Int
		active bool
	}{
		{"before", new(big.Int).Sub(wasp, common.Big1), false},
		{"wasp", wasp, true},
	} {
		// EIP-7702: the target of a delegated account is part of the prestate,
		// whether the account is the recipient or called by a contract.
		for name, to := range map[string]common.Address{"recipient": delegated, "call": contract} {
			t.Run(tt.name+"/delegation/"+name, func(t *testing.T) {
				code := program.New().Call(uint256.NewInt(50_000), delegated, 0, 0, 0, 0, 0).Bytes()
				var pre map[common.Address]json.RawMessage
				if err := json.Unmarshal(trace(t, to, code, tt.block, `{"includeEmpty":true}`), &pre); err != nil {
					t.Fatal(err)
				}
				if _, ok := pre[delegated]; !ok {
					t.Fatal("delegated account missing from the prestate")
				}
				if _, ok := pre[target]; ok != tt.active {
					t.Fatalf("delegation target in the prestate: have %v, want %v", ok, tt.active)
				}
			})
		}
		// EIP-6780: a contract that was not created in the same transaction
		// survives SELFDESTRUCT, so it has a post state.
		t.Run(tt.name+"/selfdestruct", func(t *testing.T) {
			code := program.New().Selfdestruct(target).Bytes()
			var diff struct {
				Post map[common.Address]json.RawMessage `json:"post"`
			}
			if err := json.Unmarshal(trace(t, contract, code, tt.block, `{"diffMode":true}`), &diff); err != nil {
				t.Fatal(err)
			}
			if _, ok := diff.Post[contract]; ok != tt.active {
				t.Fatalf("contract in the post state: have %v, want %v", ok, tt.active)
			}
		})
	}
}
