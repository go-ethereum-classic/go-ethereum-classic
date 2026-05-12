// Copyright 2026 The go-ethereum Authors
// This file is part of go-ethereum.
//
// go-ethereum is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// go-ethereum is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with go-ethereum. If not, see <http://www.gnu.org/licenses/>.

package utils

import (
	"io"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/internal/era"
	"github.com/ethereum/go-ethereum/internal/era/execdb"
	"github.com/ethereum/go-ethereum/internal/era/onedb"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/triedb"
)

// TestHistoryImportPoW checks history import on a PoW chain, where
// InsertReceiptChain requires the headers to be inserted first: the upstream
// test runs on a merged chain and never takes that path.
func TestHistoryImportPoW(t *testing.T) {
	for _, tt := range []struct {
		name     string
		builder  func(io.Writer) era.Builder
		filename func(network string, epoch int, root common.Hash) string
		from     func(f era.ReadAtSeekCloser) (era.Era, error)
	}{
		{"era1", onedb.NewBuilder, onedb.Filename, onedb.From},
		{"ere", execdb.NewBuilder, execdb.Filename, execdb.From},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := *params.AllEthashProtocolChanges
			cfg.TerminalTotalDifficulty = nil
			cfg.ChainID = params.ClassicChainConfig.ChainID
			genesis := &core.Genesis{BaseFee: big.NewInt(params.InitialBaseFee), Config: &cfg}

			db, blocks, _ := core.GenerateChainWithGenesis(genesis, ethash.NewFaker(), int(count), nil)
			chain, err := core.NewBlockChain(db, genesis, ethash.NewFaker(), nil)
			if err != nil {
				t.Fatalf("unable to initialize chain: %v", err)
			}
			defer chain.Stop()
			if _, err := chain.InsertChain(blocks); err != nil {
				t.Fatalf("error inserting chain: %v", err)
			}
			dir := t.TempDir()
			if err := ExportHistory(chain, dir, 0, count, tt.builder, tt.filename); err != nil {
				t.Fatalf("error exporting history: %v", err)
			}

			db2, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{})
			if err != nil {
				t.Fatalf("open db: %v", err)
			}
			defer db2.Close()
			genesis.MustCommit(db2, triedb.NewDatabase(db2, triedb.HashDefaults))
			imported, err := core.NewBlockChain(db2, genesis, ethash.NewFaker(), nil)
			if err != nil {
				t.Fatalf("unable to initialize chain: %v", err)
			}
			defer imported.Stop()
			if err := ImportHistory(imported, dir, "classic", tt.from); err != nil {
				t.Fatalf("failed to import chain: %v", err)
			}
			want := chain.CurrentHeader()
			if have := imported.CurrentHeader(); have.Hash() != want.Hash() {
				t.Fatalf("imported head header (%d, %s), want (%d, %s)", have.Number, have.Hash(), want.Number, want.Hash())
			}
			if have := imported.CurrentSnapBlock(); have.Hash() != want.Hash() {
				t.Fatalf("imported head snap block (%d, %s), want (%d, %s)", have.Number, have.Hash(), want.Number, want.Hash())
			}
			if have, wantTd := imported.GetTd(want.Hash(), want.Number.Uint64()), chain.GetTd(want.Hash(), want.Number.Uint64()); have == nil || have.Cmp(wantTd) != 0 {
				t.Fatalf("imported head TD %v, want %v", have, wantTd)
			}
		})
	}
}
