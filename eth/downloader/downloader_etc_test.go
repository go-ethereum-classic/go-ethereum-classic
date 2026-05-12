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

package downloader

import (
	"errors"
	"fmt"
	"math/big"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/eth/protocols/eth"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/params"
)

// Tests of the PoW sync driver (LegacySync), mostly ported from the pre-merge
// downloader tests that upstream purged along with the driver itself.

// legacyTesterPeer is a downloadTesterPeer able to misbehave on header requests
// the way the pre-merge tester peers could.
type legacyTesterPeer struct {
	*downloadTesterPeer

	lock            sync.Mutex
	withholdHeaders map[common.Hash]struct{}                   // Headers deleted from every header reply
	syncInitHook    func()                                     // Run once, under lock, on the first skeleton request
	stallHeaders    func(origin uint64, amount, skip int) bool // Header requests by number left unanswered
}

// The tester of the upstream tests runs on params.TestChainConfig, whose
// terminal total difficulty makes the chain not PoW (ChainConfig.IsPow) and
// switches core to its post-merge code paths; its pregenerated chains carry
// EIP-1559 base fees, invalid on a PoW chain. The PoW sync driver is tested on
// a perpetual PoW local chain instead, as on Ethereum Classic, syncing PoW test
// chains generated on first use.
var (
	legacyConfig = func() *params.ChainConfig {
		config := *params.TestChainConfig
		config.TerminalTotalDifficulty = nil
		return &config
	}()
	legacyGspec = &core.Genesis{
		Config: legacyConfig,
		Alloc:  types.GenesisAlloc{testAddress: {Balance: big.NewInt(1000000000000000)}},
	}
	legacyChainsOnce sync.Once
	legacyChainBase  *testChain // Same length as testChainBase
	legacyChainForkA *testChain // legacyChainBase plus 80 blocks
	legacyChainForkB *testChain // legacyChainBase plus 81 other blocks

	legacyBlockchains     = make(map[common.Hash]*core.BlockChain)
	legacyBlockchainsLock sync.Mutex
)

// legacyChains generates the PoW test chains on first use.
func legacyChains() {
	legacyChainsOnce.Do(func() {
		db, blocks, _ := core.GenerateChainWithGenesis(legacyGspec, ethash.NewFaker(), blockCacheMaxItems+200-1, legacyBlockGen(0, true))
		legacyChainBase = &testChain{blocks: append([]*types.Block{legacyGspec.ToBlock()}, blocks...)}

		head := blocks[len(blocks)-1]
		forkA, _ := core.GenerateChain(legacyConfig, head, ethash.NewFaker(), db, 80, legacyBlockGen(1, false))
		forkB, _ := core.GenerateChain(legacyConfig, head, ethash.NewFaker(), db, 81, legacyBlockGen(2, false))
		legacyChainForkA = &testChain{blocks: append(legacyChainBase.copy(len(legacyChainBase.blocks)).blocks, forkA...)}
		legacyChainForkB = &testChain{blocks: append(legacyChainBase.copy(len(legacyChainBase.blocks)).blocks, forkB...)}
	})
}

// legacyBlockGen fills blocks like testChain.generate: from genesis, every 22nd
// block carries a transaction, and every 5th block has an uncle.
func legacyBlockGen(seed byte, txs bool) func(int, *core.BlockGen) {
	return func(i int, block *core.BlockGen) {
		block.SetCoinbase(common.Address{seed})
		if txs && i%22 == 0 {
			signer := types.MakeSigner(legacyConfig, block.Number(), block.Timestamp())
			tx, err := types.SignTx(types.NewTransaction(block.TxNonce(testAddress), common.Address{seed}, big.NewInt(1000), params.TxGas, big.NewInt(1), nil), signer, testKey)
			if err != nil {
				panic(err)
			}
			block.AddTx(tx)
		}
		if i > 0 && i%5 == 0 {
			block.AddUncle(&types.Header{
				ParentHash: block.PrevBlock(i - 2).Hash(),
				Number:     big.NewInt(block.Number().Int64() - 1),
			})
		}
	}
}

// newLegacyBlockchain is newTestBlockchain for the PoW test chains. The returned
// chains are *shared*, so *do not* mutate them.
func newLegacyBlockchain(blocks []*types.Block) *core.BlockChain {
	legacyBlockchainsLock.Lock()
	defer legacyBlockchainsLock.Unlock()

	head := legacyGspec.ToBlock().Hash()
	if len(blocks) > 0 {
		head = blocks[len(blocks)-1].Hash()
	}
	if chain, ok := legacyBlockchains[head]; ok {
		return chain
	}
	chain, err := core.NewBlockChain(rawdb.NewMemoryDatabase(), legacyGspec, ethash.NewFaker(), nil)
	if err != nil {
		panic(err)
	}
	if n, err := chain.InsertChain(blocks); err != nil {
		panic(fmt.Sprintf("block %d: %v", n, err))
	}
	legacyBlockchains[head] = chain
	return chain
}

// newLegacyTester creates a downloader tester on a perpetual PoW local chain.
func newLegacyTester(t *testing.T, mode SyncMode) *downloadTester {
	legacyChains()

	tester := newTesterWithGenesis(t, mode, nil, false, legacyGspec, ethash.NewFaker())
	if !tester.chain.Config().IsPow() {
		t.Fatalf("local chain is not PoW")
	}
	return tester
}

// newLegacyTesterWithScheme is newLegacyTester with the given state scheme.
func newLegacyTesterWithScheme(t *testing.T, mode SyncMode, scheme string) *downloadTester {
	legacyChains()

	// The state histories live in the ancient store, on disk to outlast the tester
	db, err := rawdb.Open(rawdb.NewMemoryDatabase(), rawdb.OpenOptions{Ancient: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return openLegacyTester(t, db, mode, scheme)
}

// openLegacyTester creates a downloader tester on the PoW local chain stored in
// db, as a node starting on it does.
func openLegacyTester(t *testing.T, db ethdb.Database, mode SyncMode, scheme string) *downloadTester {
	chain, err := core.NewBlockChain(db, legacyGspec, ethash.NewFaker(), core.DefaultConfig().WithStateScheme(scheme))
	if err != nil {
		t.Fatal(err)
	}
	tester := &downloadTester{
		db:    db,
		chain: chain,
		peers: make(map[string]*downloadTesterPeer),
	}
	tester.downloader = New(db, mode, chain, tester.dropPeer, nil, false)
	return tester
}

// newLegacyPeer registers a new misbehaving-capable block download source into
// the downloader.
func (dl *downloadTester) newLegacyPeer(id string, version uint, blocks []*types.Block) *legacyTesterPeer {
	dl.lock.Lock()
	defer dl.lock.Unlock()

	peer := &legacyTesterPeer{
		downloadTesterPeer: &downloadTesterPeer{
			dl:             dl,
			id:             id,
			chain:          newLegacyBlockchain(blocks),
			withholdBodies: make(map[common.Hash]struct{}),
			dropped:        make(chan error, 1),
		},
		withholdHeaders: make(map[common.Hash]struct{}),
	}
	dl.peers[id] = peer.downloadTesterPeer

	if err := dl.downloader.RegisterPeer(id, version, peer); err != nil {
		panic(err)
	}
	if err := dl.downloader.snapSyncer.Register(peer); err != nil {
		panic(err)
	}
	return peer
}

// legacySync starts synchronizing with a remote peer through the PoW sync
// driver, blocking until it completes.
func (dl *downloadTester) legacySync(id string, td *big.Int, mode SyncMode) error {
	dl.lock.RLock()
	head := dl.peers[id].chain.CurrentBlock()
	if td == nil {
		// If no particular TD was requested, load from the peer's blockchain
		td = dl.peers[id].chain.GetTd(head.Hash(), head.Number.Uint64())
	}
	dl.lock.RUnlock()

	// Synchronise with the chosen peer and ensure proper cleanup afterwards
	err := dl.downloader.LegacySync(id, head.Hash(), td, mode)
	select {
	case <-dl.downloader.cancelCh:
		// Ok, downloader fully cancelled after sync cycle
	default:
		// Downloader is still accepting packets, can block a peer up
		panic("downloader active post sync cycle") // panic will be caught by tester
	}
	return err
}

// RequestHeadersByHash serves the header query, applying the peer's misbehaviours.
func (p *legacyTesterPeer) RequestHeadersByHash(origin common.Hash, amount int, skip int, reverse bool, sink chan *eth.Response) (*eth.Request, error) {
	return p.serveHeaders(eth.HashOrNumber{Hash: origin}, amount, skip, reverse, sink)
}

// RequestHeadersByNumber serves the header query, applying the peer's misbehaviours.
func (p *legacyTesterPeer) RequestHeadersByNumber(origin uint64, amount int, skip int, reverse bool, sink chan *eth.Response) (*eth.Request, error) {
	return p.serveHeaders(eth.HashOrNumber{Number: origin}, amount, skip, reverse, sink)
}

func (p *legacyTesterPeer) serveHeaders(origin eth.HashOrNumber, amount int, skip int, reverse bool, sink chan *eth.Response) (*eth.Request, error) {
	p.lock.Lock()
	defer p.lock.Unlock()

	req := &eth.Request{
		Peer: p.id,
	}
	byNumber := origin.Hash == (common.Hash{})

	// The skeleton is first requested right after the ancestor lookup, which
	// is where the pre-merge downloader ran its syncInitHook.
	if byNumber && amount == MaxSkeletonSize && skip == MaxHeaderFetch-1 && p.syncInitHook != nil {
		p.syncInitHook()
		p.syncInitHook = nil
	}
	if byNumber && p.stallHeaders != nil && p.stallHeaders(origin.Number, amount, skip) {
		return req, nil // never answered, the downloader has to time out
	}
	// Service the header query via the live handler code
	rlpHeaders := eth.ServiceGetBlockHeadersQuery(p.chain, &eth.GetBlockHeadersRequest{
		Origin:  origin,
		Amount:  uint64(amount),
		Skip:    uint64(skip),
		Reverse: reverse,
	}, nil)
	var (
		headers []*types.Header
		hashes  []common.Hash
	)
	for _, header := range unmarshalRlpHeaders(rlpHeaders) {
		// If a malicious peer is simulated withholding headers, delete them
		hash := header.Hash()
		if _, ok := p.withholdHeaders[hash]; ok {
			continue
		}
		headers = append(headers, header)
		hashes = append(hashes, hash)
	}
	// Deliver the headers to the downloader
	res := &eth.Response{
		Req:  req,
		Res:  (*eth.BlockHeadersRequest)(&headers),
		Meta: hashes,
		Time: 1,
		Done: make(chan error, 1), // Ignore the returned status
	}
	go func() {
		sink <- res
	}()
	return req, nil
}

// assertLegacyHead checks that the local chain is the given one, all of its
// heads included, with the head state present.
func assertLegacyHead(t *testing.T, tester *downloadTester, chain *testChain) {
	t.Helper()

	assertOwnChain(t, tester, len(chain.blocks))

	want := chain.blocks[len(chain.blocks)-1]
	if have := tester.chain.CurrentHeader().Hash(); have != want.Hash() {
		t.Fatalf("head header mismatch: have %x, want %x", have, want.Hash())
	}
	if have := tester.chain.CurrentSnapBlock().Hash(); have != want.Hash() {
		t.Fatalf("head snap block mismatch: have %x, want %x", have, want.Hash())
	}
	if have := tester.chain.CurrentBlock().Hash(); have != want.Hash() {
		t.Fatalf("head block mismatch: have %x, want %x", have, want.Hash())
	}
	if !tester.chain.HasState(want.Root()) {
		t.Fatalf("head state %x missing", want.Root())
	}
}

// Tests that simple synchronization against a canonical chain works correctly.
// In this test common ancestor lookup should be short circuited and not require
// binary searching.
func TestLegacyCanonicalSynchronisationFull(t *testing.T) {
	testLegacyCanonSync(t, eth.ETH69, FullSync)
}
func TestLegacyCanonicalSynchronisationSnap(t *testing.T) {
	testLegacyCanonSync(t, eth.ETH69, SnapSync)
}

func testLegacyCanonSync(t *testing.T, protocol uint, mode SyncMode) {
	tester := newLegacyTester(t, mode)
	defer tester.terminate()

	// Create a small enough block chain to download
	chain := legacyChainBase.shorten(blockCacheMaxItems - 15)
	tester.newLegacyPeer("peer", protocol, chain.blocks[1:])

	// Synchronise with the peer and make sure all relevant data was retrieved
	if err := tester.legacySync("peer", nil, mode); err != nil {
		t.Fatalf("failed to synchronise blocks: %v", err)
	}
	assertLegacyHead(t, tester, chain)

	// A snap sync must have recorded its pivot, so a rollback beyond it would
	// re-enable snap sync.
	if mode == SnapSync {
		want := uint64(len(chain.blocks) - 1 - fsMinFullBlocks)
		if have := rawdb.ReadLastPivotNumber(tester.db); have == nil || *have != want {
			t.Fatalf("last pivot mismatch: have %v, want %d", have, want)
		}
	}
}

// Tests that a node configured for snap sync can sync a chain too short to have
// a pivot, as a new devnet's, and that its state stays usable afterwards.
func TestLegacySnapSyncShortChain(t *testing.T) {
	for _, scheme := range []string{rawdb.HashScheme, rawdb.PathScheme} {
		for _, head := range []int{1, fsMinFullBlocks - 1, fsMinFullBlocks, fsMinFullBlocks + 1} {
			t.Run(fmt.Sprintf("%s/%d", scheme, head), func(t *testing.T) {
				tester := newLegacyTesterWithScheme(t, SnapSync, scheme)
				defer tester.terminate()

				chain := legacyChainBase.shorten(head + 1)
				tester.newLegacyPeer("peer", eth.ETH69, chain.blocks[1:])
				if err := tester.legacySync("peer", nil, SnapSync); err != nil {
					t.Fatalf("failed to synchronise blocks: %v", err)
				}
				assertLegacyHead(t, tester, chain)

				if mode := tester.downloader.ConfigSyncMode(); mode != FullSync {
					t.Fatalf("sync mode mismatch: have %v, want %v", mode, FullSync)
				}
				// The next block, mined locally or propagated, is imported.
				if _, err := tester.chain.InsertChain(types.Blocks{legacyChainBase.blocks[head+1]}); err != nil {
					t.Fatalf("failed to insert the next block: %v", err)
				}
			})
		}
	}
}

// Tests that a snap sync failing before its boundaries are known leaves the
// local state usable.
func TestLegacySnapSyncEarlyFailure(t *testing.T) {
	for _, scheme := range []string{rawdb.HashScheme, rawdb.PathScheme} {
		t.Run(scheme, func(t *testing.T) {
			tester := newLegacyTesterWithScheme(t, SnapSync, scheme)
			defer tester.terminate()
			tester.downloader.peers.rates.OverrideTTLLimit = time.Second

			// Silent during the binary search for the common ancestor
			peer := tester.newLegacyPeer("stall", eth.ETH69, legacyChainBase.blocks[1:])
			peer.stallHeaders = func(origin uint64, amount, skip int) bool { return amount == 1 }
			if err := tester.legacySync("stall", nil, SnapSync); err == nil {
				t.Fatalf("succeeded stalling synchronisation")
			}
			if mode := tester.downloader.ConfigSyncMode(); mode != SnapSync {
				t.Fatalf("sync mode mismatch: have %v, want %v", mode, SnapSync)
			}
			if _, err := tester.chain.InsertChain(types.Blocks{legacyChainBase.blocks[1]}); err != nil {
				t.Fatalf("failed to insert a block: %v", err)
			}
		})
	}
}

// Tests that a peer serving a short chain under an inflated total difficulty
// does not end the snap sync of an empty node, not even across a restart.
func TestLegacyShortChainStarvationAttack(t *testing.T) {
	for _, scheme := range []string{rawdb.HashScheme, rawdb.PathScheme} {
		for _, head := range []int{fsMinFullBlocks / 2, fsMinFullBlocks} {
			for _, stall := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d/stall=%v", scheme, head, stall), func(t *testing.T) {
					tester := newLegacyTesterWithScheme(t, SnapSync, scheme)
					defer func() { tester.terminate() }()

					peer := tester.newLegacyPeer("attack", eth.ETH69, legacyChainBase.blocks[1:head+1])
					if stall {
						// Silent on the request past its head, which ends the header stream
						tester.downloader.peers.rates.OverrideTTLLimit = time.Second
						peer.stallHeaders = func(origin uint64, amount, skip int) bool {
							return skip == 0 && origin == uint64(head)+1
						}
					}
					err := tester.legacySync("attack", big.NewInt(1_000_000_000_000), SnapSync)
					if err == nil || (!stall && err != errStallingPeer) {
						t.Fatalf("synchronisation error mismatch: have %v, want %v", err, errStallingPeer)
					}
					if tester.downloader.peers.Peer("attack") != nil {
						t.Fatalf("stalling peer not dropped")
					}
					assertLegacyHead(t, tester, legacyChainBase.shorten(1))
					if mode := tester.downloader.ConfigSyncMode(); mode != SnapSync {
						t.Fatalf("sync mode mismatch: have %v, want %v", mode, SnapSync)
					}
					// Restart the node and sync with a valid peer
					tester.terminate()
					tester = openLegacyTester(t, tester.db, SnapSync, scheme)
					if mode := tester.downloader.ConfigSyncMode(); mode != SnapSync {
						t.Fatalf("sync mode mismatch after restart: have %v, want %v", mode, SnapSync)
					}
					chain := legacyChainBase.shorten(blockCacheMaxItems - 15)
					tester.newLegacyPeer("valid", eth.ETH69, chain.blocks[1:])
					if err := tester.legacySync("valid", nil, SnapSync); err != nil {
						t.Fatalf("failed to synchronise blocks: %v", err)
					}
					assertLegacyHead(t, tester, chain)
					if rawdb.ReadLastPivotNumber(tester.db) == nil {
						t.Fatalf("valid chain not snap synced")
					}
				})
			}
		}
	}
}

// Tests that a node configured for snap sync with blocks of its own, as a miner
// of a new devnet, reorgs to a heavier short chain, and that it does not lose
// its blocks to a peer that breaks its promised total difficulty.
func TestLegacyShortChainOwnBlocks(t *testing.T) {
	legacyChains()
	own := legacyChainBase.shorten(21)
	_, fork, _ := core.GenerateChainWithGenesis(legacyGspec, ethash.NewFaker(), fsMinFullBlocks/2, legacyBlockGen(7, false))

	tests := []struct {
		name   string
		blocks []*types.Block
		td     *big.Int // nil for the actual one
		err    error
		head   common.Hash
	}{
		{"fork", fork, nil, nil, fork[len(fork)-1].Hash()},
		{"attack", legacyChainBase.blocks[1:33], big.NewInt(1_000_000_000_000), errStallingPeer, legacyChainBase.blocks[32].Hash()},
	}
	for _, scheme := range []string{rawdb.HashScheme, rawdb.PathScheme} {
		for _, tt := range tests {
			t.Run(scheme+"/"+tt.name, func(t *testing.T) {
				tester := newLegacyTesterWithScheme(t, SnapSync, scheme)
				defer tester.terminate()

				if _, err := tester.chain.InsertChain(own.blocks[1:]); err != nil {
					t.Fatal(err)
				}
				tester.newLegacyPeer("peer", eth.ETH69, tt.blocks)
				if err := tester.legacySync("peer", tt.td, SnapSync); err != tt.err {
					t.Fatalf("synchronisation error mismatch: have %v, want %v", err, tt.err)
				}
				if have := tester.chain.CurrentBlock().Hash(); have != tt.head {
					t.Fatalf("head block mismatch: have %x, want %x", have, tt.head)
				}
				if !tester.chain.HasBlock(own.blocks[20].Hash(), 20) {
					t.Fatalf("own blocks lost")
				}
			})
		}
	}
}

// Tests that a short chain below the ancestry limit does not rewind a snap sync
// in progress.
func TestLegacyShortChainMidSnapSync(t *testing.T) {
	defer func(old uint64) { fullMaxForkAncestry = old }(fullMaxForkAncestry)
	fullMaxForkAncestry = 100

	for _, scheme := range []string{rawdb.HashScheme, rawdb.PathScheme} {
		t.Run(scheme, func(t *testing.T) {
			tester := newLegacyTesterWithScheme(t, SnapSync, scheme)
			defer tester.terminate()

			// Without a peer serving the state, the blocks are downloaded up to the
			// pivot, which is never committed.
			tester.newLegacyPeer("long", eth.ETH69, legacyChainBase.blocks[1:])
			if err := tester.downloader.snapSyncer.Unregister("long"); err != nil {
				t.Fatal(err)
			}
			errc := make(chan error, 1)
			go func() { errc <- tester.legacySync("long", nil, SnapSync) }()
			for start := time.Now(); tester.chain.CurrentSnapBlock().Number.Uint64() < 500; {
				if time.Since(start) > 15*time.Second {
					t.Fatalf("snap sync stuck at #%d", tester.chain.CurrentSnapBlock().Number)
				}
				time.Sleep(10 * time.Millisecond)
			}
			tester.downloader.Cancel()
			<-errc
			snap := tester.chain.CurrentSnapBlock().Number.Uint64()

			tester.newLegacyPeer("attack", eth.ETH69, legacyChainBase.blocks[1:fsMinFullBlocks/2+1])
			if err := tester.legacySync("attack", big.NewInt(1_000_000_000_000), SnapSync); !errors.Is(err, errInvalidAncestor) {
				t.Fatalf("synchronisation error mismatch: have %v, want %v", err, errInvalidAncestor)
			}
			if have := tester.chain.CurrentSnapBlock().Number.Uint64(); have != snap {
				t.Fatalf("snap block rewound: have #%d, want #%d", have, snap)
			}
		})
	}
}

// Tests that a full sync following a snap sync in the same process does not move
// the pivot the snap sync left behind.
func TestLegacyFullSyncAfterSnapKeepsPivot(t *testing.T) {
	tester := newLegacyTester(t, SnapSync)
	defer tester.terminate()

	short := legacyChainBase.shorten(blockCacheMaxItems - 15)
	tester.newLegacyPeer("short", eth.ETH69, short.blocks[1:])
	if err := tester.legacySync("short", nil, SnapSync); err != nil {
		t.Fatalf("failed to snap sync: %v", err)
	}
	pivot := *rawdb.ReadLastPivotNumber(tester.db)

	tester.newLegacyPeer("long", eth.ETH69, legacyChainBase.blocks[1:])
	if err := tester.legacySync("long", nil, FullSync); err != nil {
		t.Fatalf("failed to full sync: %v", err)
	}
	assertLegacyHead(t, tester, legacyChainBase)
	if have := rawdb.ReadLastPivotNumber(tester.db); have == nil || *have != pivot {
		t.Fatalf("last pivot moved by a full sync: have %v, want %d", have, pivot)
	}
}

// Tests that simple synchronization against a forked chain works correctly. In
// this test common ancestor lookup should *not* be short circuited, and a full
// binary search should be executed.
func TestLegacyForkedSyncFull(t *testing.T) { testLegacyForkedSync(t, eth.ETH69, FullSync) }
func TestLegacyForkedSyncSnap(t *testing.T) { testLegacyForkedSync(t, eth.ETH69, SnapSync) }

func testLegacyForkedSync(t *testing.T, protocol uint, mode SyncMode) {
	tester := newLegacyTester(t, mode)
	defer tester.terminate()

	chainA := legacyChainForkA
	chainB := legacyChainForkB
	tester.newLegacyPeer("fork A", protocol, chainA.blocks[1:])
	tester.newLegacyPeer("fork B", protocol, chainB.blocks[1:])
	// Synchronise with the peer and make sure all blocks were retrieved
	if err := tester.legacySync("fork A", nil, mode); err != nil {
		t.Fatalf("failed to synchronise blocks: %v", err)
	}
	assertOwnChain(t, tester, len(chainA.blocks))

	// Synchronise with the second peer and make sure that fork is pulled too
	if err := tester.legacySync("fork B", nil, mode); err != nil {
		t.Fatalf("failed to synchronise blocks: %v", err)
	}
	assertOwnChain(t, tester, len(chainB.blocks))
}

// Tests that upon detecting an invalid header, the recent ones are rolled back
// for various failure scenarios. Afterwards a full sync is attempted to make
// sure no state was corrupted.
func TestLegacyInvalidHeaderRollbackSnap(t *testing.T) {
	testLegacyInvalidHeaderRollback(t, eth.ETH69, SnapSync)
}

func testLegacyInvalidHeaderRollback(t *testing.T, protocol uint, mode SyncMode) {
	tester := newLegacyTester(t, mode)
	defer tester.terminate()

	// Create a small enough block chain to download
	targetBlocks := 3*fsHeaderSafetyNet + 256 + fsMinFullBlocks
	chain := legacyChainBase.shorten(targetBlocks)

	// Attempt to sync with an attacker that feeds junk during the fast sync phase.
	// This should result in the last fsHeaderSafetyNet headers being rolled back.
	missing := fsHeaderSafetyNet + MaxHeaderFetch + 1

	fastAttacker := tester.newLegacyPeer("fast-attack", protocol, chain.blocks[1:])
	fastAttacker.withholdHeaders[chain.blocks[missing].Hash()] = struct{}{}

	if err := tester.legacySync("fast-attack", nil, mode); err == nil {
		t.Fatalf("succeeded fast attacker synchronisation")
	}
	if head := tester.chain.CurrentHeader().Number.Int64(); int(head) > MaxHeaderFetch {
		t.Errorf("rollback head mismatch: have %v, want at most %v", head, MaxHeaderFetch)
	}
	// Attempt to sync with an attacker that feeds junk during the block import phase.
	// This should result in both the last fsHeaderSafetyNet number of headers being
	// rolled back, and also the pivot point being reverted to a non-block status.
	missing = 3*fsHeaderSafetyNet + MaxHeaderFetch + 1

	blockAttacker := tester.newLegacyPeer("block-attack", protocol, chain.blocks[1:])
	fastAttacker.withholdHeaders[chain.blocks[missing].Hash()] = struct{}{} // Make sure the fast-attacker doesn't fill in
	blockAttacker.withholdHeaders[chain.blocks[missing].Hash()] = struct{}{}

	if err := tester.legacySync("block-attack", nil, mode); err == nil {
		t.Fatalf("succeeded block attacker synchronisation")
	}
	if head := tester.chain.CurrentHeader().Number.Int64(); int(head) > 2*fsHeaderSafetyNet+MaxHeaderFetch {
		t.Errorf("rollback head mismatch: have %v, want at most %v", head, 2*fsHeaderSafetyNet+MaxHeaderFetch)
	}
	if mode == SnapSync {
		if head := tester.chain.CurrentBlock().Number.Uint64(); head != 0 {
			t.Errorf("fast sync pivot block #%d not rolled back", head)
		}
	}
	// Attempt to sync with an attacker that withholds promised blocks after the
	// fast sync pivot point. This could be a trial to leave the node with a bad
	// but already imported pivot block.
	withholdAttacker := tester.newLegacyPeer("withhold-attack", protocol, chain.blocks[1:])

	withholdAttacker.syncInitHook = func() {
		for i := missing; i < len(chain.blocks); i++ {
			withholdAttacker.withholdHeaders[chain.blocks[i].Hash()] = struct{}{}
		}
	}
	if err := tester.legacySync("withhold-attack", nil, mode); err == nil {
		t.Fatalf("succeeded withholding attacker synchronisation")
	}
	if head := tester.chain.CurrentHeader().Number.Int64(); int(head) > 2*fsHeaderSafetyNet+MaxHeaderFetch {
		t.Errorf("rollback head mismatch: have %v, want at most %v", head, 2*fsHeaderSafetyNet+MaxHeaderFetch)
	}
	if mode == SnapSync {
		if head := tester.chain.CurrentBlock().Number.Uint64(); head != 0 {
			t.Errorf("fast sync pivot block #%d not rolled back", head)
		}
	}
	// Synchronise with the valid peer and make sure sync succeeds. Since the last rollback
	// should also disable fast syncing for this process, verify that we did a fresh full
	// sync. Note, we can't assert anything about the receipts since we won't purge the
	// database of them, hence we can't use assertOwnChain.
	tester.newLegacyPeer("valid", protocol, chain.blocks[1:])
	if err := tester.legacySync("valid", nil, mode); err != nil {
		t.Fatalf("failed to synchronise blocks: %v", err)
	}
	assertOwnChain(t, tester, len(chain.blocks))
}

// Tests that a peer advertising a high TD doesn't get to stall the downloader
// afterwards by not sending any useful hashes.
func TestLegacyHighTDStarvationAttackFull(t *testing.T) {
	testLegacyHighTDStarvationAttack(t, eth.ETH69, FullSync)
}
func TestLegacyHighTDStarvationAttackSnap(t *testing.T) {
	testLegacyHighTDStarvationAttack(t, eth.ETH69, SnapSync)
}

func testLegacyHighTDStarvationAttack(t *testing.T, protocol uint, mode SyncMode) {
	tester := newLegacyTester(t, mode)
	defer tester.terminate()

	chain := legacyChainBase.shorten(1)
	tester.newLegacyPeer("attack", protocol, chain.blocks[1:])
	if err := tester.legacySync("attack", big.NewInt(1000000), mode); err != errStallingPeer {
		t.Fatalf("synchronisation error mismatch: have %v, want %v", err, errStallingPeer)
	}
	if peer := tester.downloader.peers.Peer("attack"); peer != nil {
		t.Fatalf("stalling peer not dropped")
	}
}

// Tests that the PoW snap sync moves its pivot once the downloaded blocks went
// two sets past it (minus the headers delayed against mini reorgs), and leaves
// it alone otherwise.
func TestLegacyMovePivot(t *testing.T) {
	tester := newLegacyTester(t, SnapSync)
	defer tester.terminate()

	var (
		d       = tester.downloader
		blocks  = testChainBase.blocks
		pivot   = blocks[100].Header()
		trigger = 100 + 2*fsMinFullBlocks - reorgProtHeaderDelay
	)
	results := func(from, to int) []*fetchResult {
		var res []*fetchResult
		for i := from; i <= to; i++ {
			res = append(res, &fetchResult{Header: blocks[i].Header()})
		}
		return res
	}
	tests := []struct {
		name      string
		pow       bool // whether the PoW sync set its pivot
		committed bool
		results   []*fetchResult
		moved     int // number of the new pivot, 0 if it must not move
	}{
		{"no pow pivot", false, false, results(100, trigger), 0},
		{"committed", true, true, results(100, trigger), 0},
		{"no results", true, false, nil, 0},
		{"below threshold", true, false, results(100, trigger-1), 0},
		{"at threshold", true, false, results(100, trigger), trigger - fsMinFullBlocks + reorgProtHeaderDelay},
		{"above threshold", true, false, results(150, trigger+10), trigger + 10 - fsMinFullBlocks + reorgProtHeaderDelay},
	}
	for _, tt := range tests {
		d.pivotHeader = pivot
		d.powPivot.Store(nil)
		if tt.pow {
			d.powPivot.Store(pivot)
		}
		d.committed.Store(tt.committed)
		rawdb.WriteLastPivotNumber(tester.db, pivot.Number.Uint64())

		d.movePivotPoW(tt.results)

		want := pivot
		if tt.moved != 0 {
			want = blocks[tt.moved].Header()
		}
		if have := d.pivotHeader; have.Hash() != want.Hash() {
			t.Errorf("%s: pivot header mismatch: have #%d, want #%d", tt.name, have.Number, want.Number)
		}
		switch have := d.powPivot.Load(); {
		case !tt.pow && have != nil:
			t.Errorf("%s: pow pivot set to #%d", tt.name, have.Number)
		case tt.pow && (have == nil || have.Hash() != want.Hash()):
			t.Errorf("%s: pow pivot mismatch: have %v, want #%d", tt.name, have, want.Number)
		}
		if have := rawdb.ReadLastPivotNumber(tester.db); have == nil || *have != want.Number.Uint64() {
			t.Errorf("%s: last pivot mismatch: have %v, want %d", tt.name, have, want.Number)
		}
	}
}

// Tests that a sync origin that stops answering header requests is dropped,
// and that the sync fails in bounded time instead of hanging on it.
func TestLegacyHeaderStallDrop(t *testing.T) {
	tests := []struct {
		name  string
		stall func(origin uint64, amount, skip int) bool
	}{
		// Silent during the binary search for the common ancestor
		{"ancestor", func(origin uint64, amount, skip int) bool { return amount == 1 }},
		// Silent on the skeleton the header fetcher requests from it directly
		{"skeleton", func(origin uint64, amount, skip int) bool {
			return amount == MaxSkeletonSize && skip == MaxHeaderFetch-1
		}},
		// Silent on the batches filling the skeleton in, which are requested
		// through the concurrent fetcher
		{"fill", func(origin uint64, amount, skip int) bool {
			return amount == MaxHeaderFetch && skip == 0
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tester := newLegacyTester(t, FullSync)
			tester.downloader.peers.rates.OverrideTTLLimit = time.Second

			chain := legacyChainBase.shorten(blockCacheMaxItems - 15)
			tester.newLegacyPeer("stall", eth.ETH69, chain.blocks[1:]).stallHeaders = tt.stall

			errc := make(chan error, 1)
			go func() { errc <- tester.legacySync("stall", nil, FullSync) }()

			select {
			case err := <-errc:
				defer tester.terminate()
				if err == nil {
					t.Fatalf("succeeded stalling synchronisation")
				}
				t.Logf("sync failed: %v", err)
			case <-time.After(30 * time.Second):
				// Don't terminate, it would block on the hung sync too
				buf := make([]byte, 1<<20)
				t.Fatalf("sync hung on a stalling peer\n%s", buf[:runtime.Stack(buf, true)])
			}
			if peer := tester.downloader.peers.Peer("stall"); peer != nil {
				t.Fatalf("stalling peer not dropped")
			}
		})
	}
}
