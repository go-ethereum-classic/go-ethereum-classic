## Go Ethereum Classic

Golang execution layer implementation supporting Ethereum and Ethereum Classic networks.

> **Fork Notice:** This is a fork of [ethereum/go-ethereum](https://github.com/ethereum/go-ethereum)
> with native support for Ethereum Classic (ETC) mainnet and Mordor testnet.
> Fork documentation — what changed relative to upstream and why — is available at
> [go-ethereum-classic.github.io/go-ethereum-classic](https://go-ethereum-classic.github.io/go-ethereum-classic/).

[![CI](https://github.com/go-ethereum-classic/go-ethereum-classic/actions/workflows/ci.yml/badge.svg)](https://github.com/go-ethereum-classic/go-ethereum-classic/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/go-ethereum-classic/go-ethereum-classic)](https://github.com/go-ethereum-classic/go-ethereum-classic/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/go-ethereum-classic/go-ethereum-classic)](https://goreportcard.com/report/github.com/go-ethereum-classic/go-ethereum-classic)

## Supported Networks

| Network | Chain ID | Flag | Status |
|---------|----------|------|--------|
| Ethereum Mainnet | 1 | `--mainnet` | PoS (post-merge) |
| **Ethereum Classic** | 61 | `--classic` | PoW |
| **Mordor Testnet** | 63 | `--mordor` | PoW (ETC testnet) |
| Sepolia | 11155111 | `--sepolia` | PoS testnet |
| Holesky | 17000 | `--holesky` | PoS testnet |

## Building the source

For prerequisites and detailed build instructions please read the [Installation Instructions](https://geth.ethereum.org/docs/getting-started/installing-geth).

Building `geth` requires both a Go (version 1.25 or later) and a C compiler. You can install
them using your favourite package manager. Once the dependencies are installed, run

```shell
make geth
```

or, to build the full suite of utilities:

```shell
make all
```

## Executables

The go-ethereum project comes with several wrappers/executables found in the `cmd`
directory.

|  Command   | Description                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| :--------: | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **`geth`** | Our main Ethereum CLI client. It is the entry point into the Ethereum network (main-, test- or private net), capable of running as a full node (default) or archive node (retaining all historical state). It can be used by other processes as a gateway into the Ethereum network via JSON RPC endpoints exposed on top of HTTP, WebSocket and/or IPC transports. `geth --help` and the [CLI page](https://geth.ethereum.org/docs/fundamentals/command-line-options) for command line options. |
|  `devp2p`  | Utilities to interact with nodes on the networking layer, without running a full blockchain.                                                                                                                                                                                                                                                                                                                                                                                                                                       |
|  `abigen`  | Source code generator to convert Ethereum contract definitions into easy-to-use, compile-time type-safe Go packages. It operates on plain [Ethereum contract ABIs](https://docs.soliditylang.org/en/develop/abi-spec.html) with expanded functionality if the contract bytecode is also available. It accepts contract ABIs via `--abi` (optionally with bytecode) or compiler `--combined-json` output. Please see our [Native DApps](https://geth.ethereum.org/docs/developers/dapp-developer/native-bindings) page for details.                                  |
|   `evm`    | Developer utility version of the EVM (Ethereum Virtual Machine) that is capable of running bytecode snippets within a configurable environment and execution mode. Its purpose is to allow isolated, fine-grained debugging of EVM opcodes (e.g. `evm run --trace 60ff60ff`).                                                                                                                                                                                                                                               |
| `rlpdump`  | Developer utility tool to convert binary RLP ([Recursive Length Prefix](https://ethereum.org/en/developers/docs/data-structures-and-encoding/rlp)) dumps (data encoding used by the Ethereum protocol both network as well as consensus wise) to user-friendlier hierarchical representation (e.g. `rlpdump --hex CE0183FFFFFFC4C304050583616263`).                                                                                                                                                                                |

## Ethereum Classic Features

This fork implements the following ETC-specific ECIPs:

| ECIP | Name | Description |
|------|------|-------------|
| ECIP-1017 | Monetary Policy | 5M block eras with 20% emission reduction |
| ECIP-1041 | Difficulty Bomb Disposal | Removes difficulty bomb permanently |
| ECIP-1099 | Etchash | Modified DAG algorithm (60k epochs) |

See the [fork documentation](https://go-ethereum-classic.github.io/go-ethereum-classic/) for a deep dive into these changes relative to upstream.

### Running Ethereum Classic

```shell
# ETC Mainnet
geth --classic console

# Mordor Testnet
geth --mordor console
```

### Custom Ethereum Classic networks

`geth init` and `--override.genesis` read the
[Ethereum Classic genesis format](https://github.com/etc-clients#ethereum-classic-genesis-file-format):
the genesis file of [EIP-7949](https://eips.ethereum.org/EIPS/eip-7949) with the forks of
Ethereum Classic (`atlantisBlock`, `thanosBlock`, …) in `config`.

```shell
geth --datadir network init genesis.json
geth --datadir network --bootnodes <enode> console
```

A file is read in this format when its `config` has, with a value other than `null`, one of the
keys the format lists for recognising it, other than `spiralBlock`, which is also a key of getc's
own genesis files (as is `waspBlock`); other genesis files are read as before, except that their `networkId`, if set,
is also used when `--networkid` is not given. As in EIP-7949, getc reads the top-level fields and
`config` keys the format defines, with their exact names, and ignores the others; `alloc` is required, as in go-ethereum. Each key sets the chain config fields of the
`--classic` and `--mordor` presets:

| Key | Chain config |
|-----|--------------|
| `chainId` | `chainId` |
| `homesteadBlock` | `homesteadBlock` |
| `gasRepriceBlock` | `eip150Block` |
| `dieHardBlock` | `eip155Block`, `ecip1010Transition` (when `gothamBlock` is later) |
| `gothamBlock` | `ecip1017Block`, `ecip1010Length` (`gothamBlock - dieHardBlock`, when later than `dieHardBlock`) |
| `defuseDifficultyBombBlock` | `ecip1041Block` |
| `atlantisBlock` | `eip158Block`, `byzantiumBlock` |
| `aghartaBlock` | `constantinopleBlock`, `petersburgBlock` |
| `phoenixBlock` | `istanbulBlock` |
| `thanosBlock` | `ecip1099Block` |
| `magnetoBlock` | `berlinBlock` |
| `mystiqueBlock` | `londonBlock` |
| `spiralBlock` | `spiralBlock` |
| `waspBlock` | `waspBlock` ([ECIP-1132](https://ecips.ethereumclassic.org/ECIPs/ecip-1132); used by the Wasp devnets) |
| `ecip1017EraRounds` | `ecip1017EraRounds`, when `gothamBlock` is set (5,000,000 when absent) |
| `networkId` | `networkId`, used when `--networkid` is not given (`chainId` when absent) |

A fork whose key is absent is not set. The file is not validated, but `geth init` still refuses,
as for any genesis file, forks out of the order of mainnet and a fork shared with Ethereum that is
skipped while a later one is set. The consensus engine also follows the schedule of go-ethereum
where a key it relies on is absent: the block rewards without `gothamBlock`, and the difficulty
bomb without `defuseDifficultyBombBlock` and without a pause (`dieHardBlock` before
`gothamBlock`). The eras of ECIP-1017 count from block 1, so the rewards decrease before
`gothamBlock` when it is later than `ecip1017EraRounds + 1`.

The consensus engine is Ethash, without a terminal total difficulty. MESS, bootnodes and DNS
discovery are not in the format: a node started from such a file runs without MESS and needs
`--bootnodes`.

### Migrating from core-geth

A datadir created by [core-geth](https://github.com/etclabscore/core-geth) with its **default
settings can be adopted directly — no resync required**:

- **Freezer (ancient DB)**: identical layout. Every chain freezer table uses the same
  compression as core-geth, including the `diffs` (total-difficulty) table
  (`noSnappy: true`, uncompressed).
- **Chain config**: core-geth serializes the ETC fork fields under different JSON keys
  (`ecip1017FBlock` vs `ecip1017Block`, `ecip1099FBlock` vs `ecip1099Block`, …). This client
  runs a one-shot, on-disk migration on first startup that rewrites the stored config into
  its own format (see `core/coregeth_migration.go`), so no manual conversion is needed.
- **State**: core-geth defaults to the hash-based scheme (`hashdb`), which this client reads
  natively — the on-disk state scheme is detected and reused automatically.

**Caveat — path-based state:** if the core-geth datadir was created with `--state.scheme=path`
(not core-geth's default), its `pathdb` format predates this client's and is **not
compatible**; that case requires a resync. Default `hashdb` datadirs are adopted as-is.

Run a Classic node with `--classic`. ETC and ETH share the same genesis hash, so opening a
Classic datadir without it could otherwise be misread as Ethereum mainnet; as a safety net for
embedded use, a stored Classic config is honoured over that shared hash.

## Running `geth`

Going through all the possible command line flags is out of scope here (please consult our
[CLI Wiki page](https://geth.ethereum.org/docs/fundamentals/command-line-options)),
but we've enumerated a few common parameter combos to get you up to speed quickly
on how you can run your own `geth` instance.

### Hardware Requirements

Minimum:

* CPU with 4+ cores
* 8GB RAM
* High-performance SSD with at least 2TB of free space
* 8 MBit/sec download Internet service

Recommended:

* Fast CPU with 8+ cores
* 16GB+ RAM
* High-performance NVMe SSD with 2TB-4TB of space for long term growth and maintenance headroom
* 25+ MBit/sec download Internet service

### Full node on the main Ethereum network

By far the most common scenario is people wanting to simply interact with the Ethereum
network: create accounts; transfer funds; deploy and interact with contracts. For this
particular use case, the user doesn't care about years-old historical data, so we can
sync quickly to the current state of the network. To do so:

```shell
$ geth console
```

This command will:
 * Start `geth` in snap sync mode (default, can be changed with the `--syncmode` flag),
   causing it to download more data in exchange for avoiding processing the entire history
   of the Ethereum network, which is very CPU intensive.
 * Start the built-in interactive [JavaScript console](https://geth.ethereum.org/docs/interacting-with-geth/javascript-console),
   (via the trailing `console` subcommand) through which you can interact using [`web3` methods](https://github.com/ChainSafe/web3.js/blob/0.20.7/DOCUMENTATION.md) 
   (note: the `web3` version bundled within `geth` is very old, and not up to date with official docs),
   as well as `geth`'s own [management APIs](https://geth.ethereum.org/docs/interacting-with-geth/rpc).
   This tool is optional and if you leave it out you can always attach it to an already running
   `geth` instance with `geth attach`.

### A Full node on the Sepolia test network

Transitioning towards developers, if you'd like to play around with creating Ethereum
contracts, you almost certainly would like to do that without any real money involved until
you get the hang of the entire system. In other words, instead of attaching to the main
network, you want to join the **test** network with your node, which is fully equivalent to
the main network, but with play-Ether only.

```shell
$ geth --sepolia console
```

The `console` subcommand has the same meaning as above and is equally
useful on the testnet too.

Specifying the `--sepolia` flag, however, will reconfigure your `geth` instance a bit:

 * Instead of connecting to the main Ethereum network, the client will connect to the Sepolia
   test network, which uses different P2P bootnodes, different network IDs and genesis
   states.
 * Instead of using the default data directory (`~/.ethereum` on Linux for example), `geth`
   will nest itself one level deeper into a `sepolia` subfolder (`~/.ethereum/sepolia` on
   Linux). Note, on OSX and Linux this also means that attaching to a running testnet node
   requires the use of a custom endpoint since `geth attach` will try to attach to a
   production node endpoint by default, e.g.,
   `geth attach <datadir>/sepolia/geth.ipc`. Windows users are not affected by
   this.

*Note: Although some internal protective measures prevent transactions from
crossing over between the main network and test network, you should always
use separate accounts for play and real money. Unless you manually move
accounts, `geth` will by default correctly separate the two networks and will not make any
accounts available between them.*

### Configuration

As an alternative to passing the numerous flags to the `geth` binary, you can also pass a
configuration file via:

```shell
$ geth --config /path/to/your_config.toml
```

To get an idea of how the file should look like you can use the `dumpconfig` subcommand to
export your existing configuration:

```shell
$ geth --your-favourite-flags dumpconfig
```

#### Docker quick start

One of the quickest ways to get Ethereum up and running on your machine is by using
Docker:

```shell
docker run -d --name ethereum-node -v /Users/alice/ethereum:/root \
           -p 8545:8545 -p 30303:30303 \
           ethereum/client-go
```

This will start `geth` in snap-sync mode with a DB memory allowance of 1GB, as the
above command does.  It will also create a persistent volume in your home directory for
saving your blockchain as well as map the default ports. There is also an `alpine` tag
available for a slim version of the image.

Do not forget `--http.addr 0.0.0.0`, if you want to access RPC from other containers
and/or hosts. By default, `geth` binds to the local interface and RPC endpoints are not
accessible from the outside.

### Programmatically interfacing `geth` nodes

As a developer, sooner rather than later you'll want to start interacting with `geth` and the
Ethereum network via your own programs and not manually through the console. To aid
this, `geth` has built-in support for a JSON-RPC based APIs ([standard APIs](https://ethereum.org/en/developers/docs/apis/json-rpc/)
and [`geth` specific APIs](https://geth.ethereum.org/docs/interacting-with-geth/rpc)).
These can be exposed via HTTP, WebSockets and IPC (UNIX sockets on UNIX based
platforms, and named pipes on Windows).

The IPC interface is enabled by default and exposes all the APIs supported by `geth`,
whereas the HTTP and WS interfaces need to manually be enabled and only expose a
subset of APIs due to security reasons. These can be turned on/off and configured as
you'd expect.

HTTP based JSON-RPC API options:

  * `--http` Enable the HTTP-RPC server
  * `--http.addr` HTTP-RPC server listening interface (default: `localhost`)
  * `--http.port` HTTP-RPC server listening port (default: `8545`)
  * `--http.api` API's offered over the HTTP-RPC interface (default: `eth,net,web3`)
  * `--http.corsdomain` Comma separated list of domains from which to accept cross-origin requests (browser enforced)
  * `--ws` Enable the WS-RPC server
  * `--ws.addr` WS-RPC server listening interface (default: `localhost`)
  * `--ws.port` WS-RPC server listening port (default: `8546`)
  * `--ws.api` API's offered over the WS-RPC interface (default: `eth,net,web3`)
  * `--ws.origins` Origins from which to accept WebSocket requests
  * `--ipcdisable` Disable the IPC-RPC server
  * `--ipcpath` Filename for IPC socket/pipe within the datadir (explicit paths escape it)

You'll need to use your own programming environments' capabilities (libraries, tools, etc) to
connect via HTTP, WS or IPC to a `geth` node configured with the above flags and you'll
need to speak [JSON-RPC](https://www.jsonrpc.org/specification) on all transports. You
can reuse the same connection for multiple requests!

**Note: Please understand the security implications of opening up an HTTP/WS based
transport before doing so! Hackers on the internet are actively trying to subvert
Ethereum nodes with exposed APIs! Further, all browser tabs can access locally
running web servers, so malicious web pages could try to subvert locally available
APIs!**

### Operating a private network

Maintaining your own private network is more involved as a lot of configurations taken for
granted in the official networks need to be manually set up.

Unfortunately since [the Merge](https://ethereum.org/en/roadmap/merge/) it is no longer possible
to easily set up a network of geth nodes without also setting up a corresponding beacon chain.

There are three different solutions depending on your use case:

  * If you are looking for a simple way to test smart contracts from go in your CI, you can use the [Simulated Backend](https://geth.ethereum.org/docs/developers/dapp-developer/native-bindings#blockchain-simulator).
  * If you want a convenient single node environment for testing, you can use our [Dev Mode](https://geth.ethereum.org/docs/developers/dapp-developer/dev-mode).
  * If you are looking for a multiple node test network, you can set one up quite easily with [Kurtosis](https://geth.ethereum.org/docs/fundamentals/kurtosis).

## Contribution

Thank you for considering helping out with the source code! We welcome contributions
from anyone on the internet, and are grateful for even the smallest of fixes!

If you'd like to contribute to go-ethereum-classic, please fork, fix, commit and send a pull request
for the maintainers to review and merge into the main code base.

Please make sure your contributions adhere to our coding guidelines:

 * Code must adhere to the official Go [formatting](https://golang.org/doc/effective_go.html#formatting)
   guidelines (i.e. uses [gofmt](https://golang.org/cmd/gofmt/)).
 * Code must be documented adhering to the official Go [commentary](https://golang.org/doc/effective_go.html#commentary)
   guidelines.
 * Pull requests need to be based on and opened against the `master` branch.
 * Commit messages should be prefixed with the package(s) they modify.
   * E.g. "eth, rpc: make trace configs optional"

### Syncing with upstream

This fork is periodically synced with [ethereum/go-ethereum](https://github.com/ethereum/go-ethereum).
ETC-specific changes are maintained in separate commits for easy rebasing.

## License

The go-ethereum library (i.e. all code outside of the `cmd` directory) is licensed under the
[GNU Lesser General Public License v3.0](https://www.gnu.org/licenses/lgpl-3.0.en.html),
also included in our repository in the `COPYING.LESSER` file.

The go-ethereum binaries (i.e. all code inside of the `cmd` directory) are licensed under the
[GNU General Public License v3.0](https://www.gnu.org/licenses/gpl-3.0.en.html), also
included in our repository in the `COPYING` file.
