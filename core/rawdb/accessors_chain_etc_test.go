// Copyright 2018 The go-ethereum Authors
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

package rawdb

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// TestWriteAncientBlocksPoWBAL checks that the PoW ancient writer stores a block's
// access list like WriteAncientBlocks does, instead of the absence placeholder.
func TestWriteAncientBlocksPoWBAL(t *testing.T) {
	db, err := Open(NewMemoryDatabase(), OpenOptions{Ancient: t.TempDir()})
	if err != nil {
		t.Fatalf("failed to create database with ancient backend: %v", err)
	}
	defer db.Close()

	encoded, accessList := makeTestBAL(t)
	accessListHash := accessList.Hash()
	block := types.NewBlockWithHeader(&types.Header{
		Number:              big.NewInt(0),
		Difficulty:          big.NewInt(1),
		Extra:               []byte("pow-bal block"),
		UncleHash:           types.EmptyUncleHash,
		TxHash:              types.EmptyTxsHash,
		ReceiptHash:         types.EmptyReceiptsHash,
		BlockAccessListHash: &accessListHash,
	}).WithAccessList(accessList)

	receipts := types.EncodeBlockReceiptLists([]types.Receipts{nil})
	if _, err := WriteAncientBlocksPoW(db, []*types.Block{block}, receipts, big.NewInt(1)); err != nil {
		t.Fatalf("WriteAncientBlocksPoW failed: %v", err)
	}
	if blob := ReadAccessListRLP(db, block.Hash(), block.NumberU64()); !bytes.Equal(blob, encoded) {
		t.Fatalf("ReadAccessListRLP: got %x, want %x", blob, encoded)
	}
}

func TestTdStorage(t *testing.T) {
	db := NewMemoryDatabase()

	// Create a test TD to move around the database and make sure it's really new
	hash, td := common.Hash{}, big.NewInt(314)
	if entry := ReadTd(db, hash, 0); entry != nil {
		t.Fatalf("Non existent TD returned: %v", entry)
	}
	// Write and verify the TD in the database
	WriteTd(db, hash, 0, td)
	if entry := ReadTd(db, hash, 0); entry == nil {
		t.Fatalf("Stored TD not found")
	} else if entry.Cmp(td) != 0 {
		t.Fatalf("Retrieved TD mismatch: have %v, want %v", entry, td)
	}
	// Delete the TD and verify the execution
	DeleteTd(db, hash, 0)
	if entry := ReadTd(db, hash, 0); entry != nil {
		t.Fatalf("Deleted TD returned: %v", entry)
	}
}

// TestHashesInRangeByNumbers checks ReadAllHashesInRange, which PoW snap sync uses
// to find the side chain headers left behind in the key-value store.
func TestHashesInRangeByNumbers(t *testing.T) {
	mkHeader := func(number, seq int) *types.Header {
		h := types.Header{
			Difficulty: new(big.Int),
			Number:     big.NewInt(int64(number)),
			GasLimit:   uint64(seq),
		}
		return &h
	}
	db := NewMemoryDatabase()
	// For each number, write N versions of that particular number
	total := 0
	for i := 0; i < 15; i++ {
		for ii := 0; ii < i; ii++ {
			WriteHeader(db, mkHeader(i, ii))
			total++
		}
	}
	if have, want := len(ReadAllHashesInRange(db, 10, 10)), 10; have != want {
		t.Fatalf("Wrong number of hashes read, want %d, got %d", want, have)
	}
	if have, want := len(ReadAllHashesInRange(db, 10, 9)), 0; have != want {
		t.Fatalf("Wrong number of hashes read, want %d, got %d", want, have)
	}
	if have, want := len(ReadAllHashesInRange(db, 0, 100)), total; have != want {
		t.Fatalf("Wrong number of hashes read, want %d, got %d", want, have)
	}
	if have, want := len(ReadAllHashesInRange(db, 9, 10)), 9+10; have != want {
		t.Fatalf("Wrong number of hashes read, want %d, got %d", want, have)
	}
}
