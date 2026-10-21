import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import mnemotecaExtension from "./index";

type ExecCall = { command: string; args: string[]; options: { cwd?: string } };
type Tool = { name: string; execute: (toolCallId: string, params: any) => Promise<any> };
type Handler = (event: any, ctx?: any) => Promise<any>;

function createPi(execHandler?: (call: ExecCall) => { code: number; stdout?: string; stderr?: string }) {
  const calls: ExecCall[] = [];
  const hooks = new Map<string, Handler>();
  const tools = new Map<string, Tool>();
  const pi = {
    on(name: string, handler: Handler) {
      hooks.set(name, handler);
    },
    registerTool(tool: Tool) {
      tools.set(tool.name, tool);
    },
    async exec(command: string, args: string[], options: { cwd?: string }) {
      const call = { command, args, options };
      calls.push(call);
      const response = execHandler?.(call) ?? { code: 0, stdout: "ok\n", stderr: "" };
      return { code: response.code, stdout: response.stdout ?? "", stderr: response.stderr ?? "" };
    },
  };
  mnemotecaExtension(pi as any);
  return { calls, hooks, tools };
}

function listCalls(calls: ExecCall[]) {
  return calls.filter((call) => call.args[0] === "list");
}

test("registers stable memory tools", () => {
  const { tools } = createPi();
  assert.deepEqual([...tools.keys()].sort(), [
    "memory_delete",
    "memory_recall",
    "memory_recall_global",
    "memory_store",
    "memory_store_global",
  ]);
});

test("uses literal mnemoteca and preserves session core injection order", async () => {
  const { calls, hooks } = createPi((call) => {
    if (call.args.join(" ") === "list --name repo --tag core --format plain") {
      return { code: 0, stdout: "project core" };
    }
    if (call.args.join(" ") === "list --global --tag core --format plain") {
      return { code: 0, stdout: "global core" };
    }
    return { code: 0, stdout: "ok" };
  });

  await hooks.get("session_start")!({}, { cwd: "/tmp/repo" });
  const result = await hooks.get("before_agent_start")!({ systemPrompt: "base" });

  assert.ok(calls.every((call) => call.command === "mnemoteca"));
  assert.deepEqual(calls[0], {
    command: "mnemoteca",
    args: ["init", "--name", "repo"],
    options: { cwd: "/tmp/repo" },
  });
  assert.match(result.systemPrompt, /Project Core Memories \(repo\):\n\nproject core[\s\S]*Global Core Memories:\n\nglobal core/);
});

test("keeps global core memory when project core query fails", async () => {
  const { hooks } = createPi((call) => {
    if (call.args.join(" ") === "list --name repo --tag core --format plain") {
      return { code: 1, stderr: "project failed" };
    }
    if (call.args.join(" ") === "list --global --tag core --format plain") {
      return { code: 0, stdout: "global core" };
    }
    return { code: 0, stdout: "ok" };
  });

  await hooks.get("session_start")!({}, { cwd: "/tmp/repo" });
  const result = await hooks.get("before_agent_start")!({ systemPrompt: "base" });

  assert.doesNotMatch(result.systemPrompt, /Project Core Memories/);
  assert.match(result.systemPrompt, /Global Core Memories:\n\nglobal core/);
});

test("preserves tool arguments, query escaping, output fallback, and cache invalidation", async () => {
  let listCounter = 0;
  const { calls, hooks, tools } = createPi((call) => {
    if (call.args[0] === "list") {
      listCounter += 1;
      return { code: 0, stdout: `core ${listCounter}` };
    }
    if (call.args[0] === "search") return { code: 0, stderr: "found on stderr" };
    return { code: 0, stdout: "done" };
  });

  await hooks.get("session_start")!({}, { cwd: "/tmp/repo" });
  assert.equal(listCalls(calls).length, 2);

  const recall = await tools.get("memory_recall")!.execute("1", { query: 'alpha "beta"' });
  assert.equal(recall.content[0].text, "found on stderr");
  assert.deepEqual(calls.at(-1)!.args, ["search", "--name", "repo", "--format", "plain", '"alpha ""beta"""']);

  await tools.get("memory_store")!.execute("2", { content: "plain", core: false });
  await hooks.get("before_agent_start")!({ systemPrompt: "base" });
  assert.equal(listCalls(calls).length, 2);

  await tools.get("memory_store_global")!.execute("3", { content: "important", core: true });
  assert.deepEqual(calls.at(-2)!.args, ["init", "--global"]);
  assert.deepEqual(calls.at(-1)!.args, ["add", "--global", "--tag", "core", "important"]);
  await hooks.get("before_agent_start")!({ systemPrompt: "base" });
  assert.equal(listCalls(calls).length, 4);

  await tools.get("memory_delete")!.execute("4", { id: 42 });
  assert.deepEqual(calls.at(-1)!.args, ["delete", "42"]);
  await hooks.get("before_agent_start")!({ systemPrompt: "base" });
  assert.equal(listCalls(calls).length, 6);
});

test("returns Mnemoteca install guidance when the executable is missing", async () => {
  const { hooks, tools } = createPi((call) => {
    if (call.args[0] === "init") return { code: 0, stdout: "ok" };
    return { code: 127, stderr: "mnemoteca: not found" };
  });

  await hooks.get("session_start")!({}, { cwd: "/tmp/repo" });
  const result = await tools.get("memory_recall")!.execute("1", { query: "anything" });
  assert.equal(result.content[0].text, "Error: mnemoteca binary not found. Install it: https://github.com/RunWield/mnemoteca#installation");
});

test("uses Mnemoteca debug files and prompt dump", async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "mnemoteca-pi-"));
  fs.writeFileSync(path.join(tmp, ".mnemoteca-debug"), "");
  const { hooks } = createPi((call) => {
    if (call.args[0] === "list") return { code: 0, stdout: "core memory" };
    return { code: 0, stdout: "ok" };
  });

  await hooks.get("session_start")!({}, { cwd: tmp });
  await hooks.get("before_agent_start")!({ systemPrompt: "base" });

  const debugLog = fs.readFileSync(path.join(tmp, ".mnemoteca-debug.log"), "utf8");
  const promptDump = fs.readFileSync(path.join(tmp, ".mnemoteca-debug-prompt.txt"), "utf8");
  assert.match(debugLog, /session_start/);
  assert.match(promptDump, /=== Mnemoteca Debug Info ===/);
  assert.match(promptDump, /Cached Core Block Length:/);
});
