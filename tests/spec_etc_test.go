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

package tests

import (
	"encoding/json"
	"fmt"
	"math/big"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/consensus/etc"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

// The Ethereum Classic execution-spec fixtures, released by
// classix-dev/ethereum-classic-execution-specs and fetched by
// `go run build/ci.go test` into tests/spec-tests-etc.
var (
	etcSpecBlockchainTestDir  = filepath.Join(".", "spec-tests-etc", "fixtures", "blockchain_tests")
	etcSpecStateTestDir       = filepath.Join(".", "spec-tests-etc", "fixtures", "state_tests")
	etcSpecTransactionTestDir = filepath.Join(".", "spec-tests-etc", "fixtures", "transaction_tests")
	etcSpecDifficultyTestDir  = filepath.Join(".", "spec-tests-etc", "fixtures", "difficulty_tests")
)

// etcSpecForkPrefix keeps the ETC networks apart from upstream's entries of the
// same name (Frontier, Homestead) in the Forks map.
const etcSpecForkPrefix = "ETC:"

// etcSpecForks lists the ETC hard forks in activation order, with the chain
// config fields each one switches on.
var etcSpecForks = []struct {
	name  string
	apply func(c *params.ChainConfig, b *big.Int)
}{
	{"Frontier", func(c *params.ChainConfig, b *big.Int) {}},
	{"Homestead", func(c *params.ChainConfig, b *big.Int) { c.HomesteadBlock = b }},
	{"GasReprice", func(c *params.ChainConfig, b *big.Int) { c.EIP150Block = b }},
	{"DieHard", func(c *params.ChainConfig, b *big.Int) {
		c.EIP155Block = b
		c.ECIP1010Transition = b
		c.ECIP1010Length = big.NewInt(2_000_000)
	}},
	{"Gotham", func(c *params.ChainConfig, b *big.Int) {
		c.ECIP1017Block = b
		c.ECIP1017EraRounds = big.NewInt(5_000_000)
	}},
	{"DefuseDifficultyBomb", func(c *params.ChainConfig, b *big.Int) { c.ECIP1041Block = b }},
	{"Atlantis", func(c *params.ChainConfig, b *big.Int) { c.EIP158Block = b; c.ByzantiumBlock = b }},
	{"Agharta", func(c *params.ChainConfig, b *big.Int) { c.ConstantinopleBlock = b; c.PetersburgBlock = b }},
	{"Phoenix", func(c *params.ChainConfig, b *big.Int) { c.IstanbulBlock = b }},
	{"Thanos", func(c *params.ChainConfig, b *big.Int) { c.ECIP1099Block = b }},
	{"Magneto", func(c *params.ChainConfig, b *big.Int) { c.BerlinBlock = b }},
	{"Mystique", func(c *params.ChainConfig, b *big.Int) { c.LondonBlock = b }},
	{"Spiral", func(c *params.ChainConfig, b *big.Int) { c.SpiralBlock = b }},
	{"Wasp", func(c *params.ChainConfig, b *big.Int) { c.WaspBlock = b }},
}

// etcSpecConfig returns a PoW config with the first n ETC forks active from
// genesis and, if next is set, the following fork activated at block 5.
func etcSpecConfig(n int, next bool) *params.ChainConfig {
	c := &params.ChainConfig{ChainID: big.NewInt(61), Ethash: new(params.EthashConfig)}
	for _, f := range etcSpecForks[:n] {
		f.apply(c, big.NewInt(0))
	}
	if next {
		etcSpecForks[n].apply(c, big.NewInt(5))
	}
	return c
}

func init() {
	// Register each fork ("ETC:Atlantis") and transition ("ETC:AtlantisToAghartaAt5").
	for i, f := range etcSpecForks {
		Forks[etcSpecForkPrefix+f.name] = etcSpecConfig(i+1, false)
		if i+1 < len(etcSpecForks) {
			Forks[etcSpecForkPrefix+f.name+"To"+etcSpecForks[i+1].name+"At5"] = etcSpecConfig(i+1, true)
		}
		transactionTestForks = append(transactionTestForks, struct {
			name    string
			isMerge bool
		}{etcSpecForkPrefix + f.name, false})
	}
}

// etcSpecStorageOnlyCreation lists, by fixture file, the cases that complete a
// contract creation over an account holding only storage (nil: every case).
// ETC clears that storage, but getc keeps it since go-ethereum dropped the
// account reset (#29520). The case is unreachable on the ETC chains: such
// accounts predate EIP-161 and their addresses cannot be derived again.
var etcSpecStorageOnlyCreation = map[string]*regexp.Regexp{
	// Out-of-gas and reverting creations leave the same state under both rules.
	"create_tx_storage_only_target.json":          regexp.MustCompile(`-(success|correct-initcode)\]`),
	"create_opcode_storage_only_target.json":      regexp.MustCompile(`-(success|correct-initcode)\]`),
	"create_tx_storage_only_target_later_tx.json": nil,
	"create2collision_storage.json":               nil,
	"dynamic_account_overwrite_empty.json":        nil,
	"init_collision.json":                         nil,
	"revert_in_create_in_init.json":               nil,
	"revert_in_create_in_init_create2.json":       nil,
	"revert_in_create_in_init_opcode.json":        nil,
	"revert_in_create_in_init_tx.json":            nil,
}

// The errors the kept storage causes: a different post state and, in blocks,
// different receipts (pre-Byzantium) or gas used by the initcode's SSTOREs.
var (
	etcSpecStorageOnlyStateErrs = []string{"post state root mismatch"}
	etcSpecStorageOnlyBlockErrs = []string{"invalid merkle root", "invalid receipt root hash", "invalid gas used"}
)

// etcSpecIsStorageOnlyCreation reports whether the named test, a fixture path
// optionally followed by /case, is listed in etcSpecStorageOnlyCreation.
func etcSpecIsStorageOnlyCreation(name string) bool {
	file, testCase, _ := strings.Cut(name, ".json")
	cases, ok := etcSpecStorageOnlyCreation[filepath.Base(file)+".json"]
	return ok && (cases == nil || cases.MatchString(testCase))
}

// etcSpecExpectStorageOnlyDivergence requires err to be one of expected.
func etcSpecExpectStorageOnlyDivergence(t *testing.T, err error, expected []string) {
	t.Helper()
	if err == nil {
		t.Fatal("passes, but getc does not implement ETC's rule for creation over a storage-only account: review the expected failure")
	}
	for _, msg := range expected {
		if strings.Contains(err.Error(), msg) {
			t.Logf("known divergence, storage-only creation: %v", err)
			return
		}
	}
	t.Fatalf("fails other than by the known storage-only creation divergence: %v", err)
}

// TestETCSpecBlocktests runs the ETC execution-spec blockchain tests.
func TestETCSpecBlocktests(t *testing.T) {
	if !common.FileExist(etcSpecBlockchainTestDir) {
		t.Skipf("directory %s does not exist", etcSpecBlockchainTestDir)
	}
	bt := new(testMatcher)

	bt.walk(t, etcSpecBlockchainTestDir, func(t *testing.T, name string, test *BlockTest) {
		test.json.Network = etcSpecForkPrefix + test.json.Network
		if etcSpecIsStorageOnlyCreation(name) {
			etcSpecExpectStorageOnlyDivergence(t, test.Run(false, rawdb.HashScheme, true, nil, RunConfig{}, nil), etcSpecStorageOnlyBlockErrs)
			return
		}
		execBlockTest(t, bt, test)
	})
}

// TestETCSpecState runs the ETC execution-spec state tests.
func TestETCSpecState(t *testing.T) {
	if !common.FileExist(etcSpecStateTestDir) {
		t.Skipf("directory %s does not exist", etcSpecStateTestDir)
	}
	st := new(testMatcher)

	st.walk(t, etcSpecStateTestDir, func(t *testing.T, name string, test *StateTest) {
		post := make(map[string][]stPostState, len(test.json.Post))
		for fork, states := range test.json.Post {
			post[etcSpecForkPrefix+fork] = states
		}
		test.json.Post = post
		if etcSpecIsStorageOnlyCreation(name) {
			for _, subtest := range test.Subtests() {
				t.Run(fmt.Sprintf("%s/%d", subtest.Fork, subtest.Index), func(t *testing.T) {
					test.Run(subtest, vm.Config{}, false, rawdb.HashScheme, func(err error, _ *StateTestState) {
						etcSpecExpectStorageOnlyDivergence(t, err, etcSpecStorageOnlyStateErrs)
					})
				})
			}
			return
		}
		execStateTest(t, st, test)
	})
}

// TestETCSpecTransaction runs the ETC execution-spec transaction tests.
func TestETCSpecTransaction(t *testing.T) {
	if !common.FileExist(etcSpecTransactionTestDir) {
		t.Skipf("directory %s does not exist", etcSpecTransactionTestDir)
	}
	tt := new(testMatcher)

	tt.walk(t, etcSpecTransactionTestDir, func(t *testing.T, name string, test *TransactionTest) {
		result := make(map[string]*ttFork, len(test.Result))
		for fork, expected := range test.Result {
			result[etcSpecForkPrefix+fork] = expected
		}
		test.Result = result
		if err := tt.checkFailure(t, test.Run()); err != nil {
			t.Error(err)
		}
	})
}

// etcDifficultyVector is one case of the ETC difficulty fixtures, computed
// against the ETC mainnet schedule.
type etcDifficultyVector struct {
	ParentTimestamp    math.HexOrDecimal64   `json:"parentTimestamp"`
	ParentDifficulty   *math.HexOrDecimal256 `json:"parentDifficulty"`
	ParentUncles       math.HexOrDecimal64   `json:"parentUncles"`
	CurrentTimestamp   math.HexOrDecimal64   `json:"currentTimestamp"`
	CurrentBlockNumber math.HexOrDecimal64   `json:"currentBlockNumber"`
	CurrentDifficulty  *math.HexOrDecimal256 `json:"currentDifficulty"`
}

// TestETCSpecDifficulty runs the ETC execution-spec difficulty tests.
func TestETCSpecDifficulty(t *testing.T) {
	if !common.FileExist(etcSpecDifficultyTestDir) {
		t.Skipf("directory %s does not exist", etcSpecDifficultyTestDir)
	}
	dt := new(testMatcher)
	dt.walk(t, etcSpecDifficultyTestDir, func(t *testing.T, name string, networks map[string]json.RawMessage) {
		for network, raw := range networks {
			if network == "_info" {
				continue
			}
			var cases map[string]etcDifficultyVector
			if err := json.Unmarshal(raw, &cases); err != nil {
				t.Fatalf("%s: %v", network, err)
			}
			for key, v := range cases {
				parent := &types.Header{
					Difficulty: (*big.Int)(v.ParentDifficulty),
					Time:       uint64(v.ParentTimestamp),
					Number:     new(big.Int).SetUint64(uint64(v.CurrentBlockNumber) - 1),
					UncleHash:  types.EmptyUncleHash,
				}
				if v.ParentUncles != 0 {
					parent.UncleHash = common.Hash{1} // any non-empty uncle set
				}
				got := etc.CalcDifficultyETC(params.ClassicChainConfig, uint64(v.CurrentTimestamp), parent)
				if want := (*big.Int)(v.CurrentDifficulty); got.Cmp(want) != 0 {
					t.Errorf("%s/%s: difficulty %v, want %v", network, key, got, want)
				}
			}
		}
	})
}
