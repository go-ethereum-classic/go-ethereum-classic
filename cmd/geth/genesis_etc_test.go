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

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// etcMordorGenesisFile is Mordor in the Ethereum Classic genesis format,
// https://github.com/etc-clients#ethereum-classic-genesis-file-format. Mordor
// has no prealloc.
const etcMordorGenesisFile = `{
	"config": {
		"chainId": 63, "networkId": 7, "homesteadBlock": 0, "gasRepriceBlock": 0,
		"dieHardBlock": 0, "gothamBlock": 0, "defuseDifficultyBombBlock": 0,
		"atlantisBlock": 0, "aghartaBlock": 301243, "phoenixBlock": 999983,
		"thanosBlock": 2520000, "magnetoBlock": 3985893, "mystiqueBlock": 5520000,
		"spiralBlock": 9957000, "ecip1017EraRounds": 2000000
	},
	"nonce": "0x0",
	"timestamp": "0x5d9676db",
	"extraData": "0x70686f656e697820636869636b656e206162737572642062616e616e61",
	"gasLimit": "0x2fefd8",
	"difficulty": "0x20000",
	"mixhash": "0x0000000000000000000000000000000000000000000000000000000000000000",
	"coinbase": "0x0000000000000000000000000000000000000000",
	"alloc": {}
}`

// TestETCGenesisFormatInit initialises an empty datadir with the Mordor file in
// the Ethereum Classic genesis format and checks the genesis hash and the
// network ID the node then runs with.
func TestETCGenesisFormatInit(t *testing.T) {
	t.Parallel()
	datadir := t.TempDir()
	file := filepath.Join(t.TempDir(), "mordor.json")
	if err := os.WriteFile(file, []byte(etcMordorGenesisFile), 0o644); err != nil {
		t.Fatal(err)
	}
	runGeth(t, "--datadir", datadir, "init", file).WaitExit()

	geth := runGeth(t, "--syncmode=full", "--cache", "16",
		"--datadir", datadir, "--maxpeers", "0", "--port", "0", "--authrpc.port", "0",
		"--nodiscover", "--nat", "none", "--ipcdisable",
		"--exec", "eth.getBlock(0).hash + ' ' + net.version", "console")
	geth.ExpectRegexp(`0xa68ebde7932eccb177d38d55dcc6461a019dd795a681e59b5a3e4f3a7259a3f1 7"`)
	geth.ExpectExit()
}
