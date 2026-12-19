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

package types

import (
	"math/big"

	"github.com/ethereum/go-ethereum/params/forks"
)

// NewWaspSigner returns a signer that accepts the transaction types of the ETC
// Wasp fork (ECIP-1132): legacy, EIP-2930, EIP-1559 and EIP-7702, without the
// blob transactions of EIP-4844.
func NewWaspSigner(chainId *big.Int) Signer {
	s := newModernSigner(chainId, forks.London).(*modernSigner)
	s.txtypes.set(SetCodeTxType)
	return s
}
