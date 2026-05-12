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

package core

import (
	"bytes"
	"encoding/json"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
)

// The genesis fields and fork blocks of mainnet and Mordor in the Ethereum Classic genesis
// format, https://github.com/etc-clients#ethereum-classic-genesis-file-format.
// etcGenesisFile adds the alloc of the client's preset.
const etcMainnetGenesisHeader = `{
	"config": {
		"chainId": 61, "networkId": 1, "homesteadBlock": 1150000, "gasRepriceBlock": 2500000,
		"dieHardBlock": 3000000, "gothamBlock": 5000000, "defuseDifficultyBombBlock": 5900000,
		"atlantisBlock": 8772000, "aghartaBlock": 9573000, "phoenixBlock": 10500839,
		"thanosBlock": 11700000, "magnetoBlock": 13189133, "mystiqueBlock": 14525000,
		"spiralBlock": 19250000, "ecip1017EraRounds": 5000000
	},
	"nonce": "0x42",
	"timestamp": "0x0",
	"extraData": "0x11bbe8db4e347b4e8c937c1c8370e4b5ed33adb3db69cbdb7a38e1e50b1b82fa",
	"gasLimit": "0x1388",
	"difficulty": "0x400000000",
	"mixhash": "0x0000000000000000000000000000000000000000000000000000000000000000",
	"coinbase": "0x0000000000000000000000000000000000000000"
}`

const etcMordorGenesisHeader = `{
	"config": {
		"chainId": 63, "networkId": 7, "homesteadBlock": 0, "gasRepriceBlock": 0,
		"dieHardBlock": 0, "gothamBlock": 0, "defuseDifficultyBombBlock": 0,
		"atlantisBlock": 0, "aghartaBlock": 301243, "phoenixBlock": 999983,
		"thanosBlock": 2520000, "magnetoBlock": 3985893, "mystiqueBlock": 5520000,
		"spiralBlock": 9957000, "ecip1017EraRounds": 2000000
	},
	"nonce": "0x0",
	"timestamp": "0x5d9676db",
	"extraData": "0x70686f656e697820636869636b656e206162737572642062616e616e61",
	"gasLimit": "0x2fefd8",
	"difficulty": "0x20000",
	"mixhash": "0x0000000000000000000000000000000000000000000000000000000000000000",
	"coinbase": "0x0000000000000000000000000000000000000000"
}`

// readETCGenesisFile decodes the file of a network, mainnet or mordor, in the
// Ethereum Classic genesis format: its header with the alloc of the client's
// preset in the format of EIP-7949, after applying edit to its JSON.
func readETCGenesisFile(t *testing.T, network string, edit func(top, config map[string]any)) (*Genesis, error) {
	t.Helper()
	header, preset := etcMordorGenesisHeader, DefaultMordorGenesisBlock()
	if network == "mainnet" {
		header, preset = etcMainnetGenesisHeader, DefaultClassicGenesisBlock()
	}
	var top map[string]any
	dec := json.NewDecoder(strings.NewReader(header))
	dec.UseNumber()
	if err := dec.Decode(&top); err != nil {
		t.Fatal(err)
	}
	top["alloc"] = preset.Alloc // marshals in the alloc format of EIP-7949
	if edit != nil {
		edit(top, top["config"].(map[string]any))
	}
	data, err := json.Marshal(top)
	if err != nil {
		t.Fatal(err)
	}
	genesis := new(Genesis)
	return genesis, DecodeGenesis(bytes.NewReader(data), genesis)
}

func TestETCGenesisFormatPresets(t *testing.T) {
	tests := []struct {
		file      string
		preset    *Genesis
		hash      common.Hash
		networkID uint64
	}{
		{"mainnet", DefaultClassicGenesisBlock(), params.ClassicGenesisHash, 1},
		{"mordor", DefaultMordorGenesisBlock(), params.MordorGenesisHash, 7},
	}
	for _, tt := range tests {
		genesis, err := readETCGenesisFile(t, tt.file, nil)
		if err != nil {
			t.Fatalf("%s: %v", tt.file, err)
		}
		if hash := genesis.ToBlock().Hash(); hash != tt.hash {
			t.Errorf("%s: genesis hash %x, want %x", tt.file, hash, tt.hash)
		}
		if genesis.Config.NetworkID != tt.networkID {
			t.Errorf("%s: network ID %d, want %d", tt.file, genesis.Config.NetworkID, tt.networkID)
		}
		// The network ID is a flag for the presets, and MESS is not in the format.
		config := *genesis.Config
		config.NetworkID = 0
		preset := *tt.preset.Config
		preset.ECBP1100Transition, preset.ECBP1100DeactivateTransition = nil, nil
		if !reflect.DeepEqual(&config, &preset) {
			t.Errorf("%s: chain config differs from the preset\n got: %#v\nwant: %#v", tt.file, &config, &preset)
		}
	}
}

// TestETCGenesisFormatOtherFiles checks that getc's own genesis files, which
// share spiralBlock with the format, decode as before.
func TestETCGenesisFormatOtherFiles(t *testing.T) {
	for _, preset := range []*Genesis{DefaultClassicGenesisBlock(), DefaultMordorGenesisBlock()} {
		data, err := json.Marshal(preset)
		if err != nil {
			t.Fatal(err)
		}
		genesis := new(Genesis)
		if err := DecodeGenesis(bytes.NewReader(data), genesis); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(genesis.Config, preset.Config) {
			t.Errorf("chain %v: chain config differs from the preset\n got: %#v\nwant: %#v", preset.Config.ChainID, genesis.Config, preset.Config)
		}
	}
}

// TestETCGenesisFormatConfigAbsent checks that a file without config is not
// recognised as the format and decodes as before, with no config.
func TestETCGenesisFormatConfigAbsent(t *testing.T) {
	genesis, err := readETCGenesisFile(t, "mordor", func(top, config map[string]any) {
		delete(top, "config")
		top["excessBlobGas"] = "0x0"
	})
	if err != nil {
		t.Fatal(err)
	}
	if genesis.Config != nil || genesis.ExcessBlobGas == nil {
		t.Fatalf("decoded %+v", genesis)
	}
}

// TestETCGenesisFormatUnknownKeys checks that config keys and top-level fields
// the format does not define are ignored, including those of getc's own
// format, such as MESS and the header fields after London.
func TestETCGenesisFormatUnknownKeys(t *testing.T) {
	want, err := readETCGenesisFile(t, "mordor", nil)
	if err != nil {
		t.Fatal(err)
	}
	genesis, err := readETCGenesisFile(t, "mordor", func(top, config map[string]any) {
		config["fooBlock"] = 1
		config["ecbp1100Transition"] = 1
		config["terminalTotalDifficulty"] = 1
		for _, field := range []string{"foo", "number", "gasUsed", "baseFeePerGas", "excessBlobGas", "Alloc"} {
			top[field] = "0x1"
		}
		top["parentHash"] = "0x" + strings.Repeat("11", 32)
	})
	if err != nil {
		t.Fatal(err)
	}
	if hash := genesis.ToBlock().Hash(); hash != params.MordorGenesisHash {
		t.Errorf("genesis hash %x, want %x", hash, params.MordorGenesisHash)
	}
	if !reflect.DeepEqual(genesis.Config, want.Config) {
		t.Errorf("chain config differs\n got: %#v\nwant: %#v", genesis.Config, want.Config)
	}
}

// TestETCGenesisFormatAbsentFork checks that a fork whose key is absent is not
// set in the chain config.
func TestETCGenesisFormatAbsentFork(t *testing.T) {
	genesis := new(Genesis)
	err := DecodeGenesis(strings.NewReader(`{
		"config": {"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 5, "ThanosBlock": 10, "CHAINID": 88},
		"difficulty": "0x20000", "gasLimit": "0x2fefd8", "alloc": {}
	}`), genesis)
	if err != nil {
		t.Fatal(err)
	}
	want := &params.ChainConfig{
		ChainID:        big.NewInt(63),
		HomesteadBlock: big.NewInt(0),
		EIP150Block:    big.NewInt(5),
		Ethash:         new(params.EthashConfig),
	}
	if !reflect.DeepEqual(genesis.Config, want) {
		t.Errorf("chain config\n got: %#v\nwant: %#v", genesis.Config, want)
	}
}

// TestETCGenesisFormatMixhash checks that the mix hash is read from mixhash, the
// field name of EIP-7949.
func TestETCGenesisFormatMixhash(t *testing.T) {
	want := common.HexToHash("0x1111111111111111111111111111111111111111111111111111111111111111")
	genesis, err := readETCGenesisFile(t, "mordor", func(top, config map[string]any) { top["mixhash"] = want.Hex() })
	if err != nil {
		t.Fatal(err)
	}
	if genesis.Mixhash != want {
		t.Errorf("mix hash %x, want %x", genesis.Mixhash, want)
	}
}

// TestETCGenesisFormatNullKey checks that a fork key of the format set to null
// does not make a go-ethereum genesis file read as the format.
func TestETCGenesisFormatNullKey(t *testing.T) {
	genesis := new(Genesis)
	err := DecodeGenesis(strings.NewReader(`{
		"config": {"chainId": 1, "eip150Block": 0, "byzantiumBlock": 0, "gasRepriceBlock": null},
		"difficulty": "0x20000", "gasLimit": "0x2fefd8", "alloc": {}
	}`), genesis)
	if err != nil {
		t.Fatal(err)
	}
	if genesis.Config.EIP150Block == nil || genesis.Config.ByzantiumBlock == nil || genesis.Config.Ethash != nil {
		t.Fatalf("decoded %+v", genesis.Config)
	}
}

// TestETCGenesisFormatEraRounds checks that ecip1017EraRounds defaults to
// 5,000,000 with gothamBlock, and is not set without it.
func TestETCGenesisFormatEraRounds(t *testing.T) {
	tests := []struct {
		config string
		want   *big.Int
	}{
		{`{"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 0, "dieHardBlock": 0, "gothamBlock": 0}`, big.NewInt(5_000_000)},
		{`{"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 0, "dieHardBlock": 0, "ecip1017EraRounds": 2000000}`, nil},
	}
	for _, tt := range tests {
		genesis := new(Genesis)
		if err := DecodeGenesis(strings.NewReader(`{"config": `+tt.config+`, "difficulty": "0x20000", "gasLimit": "0x2fefd8", "alloc": {}}`), genesis); err != nil {
			t.Fatal(err)
		}
		if got := genesis.Config.ECIP1017EraRounds; (got == nil) != (tt.want == nil) || (got != nil && got.Cmp(tt.want) != 0) {
			t.Errorf("%s: ecip1017EraRounds %v, want %v", tt.config, got, tt.want)
		}
	}
}

// TestETCGenesisFormatAlloc checks that an account with nonce, code and storage
// is read.
func TestETCGenesisFormatAlloc(t *testing.T) {
	addr := common.HexToAddress("0x1000000000000000000000000000000000000001")
	slot, value := common.HexToHash("0x01"), common.HexToHash("0x02")
	genesis, err := readETCGenesisFile(t, "mordor", func(top, config map[string]any) {
		top["alloc"] = map[string]any{addr.Hex(): map[string]any{
			"balance": "0x10", "nonce": "0x3", "code": "0x6000",
			"storage": map[string]string{slot.Hex(): value.Hex()},
		}}
	})
	if err != nil {
		t.Fatal(err)
	}
	account := genesis.Alloc[addr]
	if account.Balance.Uint64() != 16 || account.Nonce != 3 || len(account.Code) != 2 || account.Storage[slot] != value {
		t.Fatalf("account %+v", account)
	}
}
