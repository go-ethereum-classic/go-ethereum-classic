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
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"math/big"
	"slices"

	"github.com/ethereum/go-ethereum/params"
)

// etcGenesisMarkerKeys are the config keys that identify the Ethereum Classic
// genesis format. spiralBlock and waspBlock are left out: they are also keys of
// getc's own chain config, and a file in the format that sets them always sets
// an earlier fork key of this list.
var etcGenesisMarkerKeys = []string{
	"gasRepriceBlock", "dieHardBlock", "gothamBlock", "defuseDifficultyBombBlock",
	"atlantisBlock", "aghartaBlock", "phoenixBlock", "thanosBlock", "magnetoBlock",
	"mystiqueBlock",
}

// etcGenesisFields are the top-level fields of the format; others are ignored.
// mixHash is the field name of the go-ethereum genesis decoder.
var etcGenesisFields = []string{
	"nonce", "timestamp", "extraData", "gasLimit", "difficulty", "mixhash", "mixHash", "coinbase", "alloc",
}

// etcGenesisConfigKeys are the config keys of the format that getc reads;
// others are ignored.
var etcGenesisConfigKeys = append([]string{"chainId", "networkId", "ecip1017EraRounds", "homesteadBlock", "spiralBlock", "waspBlock"}, etcGenesisMarkerKeys...)

// etcGenesisConfig holds the config keys of the format.
type etcGenesisConfig struct {
	ChainID                   *big.Int `json:"chainId"`
	NetworkID                 uint64   `json:"networkId"`
	ECIP1017EraRounds         *big.Int `json:"ecip1017EraRounds"`
	HomesteadBlock            *big.Int `json:"homesteadBlock"`
	GasRepriceBlock           *big.Int `json:"gasRepriceBlock"`
	DieHardBlock              *big.Int `json:"dieHardBlock"`
	GothamBlock               *big.Int `json:"gothamBlock"`
	DefuseDifficultyBombBlock *big.Int `json:"defuseDifficultyBombBlock"`
	AtlantisBlock             *big.Int `json:"atlantisBlock"`
	AghartaBlock              *big.Int `json:"aghartaBlock"`
	PhoenixBlock              *big.Int `json:"phoenixBlock"`
	ThanosBlock               *big.Int `json:"thanosBlock"`
	MagnetoBlock              *big.Int `json:"magnetoBlock"`
	MystiqueBlock             *big.Int `json:"mystiqueBlock"`
	SpiralBlock               *big.Int `json:"spiralBlock"`
	WaspBlock                 *big.Int `json:"waspBlock"`
}

// DecodeGenesis decodes a genesis file into genesis. A file in the Ethereum
// Classic genesis format (https://github.com/etc-clients#ethereum-classic-genesis-file-format)
// is read as the format defines it; any other file is decoded as before.
func DecodeGenesis(r io.Reader, genesis *Genesis) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	var (
		top, keys map[string]json.RawMessage
		config    *etcGenesisConfig
	)
	if json.NewDecoder(bytes.NewReader(data)).Decode(&top) == nil && json.Unmarshal(top["config"], &keys) == nil &&
		slices.ContainsFunc(etcGenesisMarkerKeys, func(key string) bool { raw, ok := keys[key]; return ok && string(raw) != "null" }) {
		if err := json.Unmarshal(onlyKeys(keys, etcGenesisConfigKeys), &config); err != nil {
			return err
		}
		data = onlyKeys(top, etcGenesisFields)
	}
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(genesis); err != nil {
		return err
	}
	if config != nil {
		genesis.Config = config.chainConfig()
	}
	return nil
}

// onlyKeys encodes m with the given keys only: the JSON decoder would also match
// other keys that differ in case.
func onlyKeys(m map[string]json.RawMessage, keys []string) []byte {
	maps.DeleteFunc(m, func(key string, _ json.RawMessage) bool { return !slices.Contains(keys, key) })
	data, _ := json.Marshal(m) // raw messages that were decoded marshal without error
	return data
}

// chainConfig translates the fork keys to the chain config, as the Classic and
// Mordor presets set it. MESS is not set.
func (c *etcGenesisConfig) chainConfig() *params.ChainConfig {
	config := &params.ChainConfig{
		ChainID:             c.ChainID,
		NetworkID:           c.NetworkID,
		HomesteadBlock:      c.HomesteadBlock,
		EIP150Block:         c.GasRepriceBlock,
		EIP155Block:         c.DieHardBlock,
		EIP158Block:         c.AtlantisBlock,
		ByzantiumBlock:      c.AtlantisBlock,
		ConstantinopleBlock: c.AghartaBlock,
		PetersburgBlock:     c.AghartaBlock,
		IstanbulBlock:       c.PhoenixBlock,
		BerlinBlock:         c.MagnetoBlock,
		LondonBlock:         c.MystiqueBlock,
		ECIP1017Block:       c.GothamBlock,
		ECIP1041Block:       c.DefuseDifficultyBombBlock,
		ECIP1099Block:       c.ThanosBlock,
		SpiralBlock:         c.SpiralBlock,
		WaspBlock:           c.WaspBlock,
		Ethash:              new(params.EthashConfig),
	}
	if c.GothamBlock != nil {
		config.ECIP1017EraRounds = c.ECIP1017EraRounds
		if config.ECIP1017EraRounds == nil {
			config.ECIP1017EraRounds = big.NewInt(5_000_000)
		}
		// ECIP-1010 pauses the bomb from dieHardBlock to gothamBlock.
		if c.DieHardBlock != nil && c.GothamBlock.Cmp(c.DieHardBlock) > 0 {
			config.ECIP1010Transition = c.DieHardBlock
			config.ECIP1010Length = new(big.Int).Sub(c.GothamBlock, c.DieHardBlock)
		}
	}
	return config
}
