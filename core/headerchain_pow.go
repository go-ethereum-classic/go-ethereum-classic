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

package core

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb"
)

// sealSelectiveVerifier is implemented by engines whose batch verification can
// skip the PoW seal of some headers, which consensus.Engine's VerifyHeaders
// cannot. consensus/etc.ETCEngine does.
type sealSelectiveVerifier interface {
	VerifyHeadersWithSeals(chain consensus.ChainHeaderReader, headers []*types.Header, seals []bool) (chan<- struct{}, <-chan error)
}

// verifyHeaders starts the parallel verification of chain, checking the seal of
// the headers flagged in seals if the engine supports it and of all of them
// otherwise.
func (hc *HeaderChain) verifyHeaders(chain []*types.Header, seals []bool) (chan<- struct{}, <-chan error) {
	if engine, ok := hc.engine.(sealSelectiveVerifier); ok {
		return engine.VerifyHeadersWithSeals(hc, chain, seals)
	}
	return hc.engine.VerifyHeaders(hc, chain)
}

// GetTd retrieves a block's total difficulty in the canonical chain from the
// database by hash and number, caching it if found.
func (hc *HeaderChain) GetTd(hash common.Hash, number uint64) *big.Int {
	// Short circuit if the td's already in the cache, retrieve otherwise
	if cached, ok := hc.tdCache.Get(hash); ok {
		return cached
	}
	td := rawdb.ReadTd(hc.chainDb, hash, number)
	if td == nil {
		return nil
	}
	// Cache the found body for next time and return
	hc.tdCache.Add(hash, td)
	return td
}

// deleteTd removes TD from the database.
func (hc *HeaderChain) deleteTd(batch ethdb.KeyValueWriter, hash common.Hash, num uint64) {
	rawdb.DeleteTd(batch, hash, num)
}
