// Copyright 2021 The go-ethereum Authors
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

package ethtest

import (
	crand "crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/eth"
	"github.com/ethereum/go-ethereum/eth/catalyst"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	ethproto "github.com/ethereum/go-ethereum/eth/protocols/eth"
	"github.com/ethereum/go-ethereum/internal/utesting"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params"
)

func makeJWTSecret(t *testing.T) (string, [32]byte, error) {
	var secret [32]byte
	if _, err := crand.Read(secret[:]); err != nil {
		return "", secret, fmt.Errorf("failed to create jwt secret: %v", err)
	}
	jwtPath := filepath.Join(t.TempDir(), "jwt_secret")
	if err := os.WriteFile(jwtPath, []byte(hexutil.Encode(secret[:])), 0600); err != nil {
		return "", secret, fmt.Errorf("failed to prepare jwt secret file: %v", err)
	}
	return jwtPath, secret, nil
}

// powInapplicable lists the eth tests that cannot run against the PoW node
// under test, which speaks eth/68 on a chain without EIP-1559 or blobs.
var powInapplicable = map[string]string{
	"BlockRangeUpdateExpired":         "BlockRangeUpdate is an eth/69 message",
	"BlockRangeUpdateFuture":          "BlockRangeUpdate is an eth/69 message",
	"BlockRangeUpdateInvalid":         "BlockRangeUpdate is an eth/69 message",
	"GetBlockAccessLists":             "GetBlockAccessLists is an eth/71 message",
	"LargeTxRequest":                  "sends dynamic fee transactions",
	"Transaction":                     "sends dynamic fee transactions",
	"InvalidTxs":                      "sends dynamic fee transactions",
	"NewPooledTxs":                    "sends dynamic fee transactions",
	"BlobViolations":                  "sends blob transactions",
	"TestBlobTxWithoutSidecar":        "sends blob transactions",
	"TestBlobTxWithMismatchedSidecar": "sends blob transactions",
}

func TestEthSuite(t *testing.T) {
	testEthSuite(t, ethproto.ETH68)
}

func testEthSuite(t *testing.T, ethVersion uint) {
	jwtPath, secret, err := makeJWTSecret(t)
	if err != nil {
		t.Fatalf("could not make jwt secret: %v", err)
	}
	geth, err := runGeth("./testdata", jwtPath, ethVersion)
	if err != nil {
		t.Fatalf("could not run geth: %v", err)
	}
	defer geth.Close()

	suite, err := NewSuite(geth.Server().Self(), "./testdata", geth.HTTPAuthEndpoint(), common.Bytes2Hex(secret[:]))
	if err != nil {
		t.Fatalf("could not create new test suite: %v", err)
	}
	conn, err := suite.dialAndPeer(nil)
	if err != nil {
		t.Fatalf("could not peer with test node: %v", err)
	}
	conn.Close()
	if conn.negotiatedProtoVersion != ethVersion {
		t.Fatalf("negotiated eth/%d, want eth/%d", conn.negotiatedProtoVersion, ethVersion)
	}
	suite.requireAvailableBALs = true
	for _, test := range suite.EthTests() {
		t.Run(test.Name, func(t *testing.T) {
			if reason, ok := powInapplicable[test.Name]; ok {
				t.Skipf("%s: not applicable to a PoW node: %s", test.Name, reason)
			}
			if test.Slow && testing.Short() {
				t.Skipf("%s: skipping in -short mode", test.Name)
			}
			result := utesting.RunTests([]utesting.Test{{Name: test.Name, Fn: test.Fn}}, os.Stdout)
			if result[0].Failed {
				t.Fatal()
			}
		})
	}
}

func TestSnapSuite(t *testing.T) {
	testSnapSuite(t, ethproto.ETH68, false)
}

// testSnapSuite runs the snap tests against a peer that negotiates ethVersion.
// Snap message codes are offset by the peer's eth message count, which is
// smaller before eth/72.
func testSnapSuite(t *testing.T, ethVersion uint, snap2 bool) {
	jwtPath, secret, err := makeJWTSecret(t)
	if err != nil {
		t.Fatalf("could not make jwt secret: %v", err)
	}
	geth, err := runGeth("./testdata", jwtPath, ethVersion)
	if err != nil {
		t.Fatalf("could not run geth: %v", err)
	}
	defer geth.Close()

	suite, err := NewSuite(geth.Server().Self(), "./testdata", geth.HTTPAuthEndpoint(), common.Bytes2Hex(secret[:]))
	if err != nil {
		t.Fatalf("could not create new test suite: %v", err)
	}
	conn, err := suite.dialAndPeer(nil)
	if err != nil {
		t.Fatalf("could not peer with test node: %v", err)
	}
	conn.Close()
	if conn.negotiatedProtoVersion != ethVersion {
		t.Fatalf("negotiated eth/%d, want eth/%d", conn.negotiatedProtoVersion, ethVersion)
	}
	suite.requireAvailableBALs = snap2
	tests := suite.SnapTests()
	if snap2 {
		tests = suite.Snap2Tests()
	}
	for _, test := range tests {
		t.Run(test.Name, func(t *testing.T) {
			result := utesting.RunTests([]utesting.Test{{Name: test.Name, Fn: test.Fn}}, os.Stdout)
			if result[0].Failed {
				t.Fatal()
			}
		})
	}
}

// runGeth creates and starts a geth node
func runGeth(dir string, jwtPath string, ethVersion uint) (*node.Node, error) {
	stack, err := node.New(&node.Config{
		AuthAddr: "127.0.0.1",
		AuthPort: 0,
		P2P: p2p.Config{
			ListenAddr:  "127.0.0.1:0",
			NoDiscovery: true,
			MaxPeers:    10, // in case a test requires multiple connections, can be changed in the future
			NoDial:      true,
		},
		JWTSecret: jwtPath,
	})
	if err != nil {
		return nil, err
	}

	err = setupGeth(stack, dir)
	if err != nil {
		stack.Close()
		return nil, err
	}
	stack.Server().Protocols = slices.DeleteFunc(stack.Server().Protocols, func(protocol p2p.Protocol) bool {
		return protocol.Name == "eth" && protocol.Version > ethVersion
	})
	if err = stack.Start(); err != nil {
		stack.Close()
		return nil, err
	}
	return stack, nil
}

func setupGeth(stack *node.Node, dir string) error {
	chain, err := NewChain(dir)
	if err != nil {
		return err
	}
	// Configure as PoW with ModeFake (cf. core-geth setupGeth):
	// - Ethash config present so engine uses PoW path (ETH/68 with TD)
	// - ModeFake skips seal verification (testdata blocks have zero mixhash)
	chain.genesis.Config.Ethash = new(params.EthashConfig)

	snapV2 := true
	backend, err := eth.New(stack, &ethconfig.Config{
		Genesis:        &chain.genesis,
		Ethash:         ethash.Config{PowMode: ethash.ModeFake},
		NetworkId:      chain.genesis.Config.ChainID.Uint64(), // 19763
		DatabaseCache:  10,
		TrieCleanCache: 10,
		TrieDirtyCache: 16,
		TrieTimeout:    60 * time.Minute,
		SnapshotCache:  10,
		SnapV2:         &snapV2, // use snap/2 so the snap/2 suite can negotiate it
	})
	if err != nil {
		return err
	}
	if err := catalyst.Register(stack, backend); err != nil {
		return fmt.Errorf("failed to register catalyst service: %v", err)
	}
	_, err = backend.BlockChain().InsertChain(chain.blocks[1:])
	return err
}
