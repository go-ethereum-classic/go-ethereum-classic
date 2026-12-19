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

package vm

import "github.com/ethereum/go-ethereum/params"

var (
	mystiqueInstructionSet JumpTable
	spiralInstructionSet   JumpTable
	waspInstructionSet     JumpTable
)

func init() {
	mystiqueInstructionSet = newMystiqueInstructionSet()
	spiralInstructionSet = newSpiralInstructionSet()
	waspInstructionSet = newWaspInstructionSet()
}

// newMystiqueInstructionSet returns the ETC Mystique (ECIP-1104) instruction set.
// Mystique = Berlin + EIP-3529 (gas refund reduction).
// Unlike ETH London, Mystique does NOT include EIP-3198 (BASEFEE opcode)
// or EIP-1559 (fee market).
func newMystiqueInstructionSet() JumpTable {
	instructionSet := newBerlinInstructionSet()
	enable3529(&instructionSet) // EIP-3529: Reduction in refunds
	return validate(instructionSet)
}

// newSpiralInstructionSet returns the ETC Spiral instruction set.
// Spiral = Mystique + EIP-3855 (PUSH0) + EIP-3860 (initcode size limit).
func newSpiralInstructionSet() JumpTable {
	instructionSet := newMystiqueInstructionSet()
	enable3855(&instructionSet) // PUSH0
	enable3860(&instructionSet) // initcode limit
	return validate(instructionSet)
}

// newWaspInstructionSet returns the ETC Wasp (ECIP-1132) instruction set.
// Wasp = Spiral + EIP-1153 (transient storage) + EIP-5656 (MCOPY) + EIP-6780
// (SELFDESTRUCT only in the same transaction) + EIP-7702 (set code for an EOA).
// It does not include EIP-3198 (BASEFEE) or the blob opcodes.
func newWaspInstructionSet() JumpTable {
	instructionSet := newSpiralInstructionSet()
	enable1153(&instructionSet) // EIP-1153 "Transient Storage"
	enable5656(&instructionSet) // EIP-5656 (MCOPY opcode)
	enable6780(&instructionSet) // EIP-6780 SELFDESTRUCT only in same transaction
	enable7702(&instructionSet) // EIP-7702 Setcode transaction type
	return validate(instructionSet)
}

// isETCInstructionSet reports whether the rules select an instruction set that
// only exists on ETC. The generated interpreter resolves its fork gates from
// the upstream fork lanes (PUSH0 on Shanghai, which Spiral never activates), so
// these sets have to run the table loop.
func isETCInstructionSet(rules *params.Rules) bool {
	return rules.IsMystique || rules.IsSpiral || rules.IsWasp
}
