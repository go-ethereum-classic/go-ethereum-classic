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

package utils

import (
	"flag"
	"testing"

	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/urfave/cli/v2"
)

// Tests the gas limit miners target by default: 8M on Classic and Mordor, 30M
// elsewhere, unless --miner.gaslimit is set.
func TestMinerGasLimitDefaults(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want uint64
	}{
		{nil, 30_000_000},
		{[]string{"--classic"}, 8_000_000},
		{[]string{"--mordor"}, 8_000_000},
		{[]string{"--sepolia"}, 30_000_000},
		{[]string{"--classic", "--miner.gaslimit=12000000"}, 12_000_000},
		{[]string{"--miner.gaslimit=12000000"}, 12_000_000},
	} {
		set := flag.NewFlagSet("test", flag.ContinueOnError)
		for _, f := range []cli.Flag{ClassicFlag, MordorFlag, SepoliaFlag, MinerGasLimitFlag} {
			if err := f.Apply(set); err != nil {
				t.Fatal(err)
			}
		}
		if err := set.Parse(tt.args); err != nil {
			t.Fatal(err)
		}
		ctx, cfg := cli.NewContext(nil, set, nil), ethconfig.Defaults.Miner
		setMiner(ctx, &cfg)
		setMinerETC(ctx, &cfg)
		if cfg.GasCeil != tt.want {
			t.Errorf("%v: gas ceiling mismatch: have %d, want %d", tt.args, cfg.GasCeil, tt.want)
		}
	}
}
