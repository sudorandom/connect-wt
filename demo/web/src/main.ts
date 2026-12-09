// Copyright 2021-2026 The Connect Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { ConnectError, createClient } from "@connectrpc/connect";
import { createConnectWebTransportTransport } from "@sudorandom/connect-wt";
import { ElizaService } from "./gen/connectwt/eliza/v1/eliza_pb.js";

const statusElement = document.querySelector<HTMLElement>("#status")!;
const logElement = document.querySelector<HTMLOListElement>("#log")!;
const formElement = document.querySelector<HTMLFormElement>("#form")!;
const inputElement = document.querySelector<HTMLInputElement>("#sentence")!;
const buttonElement = formElement.querySelector("button")!;

function setStatus(state: "pending" | "ok" | "error", text: string): void {
  statusElement.dataset.state = state;
  statusElement.textContent = text;
}

/** Appends a line to the log, labelled with the kind of RPC behind it. */
function log(rpc: string, from: "you" | "eliza" | "error", text: string): void {
  const item = document.createElement("li");
  item.dataset.rpc = rpc;
  item.dataset.from = from;
  item.textContent = text;
  logElement.append(item);
  item.scrollIntoView({ block: "end" });
}

/**
 * An async iterable fed by push(): the request side of a bidirectional
 * stream, which stays open for as long as the page does.
 */
function createQueue<T>(): AsyncIterable<T> & { push(value: T): void } {
  const values: T[] = [];
  let wake: (() => void) | undefined;
  return {
    push(value) {
      values.push(value);
      wake?.();
    },
    async *[Symbol.asyncIterator]() {
      for (;;) {
        while (values.length > 0) {
          yield values.shift() as T;
        }
        await new Promise<void>((resolve) => {
          wake = resolve;
        });
      }
    },
  };
}

/**
 * Opens the WebTransport session. The demo server's certificate is
 * generated at startup and signed by nobody, so the page pins it by hash
 * instead of relying on chain validation.
 */
async function dialSession(): Promise<WebTransport> {
  const response = await fetch("webtransport.json");
  const config = (await response.json()) as {
    url: string;
    certificateHash: string;
  };
  const hash = Uint8Array.from(atob(config.certificateHash), (character) =>
    character.charCodeAt(0),
  );
  const session = new WebTransport(config.url, {
    serverCertificateHashes: [{ algorithm: "sha-256", value: hash }],
  });
  session.closed.then(
    () => setStatus("error", "Session closed. Reload to reconnect."),
    () => setStatus("error", "Session lost. Reload to reconnect."),
  );
  return session;
}

async function main(): Promise<void> {
  if (!("WebTransport" in globalThis)) {
    setStatus("error", "This browser has no WebTransport support.");
    return;
  }
  const session = await dialSession();
  const client = createClient(
    ElizaService,
    createConnectWebTransportTransport({
      // Every RPC opens a stream on the session, so the base URL only
      // names the request for interceptors.
      baseUrl: location.origin,
      session,
    }),
  );

  // Unary: one request, one response.
  const reply = await client.say({ sentence: "hello" });
  log("unary", "eliza", reply.sentence);
  setStatus("ok", "Connected over WebTransport");

  // Server streaming: one request, several responses.
  for await (const response of client.introduce({ name: "there" })) {
    log("server", "eliza", response.sentence);
  }

  // Bidirectional streaming: both sides send until the page goes away.
  const requests = createQueue<{ sentence: string }>();
  formElement.addEventListener("submit", (event) => {
    event.preventDefault();
    const sentence = inputElement.value.trim();
    if (sentence === "") {
      return;
    }
    inputElement.value = "";
    log("bidi", "you", sentence);
    requests.push({ sentence });
  });
  inputElement.disabled = false;
  buttonElement.disabled = false;
  inputElement.focus();
  for await (const response of client.converse(requests)) {
    log("bidi", "eliza", response.sentence);
  }
}

main().catch((error: unknown) => {
  const message = ConnectError.from(error).message;
  setStatus("error", "Failed");
  log("", "error", message);
  inputElement.disabled = true;
  buttonElement.disabled = true;
});
