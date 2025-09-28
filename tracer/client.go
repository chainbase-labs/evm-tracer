package tracer

import (
	"compress/flate"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

type readCloser struct {
	io.Reader
	io.Closer
}

type DecompressRoundTripper struct {
	RT http.RoundTripper
}

func (g *DecompressRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Accept-Encoding", "gzip, deflate")

	resp, err := g.RT.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	switch resp.Header.Get("Content-Encoding") {
	case "gzip":
		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body = &readCloser{Reader: gr, Closer: resp.Body}
	case "deflate":
		fr := flate.NewReader(resp.Body)
		resp.Body = &readCloser{Reader: fr, Closer: resp.Body}
	case "", "identity":
	default:
		resp.Body.Close()
	}

	return resp, nil
}

type TraceResp[H any, M any] struct {
	Result M `json:"result"`
	TxHash H `json:"txHash"`
}

type Client struct {
	ethClient *ethclient.Client
	rpcClient *rpc.Client
}

func NewClient(endpoint string) (*Client, error) {
	rpcClient, err := rpc.DialOptions(
		context.Background(),
		endpoint,
		rpc.WithHTTPClient(&http.Client{
			Transport: &DecompressRoundTripper{RT: http.DefaultTransport},
		}),
	)
	if err != nil {
		return nil, err
	}

	ethClient := ethclient.NewClient(rpcClient)

	return &Client{ethClient: ethClient, rpcClient: rpcClient}, nil
}

func (c *Client) BlockByNumber(ctx context.Context, number int64) ([]byte, error) {
	var raw json.RawMessage
	err := c.rpcClient.CallContext(ctx, &raw, "eth_getBlockByNumber", rpc.BlockNumber(number).String(), true)
	return raw, err
}

func (c *Client) BlockPrestateByNumber(ctx context.Context, number int64) ([]byte, error) {
	var raw json.RawMessage
	err := c.rpcClient.CallContext(ctx, &raw, "debug_traceBlockByNumber", rpc.BlockNumber(number).String(), map[string]any{
		"tracer": "prestateTracer",
		"tracerConfig": map[string]any{
			"diffMode":       false,
			"disableCode":    false,
			"disableStorage": false,
		},
		"timeout": "30s",
	})

	return raw, err
}
