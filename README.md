# connect-wt

[![Release](https://img.shields.io/github/v/release/sudorandom/connect-wt)](https://github.com/sudorandom/connect-wt/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/sudorandom/connect-wt/connectwebtransport.svg)](https://pkg.go.dev/github.com/sudorandom/connect-wt/connectwebtransport)
[![npm](https://img.shields.io/npm/v/@sudorandom/connect-wt)](https://www.npmjs.com/package/@sudorandom/connect-wt)
[![TypeScript Reference](https://img.shields.io/badge/jsDocs.io-reference-blue)](https://www.jsdocs.io/package/@sudorandom/connect-wt)

[ConnectRPC](https://connectrpc.com) over WebTransport: full bidirectional streaming from the browser, with a Go server and client and a TypeScript browser client.

Browsers can't do full bidirectional streaming with the plain Connect protocol, because `fetch` can't stream request bodies in every browser and network path. WebTransport can. This project carries Connect RPCs over one WebTransport (HTTP/3) session, with one QUIC stream per RPC. QUIC does the multiplexing, so the protocol needs no stream IDs and one slow RPC never blocks another.

WebTransport is available in every major browser (Chrome 97+, Firefox 114+, Safari 26.4+), but it needs HTTP/3 over UDP end to end. Most infrastructure between a browser and a handler can't carry that today, Cloudflare Workers included, so plan for the networks where the handshake fails.

## Packages

| Package | What it is |
|---|---|
| `github.com/sudorandom/connect-wt/connectwebtransport` | Go client transport and WebTransport session handler |
| `@sudorandom/connect-wt` (in [`ts/`](ts)) | Browser client transport |

> [!NOTE]
> The Go package builds on connect-go **v2** (`connectrpc.com/connect/v2`) and its `Transport` API. It does not work with connect-go v1.

> [!NOTE]
> The npm package is **ESM-only**.

## Usage

### Go server

```go
connectServer := connect.NewServer()
elizav1connect.RegisterElizaServiceHandler(connectServer, &elizaServer{})

mux := http.NewServeMux()
webTransportServer := &webtransport.Server{
	H3: &http3.Server{Addr: ":443", Handler: mux, TLSConfig: tlsConfig},
}
mux.Handle(
	"/webtransport",
	connectwebtransport.NewHandler(connectServer).UpgradeHandler(webTransportServer),
)
log.Fatal(webTransportServer.ListenAndServe())
```

### Go client

```go
// Dials the session on the first RPC, and again if it dies.
transport := connectwebtransport.NewDialTransport("https://api.example.com/webtransport", nil)
client := elizav1connect.NewElizaServiceClient(connect.NewClient(transport))
```

`NewTransport` does the same over a session you dialed yourself.

### Browser client

```ts
import { createClient } from "@connectrpc/connect";
import { createConnectWebTransportTransport } from "@sudorandom/connect-wt";

const transport = createConnectWebTransportTransport({
  baseUrl: "https://api.example.com",
  session: new WebTransport("https://api.example.com/webtransport"),
});
const client = createClient(ElizaService, transport);
```

`session` also accepts a function, called for every RPC, so an application can redial a session that died.

### Unary RPCs over HTTP

Unary RPCs gain nothing from WebTransport and lose HTTP caching, observability, and proxy support. A composite transport keeps them on plain HTTP and sends only streaming RPCs over WebTransport: `connectwebtransport.NewCompositeTransport(unary, streaming)` in Go, `createCompositeTransport(unary, streaming)` in TypeScript.

## Protocol

Each RPC is one bidirectional QUIC stream carrying standard 5-byte Connect envelopes: `0x00` data, `0x01` compressed data, `0x02` end-stream (Connect's `EndStreamResponse` JSON), and `0x06` headers (JSON metadata, including `:path`). The headers envelope is the only addition to Connect's own framing, because a raw stream has no HTTP headers of its own.

The full reference is in [connectwebtransport/README.md](connectwebtransport/README.md).

## Demo

`demo/` is an Eliza chat that runs locally: a Go server and one small page that makes a unary, a server-streaming, and a bidirectional-streaming RPC, all over WebTransport.

```sh
mise install   # dev tools: go, node, buf, just, ...
just demo      # then open http://127.0.0.1:4433
```

There is no certificate to set up. The server generates one at startup and the page pins it by hash (`serverCertificateHashes`), which is the browser's supported way to reach a WebTransport server without a publicly trusted certificate. Checked in Chrome 158 and Firefox 161; Safari is untested.

There is no hosted demo, because serverless platforms such as Cloudflare Workers can't terminate WebTransport.

## Development

Dev tooling is managed with [mise](https://mise.jdx.dev) and [just](https://just.systems):

```sh
mise install
just          # install + generate + build + test + lint
```

## Future work

**WebTransport over HTTP/2** ([draft-ietf-webtrans-http2](https://datatracker.ietf.org/doc/draft-ietf-webtrans-http2/)) maps the same API onto HTTP/2 streams over TCP, which could eventually cover the middleboxes and UDP-blocked networks that an end-to-end HTTP/3 path can't cross. It is worth tracking, but a long way out:

- No browser implements it. Browser WebTransport is HTTP/3-only, and on a UDP-blocked network the handshake simply fails, so an application still needs a fallback that isn't WebTransport.
- Server-side it barely exists. [erlang-webtransport](https://github.com/benoitc/erlang-webtransport) implements both bindings, but webtransport-go, which this project builds on, is HTTP/3-only, as are most other libraries.
- Even once shipped it is a weaker transport by design: datagrams are retransmitted whatever the application prefers, and streams share HTTP/2's head-of-line blocking.

## Legal

Apache-2.0. Derived from [connectrpc/connect-go](https://github.com/connectrpc/connect-go) and [connectrpc/connect-es](https://github.com/connectrpc/connect-es) (see `NOTICE`). Not an official ConnectRPC project.
