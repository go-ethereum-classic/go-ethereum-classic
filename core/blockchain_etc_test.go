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
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

// TestInsertReceiptChainPoWRejectsMissingParentTd guards against a silent
// fallback in writeAncient where, if the parent TD is missing on a PoW
// chain, the ancient writer downgraded to the no-TD upstream variant and
// left the freezer with nil-difficulty ancients. The fix returns
// ErrUnknownAncestor instead, matching the WriteHeaders semantics.
func TestInsertReceiptChainPoWRejectsMissingParentTd(t *testing.T) {
	// PoW config: Ethash != nil AND TerminalTotalDifficulty == nil,
	// so chainConfig.IsPow() returns true.
	cfg := *params.AllEthashProtocolChanges
	cfg.TerminalTotalDifficulty = nil

	gspec := &Genesis{
		BaseFee: big.NewInt(params.InitialBaseFee),
		Config:  &cfg,
	}
	genDb, blocks, receipts := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 8, nil)
	_ = genDb

	db, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	bc, err := NewBlockChain(db, gspec, ethash.NewFaker(), DefaultConfig())
	if err != nil {
		t.Fatalf("new blockchain: %v", err)
	}
	defer bc.Stop()

	// Populate TDs for blocks 1..4 by importing them normally.
	if _, err := bc.InsertChain(blocks[:4]); err != nil {
		t.Fatalf("InsertChain prefix: %v", err)
	}
	// Snap sync inserts the headers before their bodies and receipts.
	if _, err := bc.InsertHeaderChain(blockHeaders(blocks[4:]), 1); err != nil {
		t.Fatalf("InsertHeaderChain suffix: %v", err)
	}

	// Simulate TD-store corruption: drop the TD for block #4 (blocks[3]).
	// Now blocks[4]'s parent TD lookup returns nil, which is exactly the
	// condition the buggy fallback masked by writing ancients without TD.
	rawdb.DeleteTd(db, blocks[3].Hash(), 4)
	bc.hc.tdCache.Purge()

	// ancientLimit covers blocks[4:], forcing them through writeAncient.
	_, err = bc.InsertReceiptChain(blocks[4:], types.EncodeBlockReceiptLists(receipts[4:]), 8)
	if !errors.Is(err, consensus.ErrUnknownAncestor) {
		t.Fatalf("InsertReceiptChain on PoW with missing parent TD: want ErrUnknownAncestor, got %v", err)
	}
}

// TestInsertReceiptChainSkipsSeals checks that InsertReceiptChain validates the
// headers without their seals: snap sync checked them sparsely when it inserted
// the headers, and checking all of them again starves the sync.
func TestInsertReceiptChainSkipsSeals(t *testing.T) {
	cfg := *params.AllEthashProtocolChanges
	cfg.TerminalTotalDifficulty = nil
	gspec := &Genesis{BaseFee: big.NewInt(params.InitialBaseFee), Config: &cfg}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 8, nil)

	db, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	engine := &sealRecorder{Engine: ethash.NewFaker()}
	bc, err := NewBlockChain(db, gspec, engine, DefaultConfig())
	if err != nil {
		t.Fatalf("new blockchain: %v", err)
	}
	defer bc.Stop()

	if _, err := bc.InsertHeaderChain(blockHeaders(blocks), 1); err != nil {
		t.Fatalf("insert headers: %v", err)
	}
	engine.seals = nil
	if _, err := bc.InsertReceiptChain(blocks, types.EncodeBlockReceiptLists(receipts), 0); err != nil {
		t.Fatalf("insert receipts: %v", err)
	}
	if len(engine.seals) != len(blocks) {
		t.Fatalf("engine got %d seal flags for %d headers", len(engine.seals), len(blocks))
	}
	for i, s := range engine.seals {
		if s {
			t.Fatalf("seal of header %d requested", i)
		}
	}
}

// blockHeaders returns the headers of the given blocks.
func blockHeaders(blocks []*types.Block) []*types.Header {
	headers := make([]*types.Header, len(blocks))
	for i, block := range blocks {
		headers[i] = block.Header()
	}
	return headers
}

// pausingVerifier holds header verification results back until resumed, so a
// test can run a chain operation between InsertReceiptChain's lock-free header
// validation and its locked writes. It must not implement sealSelectiveVerifier,
// or header validation would bypass VerifyHeaders and never pause.
type pausingVerifier struct {
	consensus.Engine
	verified chan struct{}
	resume   chan struct{}
}

func (e *pausingVerifier) VerifyHeaders(chain consensus.ChainHeaderReader, headers []*types.Header) (chan<- struct{}, <-chan error) {
	abort, results := e.Engine.VerifyHeaders(chain, headers)
	if e.verified == nil {
		return abort, results
	}
	out := make(chan error, len(headers))
	go func() {
		errs := make([]error, len(headers))
		for i := range headers {
			errs[i] = <-results
		}
		close(e.verified)
		<-e.resume
		for _, err := range errs {
			out <- err
		}
	}()
	return abort, out
}

// TestInsertReceiptChainAfterRollback checks that a snap sync receipt insertion
// validated before the downloader rolls back its uncertain headers does not
// write them back: the rollback runs while content processing may still be
// committing, and InsertReceiptChain must notice the headers are gone.
func TestInsertReceiptChainAfterRollback(t *testing.T) {
	cfg := *params.AllEthashProtocolChanges
	cfg.TerminalTotalDifficulty = nil
	gspec := &Genesis{BaseFee: big.NewInt(params.InitialBaseFee), Config: &cfg}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 8, nil)

	for _, ancientLimit := range []uint64{0, 9} {
		db, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{})
		if err != nil {
			t.Fatalf("open db: %v", err)
		}
		engine := &pausingVerifier{Engine: ethash.NewFaker()}
		bc, err := NewBlockChain(db, gspec, engine, DefaultConfig())
		if err != nil {
			t.Fatalf("new blockchain: %v", err)
		}
		if _, err := bc.InsertHeaderChain(blockHeaders(blocks), 0); err != nil {
			t.Fatalf("ancientLimit %d: insert headers: %v", ancientLimit, err)
		}
		engine.verified, engine.resume = make(chan struct{}), make(chan struct{})
		done := make(chan error, 1)
		go func() {
			_, err := bc.InsertReceiptChain(blocks[4:], types.EncodeBlockReceiptLists(receipts[4:]), ancientLimit)
			done <- err
		}()
		<-engine.verified
		rollbackErr := bc.SetHead(2)
		close(engine.resume)
		err = <-done
		if rollbackErr != nil {
			t.Errorf("ancientLimit %d: rollback: %v", ancientLimit, rollbackErr)
		}
		// Only the missing header check tells the rollback happened: the missing
		// parent TD would also stop the ancient write, but not the live one.
		if err == nil || !strings.Contains(err.Error(), "containing header #") {
			t.Errorf("ancientLimit %d: receipt insertion after rollback: want unknown header error, got %v", ancientLimit, err)
		}
		if head := bc.CurrentHeader().Number.Uint64(); head != 2 {
			t.Errorf("ancientLimit %d: head header %d, want 2", ancientLimit, head)
		}
		if head := bc.CurrentSnapBlock().Number.Uint64(); head != 0 {
			t.Errorf("ancientLimit %d: head snap block %d, want 0", ancientLimit, head)
		}
		bc.Stop()
		db.Close()
	}
}

// TestInsertReceiptChainKeepsHeadHeader checks that on a PoW chain receipt
// insertion only advances the snap block and leaves the head header, set by the
// header download running ahead, where it is. Moving it back to the last block
// with a body would make the rollback of uncertain headers, which rewinds from
// the head header, leave them in place.
func TestInsertReceiptChainKeepsHeadHeader(t *testing.T) {
	cfg := *params.AllEthashProtocolChanges
	cfg.TerminalTotalDifficulty = nil
	gspec := &Genesis{BaseFee: big.NewInt(params.InitialBaseFee), Config: &cfg}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 8, nil)

	for _, ancientLimit := range []uint64{0, 5} {
		db, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{})
		if err != nil {
			t.Fatalf("open db: %v", err)
		}
		// Snap sync records its pivot before downloading, which keeps SetHead
		// from wiping the frozen segment below the stateless head block.
		rawdb.WriteLastPivotNumber(db, 8)
		bc, err := NewBlockChain(db, gspec, ethash.NewFaker(), DefaultConfig())
		if err != nil {
			t.Fatalf("new blockchain: %v", err)
		}
		if _, err := bc.InsertHeaderChain(blockHeaders(blocks), 0); err != nil {
			t.Fatalf("ancientLimit %d: insert headers: %v", ancientLimit, err)
		}
		if _, err := bc.InsertReceiptChain(blocks[:4], types.EncodeBlockReceiptLists(receipts[:4]), ancientLimit); err != nil {
			t.Fatalf("ancientLimit %d: insert receipts: %v", ancientLimit, err)
		}
		if head := bc.CurrentHeader().Number.Uint64(); head != 8 {
			t.Errorf("ancientLimit %d: head header %d, want 8", ancientLimit, head)
		}
		if head := bc.CurrentSnapBlock().Number.Uint64(); head != 4 {
			t.Errorf("ancientLimit %d: head snap block %d, want 4", ancientLimit, head)
		}
		if err := bc.SetHead(6); err != nil {
			t.Fatalf("ancientLimit %d: rollback: %v", ancientLimit, err)
		}
		if head := bc.CurrentHeader().Number.Uint64(); head != 6 {
			t.Errorf("ancientLimit %d: head header after rollback %d, want 6", ancientLimit, head)
		}
		for _, block := range blocks[6:] {
			if bc.HasHeader(block.Hash(), block.NumberU64()) {
				t.Errorf("ancientLimit %d: header #%d survived the rollback", ancientLimit, block.NumberU64())
			}
		}
		bc.Stop()
		db.Close()
	}
}

// TestInsertReceiptChainPoWDeletesFrozenFromKV checks that on a PoW chain, whose
// header download runs ahead and writes headers and TDs to the key-value store,
// moving their blocks to the ancient store deletes them there, side chains
// included, instead of leaving dead copies behind.
func TestInsertReceiptChainPoWDeletesFrozenFromKV(t *testing.T) {
	cfg := *params.AllEthashProtocolChanges
	cfg.TerminalTotalDifficulty = nil
	gspec := &Genesis{BaseFee: big.NewInt(params.InitialBaseFee), Config: &cfg}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 8, nil)
	_, side, _ := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 2, func(i int, b *BlockGen) {
		b.SetCoinbase(common.Address{0x01})
	})

	db, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	bc, err := NewBlockChain(db, gspec, ethash.NewFaker(), DefaultConfig())
	if err != nil {
		t.Fatalf("new blockchain: %v", err)
	}
	defer bc.Stop()

	for _, chain := range [][]*types.Block{blocks, side} {
		if _, err := bc.InsertHeaderChain(blockHeaders(chain), 1); err != nil {
			t.Fatalf("insert headers: %v", err)
		}
	}
	if _, err := bc.InsertReceiptChain(blocks, types.EncodeBlockReceiptLists(receipts), 9); err != nil {
		t.Fatalf("insert receipts: %v", err)
	}
	if frozen, _ := db.Ancients(); frozen != 9 {
		t.Fatalf("frozen items %d, want 9", frozen)
	}
	// The header download filled the caches, so drop them to read what survived
	// in the database.
	bc.hc.headerCache.Purge()
	bc.hc.tdCache.Purge()
	bc.hc.numberCache.Purge()
	for _, block := range blocks {
		if hashes := rawdb.ReadAllHashes(db, block.NumberU64()); len(hashes) != 0 {
			t.Errorf("block #%d: %d headers left in the key-value store", block.NumberU64(), len(hashes))
		}
		if header := bc.GetHeaderByNumber(block.NumberU64()); header == nil || header.Hash() != block.Hash() {
			t.Errorf("block #%d: canonical header lost", block.NumberU64())
		}
		if td := bc.GetTd(block.Hash(), block.NumberU64()); td == nil {
			t.Errorf("block #%d: total difficulty lost", block.NumberU64())
		}
	}
}

// TestInsertReceiptChainLiveTd checks that every block InsertReceiptChain writes
// to the key-value store gets its total difficulty, not only the first one of
// the batch: the parent TD of the others is still in the unwritten batch, and the
// freezer refuses to freeze a block without its TD.
func TestInsertReceiptChainLiveTd(t *testing.T) {
	gspec := &Genesis{BaseFee: big.NewInt(params.InitialBaseFee), Config: params.AllEthashProtocolChanges}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 3, nil)

	db := rawdb.NewMemoryDatabase()
	bc, err := NewBlockChain(db, gspec, ethash.NewFaker(), DefaultConfig())
	if err != nil {
		t.Fatalf("new blockchain: %v", err)
	}
	defer bc.Stop()

	if _, err := bc.InsertReceiptChain(blocks, types.EncodeBlockReceiptLists(receipts), 0); err != nil {
		t.Fatalf("insert receipts: %v", err)
	}
	td := rawdb.ReadTd(db, bc.Genesis().Hash(), 0)
	for _, block := range blocks {
		td = new(big.Int).Add(td, block.Difficulty())
		if have := rawdb.ReadTd(db, block.Hash(), block.NumberU64()); have == nil || have.Cmp(td) != 0 {
			t.Fatalf("block %d: td %v, want %v", block.NumberU64(), have, td)
		}
	}
}
