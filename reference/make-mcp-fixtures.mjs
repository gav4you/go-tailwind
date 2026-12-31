// Records what the official server of the Model Context Protocol answers: to its official client,
// in each way that this one can speak, and to lines that no good client would send.
//
//     node make-mcp-fixtures.mjs ../testdata/mcp.json.gz
//
// The server here has the same tools as the one in internal/mcp/mcp_test.go, which gets the same
// lines.
import fs from "node:fs";
import { PassThrough } from "node:stream";
import { gzipSync } from "node:zlib";
import { Client } from "@modelcontextprotocol/client";
import { inputRequired, McpServer } from "@modelcontextprotocol/server";
import { serveStdio, StdioServerTransport } from "@modelcontextprotocol/server/stdio";
import * as z from "zod";

const newest = "2026-07-28";
const older = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"];

const text = (text) => ({ content: [{ type: "text", text }] });
const annotations = (title) => ({ title, readOnlyHint: true, openWorldHint: false });

function makeServer() {
  const server = new McpServer({ name: "test", version: "1.2.3" }, { instructions: "Ask.", capabilities: { tools: {} } });
  server.registerTool("echo", {
    title: "Echo", description: "Says it again.", annotations: annotations("Echo"),
    inputSchema: z.strictObject({
      text: z.string().describe("What to say."),
      words: z.array(z.string()).optional().describe("More words."),
      times: z.int().min(1).optional().describe("How often."),
      tone: z.enum(["loud", "quiet"]).optional().describe("How."),
    }),
  }, async (a) => text([a.text, (a.words ?? []).join("+"), a.times ?? 0, a.tone ?? ""].join("|")));
  server.registerTool("fail", { title: "Fail", description: "Goes wrong.", annotations: annotations("Fail"), inputSchema: z.strictObject({}) }, async () => {
    throw new Error("it went wrong");
  });
  server.registerTool("folders", { title: "Folders", description: "Says which folders are open.", annotations: annotations("Folders"), inputSchema: z.strictObject({}) }, async (_, context) => {
    const said = context.mcpReq.inputResponses?.folders;
    if (!said) return inputRequired({ inputRequests: { folders: inputRequired.listRoots() } });
    return text(said.roots.map((r) => r.uri).join(" "));
  });
  return server;
}

const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// start runs a server on two streams, and tells take each line that it writes.
function start(take) {
  const input = new PassThrough(), output = new PassThrough();
  const handle = serveStdio(makeServer, { transport: new StdioServerTransport(input, output), onerror() {} });
  let rest = "";
  output.on("data", (chunk) => {
    const lines = (rest + chunk).split("\n");
    rest = lines.pop();
    for (const line of lines) take(line);
  });
  return { write: (line) => input.write(line + "\n"), close: () => handle.close() };
}

// ---- The official client ----

async function withClient(name, options, use) {
  const lines = [];
  const transport = {
    async start() {
      this.server = start((line) => {
        lines.push({ server: line });
        this.onmessage?.(JSON.parse(line));
      });
    },
    async send(message) {
      const line = JSON.stringify(message);
      lines.push({ client: line });
      this.server.write(line);
    },
    async close() {
      await this.server.close();
      this.onclose?.();
    },
  };
  const client = new Client({ name: "client", version: "1" }, options);
  if (options.capabilities?.roots) {
    client.setRequestHandler("roots/list", async () => ({ roots: [{ uri: "file:///one", name: "one" }, { uri: "file:///two%20words" }] }));
  }
  await client.connect(transport);
  await use(client);
  await pause(20);
  await client.close();
  return { name, lines };
}

const dialogues = [];
for (const [mode, versionNegotiation] of [["older", { mode: "legacy" }], ["probing", { mode: "auto" }], ["newest", { mode: { pin: newest } }]]) {
  dialogues.push(await withClient(mode, { versionNegotiation }, async (client) => {
    await client.listTools();
    await client.callTool({ name: "echo", arguments: { text: "a <b> & ü\n", words: ["x", "y"], times: 2, tone: "loud" } });
    await client.callTool({ name: "echo", arguments: { text: "a" } });
    await client.callTool({ name: "echo", arguments: { words: ["a"] } }).catch(() => {});
    await client.callTool({ name: "fail" });
    await client.callTool({ name: "nothing", arguments: {} }).catch(() => {});
    if (mode === "older") await client.ping();
  }));
  dialogues.push(await withClient(mode + ", with folders", { versionNegotiation, capabilities: { roots: { listChanged: true } } }, async (client) => {
    await client.callTool({ name: "folders", arguments: {} });
  }));
}

// ---- Lines by hand ----

const request = (id, method, params) => JSON.stringify({ jsonrpc: "2.0", id, method, params });
const hello = (id, protocolVersion, more) => request(id, "initialize", { protocolVersion, capabilities: {}, clientInfo: { name: "client", version: "1" }, ...more });
const initialized = JSON.stringify({ jsonrpc: "2.0", method: "notifications/initialized" });
const meta = (version = newest, more) => ({
  _meta: { "io.modelcontextprotocol/protocolVersion": version, "io.modelcontextprotocol/clientInfo": { name: "client", version: "1" }, "io.modelcontextprotocol/clientCapabilities": {}, ...more },
});
const echo = { name: "echo", arguments: { text: "a" } };

const wrongCalls = [
  { name: "echo" }, { name: "echo", arguments: {} }, { name: "echo", arguments: { text: 1 } }, { name: "echo", arguments: { text: "a", times: 0 } },
  { name: "echo", arguments: { text: "a", times: 1.5 } }, { name: "echo", arguments: { text: "a", tone: "soft" } }, { name: "echo", arguments: { text: "a", more: 1 } },
  { name: "echo", arguments: { text: "a", words: [1] } }, { name: "echo", arguments: [] }, { name: "echo", arguments: "text" }, { name: "echo", arguments: null },
  { arguments: {} }, { name: 1 }, { name: "" }, {},
];

const byHand = {
  "numbers and texts as ids": [hello(0, older[0]), initialized, request("a", "ping"), request(1.5, "ping"), request(-1, "ping"), request("", "ping")],
  "without a handshake": [request(1, "tools/list"), request(2, "tools/call", echo), request(3, "ping")],
  "newest": [request(1, "server/discover", meta()), request(2, "tools/list", meta()), request(3, "tools/call", { ...echo, ...meta() })],
  "newest, other methods": [
    request(1, "tools/list", meta()), request(2, "ping", meta()), request(3, "no/method", meta()), request(4, "resources/list", meta()), request(5, "prompts/list", meta()),
    request(6, "logging/setLevel", { level: "info", ...meta() }), request(7, "roots/list", meta()),
  ],
  "older, other methods": [
    hello(1, older[0]), initialized, request(2, "no/method"), request(3, "resources/list"), request(4, "prompts/list"), request(5, "logging/setLevel", { level: "info" }),
    request(6, "server/discover"), request(7, "roots/list"), request(8, "tools/list", { cursor: "x" }),
  ],
  "newest, wrong calls": [request(0, "tools/list", meta()), ...wrongCalls.map((call, i) => request(i + 1, "tools/call", { ...call, ...meta() }))],
  "older, wrong calls": [hello(0, older[0]), initialized, ...wrongCalls.map((call, i) => request(i + 1, "tools/call", call)), request(99, "tools/call")],
  "notifications": [
    hello(1, older[0]), initialized, JSON.stringify({ jsonrpc: "2.0", method: "notifications/nothing" }), JSON.stringify({ jsonrpc: "2.0", method: "notifications/cancelled", params: { requestId: 77 } }),
    JSON.stringify({ jsonrpc: "2.0", id: 5, result: {} }), JSON.stringify({ jsonrpc: "2.0", id: 6, error: { code: 1, message: "" } }), "", "   ", request(2, "ping") + "\r",
  ],
};
for (const version of [...older, "2024-10-07", "1999-01-01", newest, ""]) {
  byHand["handshake with " + JSON.stringify(version)] = [hello(1, version), initialized, request(2, "tools/list"), request(3, "tools/call", echo)];
}
for (const [name, params] of Object.entries({
  "without a version": { protocolVersion: undefined }, "with a number as version": { protocolVersion: 1 }, "without capabilities": { capabilities: undefined }, "without a name": { clientInfo: undefined },
})) {
  byHand["handshake " + name] = [hello(1, older[0], params)];
}
byHand["handshake without anything"] = [request(1, "initialize")];
for (const [name, more] of Object.entries({
  "without capabilities": { "io.modelcontextprotocol/clientCapabilities": undefined }, "with a text as capabilities": { "io.modelcontextprotocol/clientCapabilities": "roots" },
  "with a list as capabilities": { "io.modelcontextprotocol/clientCapabilities": [] }, "without a name": { "io.modelcontextprotocol/clientInfo": undefined },
  "with a number as version": { "io.modelcontextprotocol/protocolVersion": 1 }, "with an older version": { "io.modelcontextprotocol/protocolVersion": older[0] },
  "with a version from the future": { "io.modelcontextprotocol/protocolVersion": "2030-01-01" }, "with an empty version": { "io.modelcontextprotocol/protocolVersion": "" },
})) {
  byHand["newest, " + name] = [request(1, "tools/list", meta(newest, more))];
  byHand["newest, " + name + ", later"] = [request(0, "tools/list", meta()), request(1, "tools/list", meta(newest, more))];
}
byHand["newest, then a handshake"] = [request(1, "tools/list", meta()), hello(2, older[0])];
byHand["discover, then a handshake"] = [request(1, "server/discover", meta()), hello(2, older[0]), initialized, request(3, "tools/list")];
byHand["handshake, then newest"] = [hello(1, older[0]), initialized, request(2, "tools/list", meta())];
for (const [name, line] of Object.entries({
  "no JSON": '{"jsonrpc":"2.0","id":1,', "a word": "hello", "an empty object": "{}", "an empty list": "[]", "a list of numbers": "[1]", "a number": "1", "null": "null",
  "nothing but a version": '{"jsonrpc":"2.0"}', "an id and no method": '{"jsonrpc":"2.0","id":2}', "no version": '{"id":2,"method":"ping"}', "another version": '{"jsonrpc":"1.0","id":2,"method":"ping"}',
  "null as id": '{"jsonrpc":"2.0","id":null,"method":"ping"}', "an object as id": '{"jsonrpc":"2.0","id":{},"method":"ping"}', "true as id": '{"jsonrpc":"2.0","id":true,"method":"ping"}',
  "a number as method": '{"jsonrpc":"2.0","id":2,"method":1}', "a list as params": '{"jsonrpc":"2.0","id":2,"method":"ping","params":[]}', "a text as params": '{"jsonrpc":"2.0","id":2,"method":"ping","params":"a"}',
  "a list of requests": "[" + request(2, "ping") + "," + request(3, "tools/list") + "]",
})) {
  byHand[name] = [hello(1, older[2]), initialized, line, request(9, "ping")];
}

for (const [name, input] of Object.entries(byHand)) {
  const lines = [], answered = new Set();
  const server = start((line) => {
    lines.push({ server: line });
    answered.add(JSON.stringify(JSON.parse(line).id));
  });
  for (const line of input) {
    lines.push({ client: line });
    server.write(line);
    let id;
    try {
      id = JSON.stringify(JSON.parse(line).id);
    } catch {}
    for (let i = 0; i < 40 && !answered.has(id); i++) await pause(5); // some get no answer
  }
  await server.close();
  dialogues.push({ name, lines });
}

const packed = gzipSync(JSON.stringify(dialogues, null, 1), { level: 9 });
packed[9] = 0xff; // the same on each system
fs.writeFileSync(process.argv[2], packed);
console.log(dialogues.length, "dialogues");
