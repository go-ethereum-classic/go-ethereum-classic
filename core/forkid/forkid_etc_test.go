// Copyright 2024 The go-ethereum Authors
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

package forkid

import (
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

// TestCreationETC verifies the fork ID for Classic and Mordor against the canonical
// ETC values, pinning every ETC fork block and the genesis hash (the FORK_HASH base).
func TestCreationETC(t *testing.T) {
	type testcase struct {
		head uint64
		time uint64
		want ID
	}
	tests := []struct {
		name    string
		config  *params.ChainConfig
		genesis *types.Block
		cases   []testcase
	}{
		{
			"classic",
			params.ClassicChainConfig,
			core.DefaultClassicGenesisBlock().ToBlock(),
			[]testcase{
				{0, 0, ID{Hash: checksumToBytes(0xfc64ec04), Next: 1150000}},
				{1149999, 0, ID{Hash: checksumToBytes(0xfc64ec04), Next: 1150000}},
				{1150000, 0, ID{Hash: checksumToBytes(0x97c2c34c), Next: 2500000}},
				{2499999, 0, ID{Hash: checksumToBytes(0x97c2c34c), Next: 2500000}},
				{2500000, 0, ID{Hash: checksumToBytes(0xdb06803f), Next: 3000000}},
				{2999999, 0, ID{Hash: checksumToBytes(0xdb06803f), Next: 3000000}},
				{3000000, 0, ID{Hash: checksumToBytes(0xaff4bed4), Next: 5000000}},
				{4999999, 0, ID{Hash: checksumToBytes(0xaff4bed4), Next: 5000000}},
				{5000000, 0, ID{Hash: checksumToBytes(0xf79a63c0), Next: 5900000}},
				{5899999, 0, ID{Hash: checksumToBytes(0xf79a63c0), Next: 5900000}},
				{5900000, 0, ID{Hash: checksumToBytes(0x744899d6), Next: 8772000}},
				{8771999, 0, ID{Hash: checksumToBytes(0x744899d6), Next: 8772000}},
				{8772000, 0, ID{Hash: checksumToBytes(0x518b59c6), Next: 9573000}},
				{9572999, 0, ID{Hash: checksumToBytes(0x518b59c6), Next: 9573000}},
				{9573000, 0, ID{Hash: checksumToBytes(0x7ba22882), Next: 10500839}},
				{10500838, 0, ID{Hash: checksumToBytes(0x7ba22882), Next: 10500839}},
				{10500839, 0, ID{Hash: checksumToBytes(0x9007bfcc), Next: 11700000}},
				{11699999, 0, ID{Hash: checksumToBytes(0x9007bfcc), Next: 11700000}},
				{11700000, 0, ID{Hash: checksumToBytes(0xdb63a1ca), Next: 13189133}},
				{13189132, 0, ID{Hash: checksumToBytes(0xdb63a1ca), Next: 13189133}},
				{13189133, 0, ID{Hash: checksumToBytes(0x0f6bf187), Next: 14525000}},
				{14524999, 0, ID{Hash: checksumToBytes(0x0f6bf187), Next: 14525000}},
				{14525000, 0, ID{Hash: checksumToBytes(0x7fd1bb25), Next: 19250000}},
				{19249999, 0, ID{Hash: checksumToBytes(0x7fd1bb25), Next: 19250000}},
				{19250000, 0, ID{Hash: checksumToBytes(0xbe46d57c), Next: 0}},
				{19250001, 0, ID{Hash: checksumToBytes(0xbe46d57c), Next: 0}},
			},
		},
		{
			"mordor",
			params.MordorChainConfig,
			core.DefaultMordorGenesisBlock().ToBlock(),
			[]testcase{
				{0, 0, ID{Hash: checksumToBytes(0x175782aa), Next: 301243}},
				{301242, 0, ID{Hash: checksumToBytes(0x175782aa), Next: 301243}},
				{301243, 0, ID{Hash: checksumToBytes(0x604f6ee1), Next: 999983}},
				{999982, 0, ID{Hash: checksumToBytes(0x604f6ee1), Next: 999983}},
				{999983, 0, ID{Hash: checksumToBytes(0xf42f5539), Next: 2520000}},
				{2519999, 0, ID{Hash: checksumToBytes(0xf42f5539), Next: 2520000}},
				{2520000, 0, ID{Hash: checksumToBytes(0x66b5c286), Next: 3985893}},
				{3985892, 0, ID{Hash: checksumToBytes(0x66b5c286), Next: 3985893}},
				{3985893, 0, ID{Hash: checksumToBytes(0x92b323e0), Next: 5520000}},
				{5519999, 0, ID{Hash: checksumToBytes(0x92b323e0), Next: 5520000}},
				{5520000, 0, ID{Hash: checksumToBytes(0x8c9b1797), Next: 9957000}},
				{9956999, 0, ID{Hash: checksumToBytes(0x8c9b1797), Next: 9957000}},
				{9957000, 0, ID{Hash: checksumToBytes(0x3a6b00d7), Next: 0}},
				{9957001, 0, ID{Hash: checksumToBytes(0x3a6b00d7), Next: 0}},
			},
		},
	}
	for _, tt := range tests {
		for i, ttt := range tt.cases {
			if have := NewID(tt.config, tt.genesis, ttt.head, ttt.time); have != ttt.want {
				t.Errorf("%s case %d (head %d): fork ID mismatch: have %x, want %x", tt.name, i, ttt.head, have, ttt.want)
			}
		}
	}
}

// TestETCGenesisFormatForkID checks that a chain config read from the Ethereum
// Classic genesis format has the fork IDs of the preset: Mordor read from a
// file, and the mainnet preset with what the format sets differently (the
// network ID, and no MESS).
func TestETCGenesisFormatForkID(t *testing.T) {
	mordor := new(core.Genesis)
	err := core.DecodeGenesis(strings.NewReader(`{
		"config": {
			"chainId": 63, "networkId": 7, "homesteadBlock": 0, "gasRepriceBlock": 0,
			"dieHardBlock": 0, "gothamBlock": 0, "defuseDifficultyBombBlock": 0,
			"atlantisBlock": 0, "aghartaBlock": 301243, "phoenixBlock": 999983,
			"thanosBlock": 2520000, "magnetoBlock": 3985893, "mystiqueBlock": 5520000,
			"spiralBlock": 9957000, "ecip1017EraRounds": 2000000
		},
		"timestamp": "0x5d9676db",
		"extraData": "0x70686f656e697820636869636b656e206162737572642062616e616e61",
		"gasLimit": "0x2fefd8",
		"difficulty": "0x20000",
		"alloc": {}
	}`), mordor)
	if err != nil {
		t.Fatal(err)
	}
	mainnet := *params.ClassicChainConfig
	mainnet.NetworkID = 1
	mainnet.ECBP1100Transition, mainnet.ECBP1100DeactivateTransition = nil, nil
	classic := core.DefaultClassicGenesisBlock().ToBlock()
	tests := []struct {
		name           string
		config, preset *params.ChainConfig
		genesis, want  *types.Block
	}{
		{"mordor", mordor.Config, params.MordorChainConfig, mordor.ToBlock(), core.DefaultMordorGenesisBlock().ToBlock()},
		{"classic", &mainnet, params.ClassicChainConfig, classic, classic},
	}
	for _, tt := range tests {
		forks, _ := gatherForks(tt.preset, 0)
		for _, fork := range forks {
			for _, head := range []uint64{fork - 1, fork} {
				if have, want := NewID(tt.config, tt.genesis, head, 0), NewID(tt.preset, tt.want, head, 0); have != want {
					t.Errorf("%s: fork ID at block %d is %x, the preset's %x", tt.name, head, have, want)
				}
			}
		}
	}
}

// TestETCGenesisFormatWaspDevnet checks the genesis hash and fork IDs that
// wasp-devnet-0 publishes for its genesis file
// (https://github.com/etc-clients/devnets/tree/main/wasp-devnet-0).
func TestETCGenesisFormatWaspDevnet(t *testing.T) {
	genesis := new(core.Genesis)
	err := core.DecodeGenesis(strings.NewReader(`{
		"config": {
			"chainId": 655271796, "networkId": 655271796, "homesteadBlock": 0,
			"gasRepriceBlock": 0, "dieHardBlock": 0, "gothamBlock": 0,
			"defuseDifficultyBombBlock": 0, "atlantisBlock": 0, "aghartaBlock": 0,
			"phoenixBlock": 0, "thanosBlock": 0, "magnetoBlock": 0, "mystiqueBlock": 0,
			"spiralBlock": 0, "waspBlock": 100, "ecip1017EraRounds": 5000000
		},
		"nonce": "0x0",
		"timestamp": "0x6b25c900",
		"extraData": "0x776173702d6465766e65742d30",
		"gasLimit": "0x7a1200",
		"difficulty": "0x1000000",
		"mixhash": "0x0000000000000000000000000000000000000000000000000000000000000000",
		"coinbase": "0x0000000000000000000000000000000000000000",
		"alloc": {}
	}`), genesis)
	if err != nil {
		t.Fatal(err)
	}
	block := genesis.ToBlock()
	if have, want := block.Hash(), common.HexToHash("0x4ae796ad25dfc961be00469749ee356b1433acdde5d13e6b0befa019514663e8"); have != want {
		t.Errorf("genesis hash is %x, want %x", have, want)
	}
	for _, tt := range []struct {
		head uint64
		want ID
	}{
		{99, ID{Hash: checksumToBytes(0x3e50e531), Next: 100}},
		{100, ID{Hash: checksumToBytes(0x259dae6b), Next: 0}},
	} {
		if have := NewID(genesis.Config, block, tt.head, 0); have != tt.want {
			t.Errorf("fork ID at block %d is %v, want %v", tt.head, have, tt.want)
		}
	}
}
