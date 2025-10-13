# evm-tracer

> A high-performance Ethereum execution tracer with prestate reconstruction, custom tracer support, and parallelized EVM
> replay.  
> Instead of inferring state from events, **evm-tracer** directly observes how the EVM state *evolves in real time* —
> offering true God-mode visibility into on-chain behavior.

## 📘 Why a Tracer?

In the Ethereum ecosystem, extracting a complete list of ERC-20 token holders might sound straightforward — yet in
practice, it’s one of the hardest challenges in reconstructing on-chain state.

- The EVM’s `mapping(address => uint256)` is **non-iterable** by design.
- `Transfer` events can be **missing, reordered, or inconsistent**.
- Archive nodes are **expensive and resource-intensive**.
- JSON-RPC queries are **slow and limited by rate controls**.

**evm-tracer** addresses this by replaying EVM execution directly, capturing every balance mutation as it happens —  
ensuring **complete, verifiable, and event-independent** state reconstruction.

## 🚀 Features

- **Full Block Replay** — execute every transaction locally and reconstruct state transitions precisely.
- **Prestate Support** — load pre-execution state using `debug_traceBlockByNumber`.
- **Custom Tracer Support** — use built-in or custom Go tracers (`callTracer`, `4byteTracer`, `prestateTracer`, etc).
- **Parallel Execution** — multi-core accelerated transaction replay.
- **Structured JSON Output** — returns detailed call traces and receipts.
- **Archive-Level Accuracy** — no reliance on event logs or approximations.

## 🧠 Core Concept

**evm-tracer** doesn’t guess the state — it *observes* it.

- Captures `SSTORE` operations that modify contract storage.
- Replays full blocks locally for verifiable execution context.
- Outputs both execution traces and state changes as structured JSON.

> This is not log parsing — it’s *state machine replay*.

## 🧮 Use Cases

- Reconstruct ERC-20/721/1155 token holder snapshots
- Analyze MEV and internal transactions
- Trace contract execution paths and storage slot mutations
- Lightweight archive-node alternative
- On-chain audit and compliance reporting

## ⚡ Performance Comparison

| Feature          | Traditional Approach       | evm-tracer            |
|------------------|----------------------------|-----------------------|
| Data Source      | Transfer Events + eth_call | Full Block + Prestate |
| RPC Calls        | Tens of thousands          | Only 2                |
| Accuracy         | Depends on event integrity | State-level accuracy  |
| Historical Query | Requires Archive Node      | Native support        |
| Bottleneck       | Network / RPC rate         | Local computation     |

## 🧪 Example Usage

Example: trace all transactions in block #20000000 on Ethereum mainnet.

```
func main() {
	start := time.Now()
	endpoint := "https://eth-mainnet.g.alchemy.com/v2/xZF7o-Vl3z94HOqwaQtrZP06swu4_E15"
	blockNumber := int64(20000000)

	// 1, get chain config.
	chainConfig, err := tracer.GetChainConfig(1)
	if err != nil {
		log.Printf("Error getting chain config: %v", err)
		panic(err)
	}

	// 2,  get full block and prestate
	remoteNode, err := tracer.NewClient(endpoint)
	if err != nil {
		log.Printf("Error creating client: %v", err)
		panic(err)
	}

	ctx := context.Background()
	var rawBlock, rawPreState []byte

	eg := errgroup.Group{}
	eg.Go(func() error {
		rawBlock, err = remoteNode.BlockByNumber(ctx, blockNumber)
		return err
	})
	eg.Go(func() error {
		rawPreState, err = remoteNode.BlockPrestateByNumber(ctx, blockNumber)
		return err
	})
	if err := eg.Wait(); err != nil {
		log.Printf("Error fetching data: %v", err)
		panic(err)
	}
	log.Printf("Fetched block and prestate in %s", time.Since(start))

	// 3, set custom tracer, and parallel re-execution of txs in memory EVM.
	customTracers := []string{"callTracer"}
	results, receipts, err := tracer.TraceBlock(ctx, chainConfig, rawBlock, rawPreState, customTracers)
	var jsonData = map[string]interface{}{
		"results":  results,
		"receipts": receipts,
		"error":    err,
	}
	log.Printf("Traced block in %s", time.Since(start))

	// 4, print results as JSON
	v, err := json.Marshal(jsonData)
	fmt.Println(string(v))
}
```

## 🧭 Roadmap

- Multi-chain support (BSC, Polygon, Arbitrum, Optimism, etc)
- Built-in parsers for ERC-20 / ERC-721 / ERC-1155 state changes
- Wasm tracer engine
- gRPC / REST API / CLI service layer
- Web-based visualization tool

## 📄 License

MIT
