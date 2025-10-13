wasm:
	GOOS=js GOARCH=wasm go build -ldflags="-s -w -buildid=" -trimpath -o bin/evm-tracer.wasm cmd/main_wasm.go
	wasm-opt bin/evm-tracer.wasm -Oz --strip-dwarf --strip-debug --strip-producers --enable-bulk-memory-opt --coalesce-locals --vacuum -o bin/evm-tracer_opt.wasm

evm-tracer:
	go build -ldflags="-s -w -buildid=" -trimpath  -o bin/evm-tracer cmd/main.go

run: evm-tracer
	./bin/evm-tracer
