# @sudorandom/connect-wt

A [ConnectRPC](https://connectrpc.com) client transport for browsers that carries RPCs over WebTransport, including client-streaming and bidirectional-streaming RPCs.

```ts
import { createClient } from "@connectrpc/connect";
import { createConnectWebTransportTransport } from "@sudorandom/connect-wt";

const transport = createConnectWebTransportTransport({
  baseUrl: "https://api.example.com",
  session: new WebTransport("https://api.example.com/webtransport"),
});
const client = createClient(ElizaService, transport);
```

The server side, the wire protocol, and a runnable demo are in the [connect-wt repository](https://github.com/sudorandom/connect-wt).
