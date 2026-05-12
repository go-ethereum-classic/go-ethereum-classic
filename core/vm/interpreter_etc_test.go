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

package vm

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
)

// etcDiffForks are the instruction sets that only exist on ETC. The generated
// dispatch resolves its fork gates from the upstream fork lanes, where PUSH0
// arrives with Shanghai and BASEFEE with London; on ETC PUSH0 arrives with
// Spiral, which never activates Shanghai, and London (Mystique) never brings
// BASEFEE.
var etcDiffForks = func() []struct {
	name string
	cfg  *params.ChainConfig
} {
	// Every fork up to Mystique at genesis, as the diff block context sits at
	// block 8.
	zero := big.NewInt(0)
	mystique := *params.ClassicChainConfig
	mystique.HomesteadBlock = zero
	mystique.EIP150Block = zero
	mystique.EIP155Block = zero
	mystique.EIP158Block = zero
	mystique.ByzantiumBlock = zero
	mystique.ConstantinopleBlock = zero
	mystique.PetersburgBlock = zero
	mystique.IstanbulBlock = zero
	mystique.BerlinBlock = zero
	mystique.LondonBlock = zero
	mystique.SpiralBlock = nil

	spiral := mystique
	spiral.SpiralBlock = zero

	return []struct {
		name string
		cfg  *params.ChainConfig
	}{
		{"mystique", &mystique},
		{"spiral", &spiral},
	}
}()

// etcDiffPrograms exercise the opcodes whose availability on ETC differs from
// the upstream fork lanes.
var etcDiffPrograms = []struct {
	name string
	code []byte
}{
	{"push0", asm(PUSH0, STOP)},
	{"push0-return", asm(PUSH0, PUSH0, MSTORE, PUSH1, 0x20, PUSH0, RETURN)},
	{"basefee", asm(BASEFEE, STOP)},
}

// TestETCInstructionSetRules pins the rules the ETC diff lanes are meant to
// produce, so the tests below cannot pass by running an upstream lane.
func TestETCInstructionSetRules(t *testing.T) {
	for _, fk := range etcDiffForks {
		rules := fk.cfg.Rules(big.NewInt(8), false, 1234)
		if !rules.IsMystique || rules.IsShanghai || rules.IsMerge {
			t.Errorf("%s: want Mystique without Merge and Shanghai, got Mystique=%v Merge=%v Shanghai=%v",
				fk.name, rules.IsMystique, rules.IsMerge, rules.IsShanghai)
		}
		if want := fk.name == "spiral"; rules.IsSpiral != want {
			t.Errorf("%s: IsSpiral = %v, want %v", fk.name, rules.IsSpiral, want)
		}
	}
}

// TestInterpreterDiffETC runs the diff programs under the ETC instruction sets
// through the interpreter Run selects and through the table loop, and checks
// they agree on every observable axis.
func TestInterpreterDiffETC(t *testing.T) {
	type program struct {
		name string
		code []byte
		gas  uint64
	}
	var programs []program
	for _, prog := range diffPrograms {
		programs = append(programs, program{prog.name, prog.code, prog.gas})
	}
	for _, prog := range etcDiffPrograms {
		programs = append(programs, program{prog.name, prog.code, 100000})
	}
	input := common.FromHex("0xdeadbeef00000000000000000000000000000000000000000000000000000042")

	for _, fk := range etcDiffForks {
		for _, prog := range programs {
			t.Run(fk.name+"/"+prog.name, func(t *testing.T) {
				table := runOne(t, fk.cfg, false, true, prog.code, input, prog.gas)
				run := runOne(t, fk.cfg, false, false, prog.code, input, prog.gas)
				if where, ok := run.equal(table); !ok {
					t.Fatalf("divergence in %s:\n  table: ret=%x %s err=%q refund=%d root=%x logs=%d\n  run:   ret=%x %s err=%q refund=%d root=%x logs=%d",
						where,
						table.ret, gasSummary(table.gas), table.errStr, table.refund, table.root, len(table.logs),
						run.ret, gasSummary(run.gas), run.errStr, run.refund, run.root, len(run.logs))
				}
			})
		}
	}
}

// TestETCOpcodeAvailability checks, through the interpreter Run selects, that
// PUSH0 executes from Spiral on and not before, and that BASEFEE stays invalid
// on both ETC instruction sets.
func TestETCOpcodeAvailability(t *testing.T) {
	tests := []struct {
		fork  string
		code  []byte
		valid bool
	}{
		{"mystique", asm(PUSH0, STOP), false},
		{"spiral", asm(PUSH0, STOP), true},
		{"mystique", asm(BASEFEE, STOP), false},
		{"spiral", asm(BASEFEE, STOP), false},
	}
	for _, tt := range tests {
		var cfg *params.ChainConfig
		for _, fk := range etcDiffForks {
			if fk.name == tt.fork {
				cfg = fk.cfg
			}
		}
		res := runOne(t, cfg, false, false, tt.code, nil, 100000)
		if valid := res.errStr == ""; valid != tt.valid {
			t.Errorf("%s: code %x: valid = %v (err %q), want %v", tt.fork, tt.code, valid, res.errStr, tt.valid)
		}
	}
}
