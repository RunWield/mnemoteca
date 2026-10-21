import path from "node:path";
import { type Plugin, tool } from "@opencode-ai/plugin";

export const MnemotecaPlugin: Plugin = async (ctx) => {
  const { directory, worktree, client } = ctx;
  const targetDir = directory || worktree || process.cwd();

  const log = {
    debug: (msg: string) =>
      client.app
        .log({ body: { service: "mnemoteca", level: "debug", message: msg } })
        .catch(() => {}),
    info: (msg: string) =>
      client.app
        .log({ body: { service: "mnemoteca", level: "info", message: msg } })
        .catch(() => {}),
    warn: (msg: string) =>
      client.app
        .log({ body: { service: "mnemoteca", level: "warn", message: msg } })
        .catch(() => {}),
    error: (msg: string) =>
      client.app
        .log({ body: { service: "mnemoteca", level: "error", message: msg } })
        .catch(() => {}),
  };

  // Strip trailing slashes but keep the root slash if it is just "/".
  let projectDir = targetDir.replace(/(.+?)\/+$/, "$1");
  const projectRaw = path.basename(projectDir);
  const project = projectRaw === "global" ? "default" : (projectRaw || "default");

  await log.debug(`Plugin loaded for project: ${project} (dir: ${targetDir})`);

  /**
   * Run the Mnemoteca CLI binary gracefully using Bun.spawn.
   * Avoid shell interpolation entirely by passing args as an array.
   */
  async function mnemoteca(...args: string[]): Promise<string> {
    await log.debug(`Executing: mnemoteca ${args.join(" ")}`);
    try {
      // @ts-ignore - Bun is globally available in the OpenCode environment.
      const proc = Bun.spawn(["mnemoteca", ...args], {
        cwd: targetDir,
        stdout: "pipe",
        stderr: "pipe",
      });

      const [stdout, stderr, exitCode] = await Promise.all([
        new Response(proc.stdout).text(),
        new Response(proc.stderr).text(),
        proc.exited,
      ]);

      if (exitCode !== 0) {
        await log.error(`Execution failed (code ${exitCode}): ${stderr}`);
        throw new Error(stderr.trim() || `mnemoteca ${args[0]} failed`);
      }

      // Mnemoteca can write output to stderr in older compatible paths. Use whichever has content.
      const output = stdout || stderr;
      await log.debug(`Execution successful. Output size: ${output.length}`);
      return output;
    }
    catch (e: unknown) {
      await log.error(`Execution error: ${e instanceof Error ? e.stack : String(e)}`);
      const msg = e instanceof Error ? e.message : String(e);
      if (
        msg.includes("not found") ||
        msg.includes("ENOENT") ||
        msg.includes("No such file")
      ) {
        return "Error: mnemoteca binary not found. Install it: https://github.com/RunWield/mnemoteca#installation";
      }
      throw e;
    }
  }

  // Auto-init the project collection (idempotent).
  try {
    // @ts-ignore - Bun is globally available in the OpenCode environment.
    await Bun.spawn(["mnemoteca", "init", "--name", project], {
      cwd: targetDir,
      stdout: "ignore", // Silence "collection already exists" logs.
      stderr: "pipe",   // Keep stderr for critical errors.
    }).exited;
    await log.info(`Ensured collection exists: ${project}`);
  }
  catch (e) {
    await log.warn(`Failed to auto-init collection: ${e}`);
  }

  return {
    tool: {
      memory_recall: tool({
        description:
          "Search project memory for relevant context, past decisions, and preferences. Core memories are strong guidance; other memories are useful, non-authoritative context. Neither overrides the user, current docs, the applicable plan, or code as evidence of implemented behavior.",
        args: {
          query: tool.schema.string().describe("Semantic search query"),
        },
        async execute(args) {
          await log.info(`Searching project memory for: ${args.query}`);
          // Quote the query to prevent SQLite FTS errors with hyphens and special characters.
          const safeQuery = `"${args.query.replaceAll('"', '""')}"`;
          const result = await mnemoteca(
            "search",
            "--name",
            project,
            "--format",
            "plain",
            safeQuery,
          );
          return result.trim() || "No memories found.";
        },
      }),

      memory_recall_global: tool({
        description:
          "Search global memory for cross-project preferences, decisions and patterns. Core is strong guidance; other memories are useful context. Neither overrides the user or current project authorities.",
        args: {
          query: tool.schema.string().describe("Semantic search query"),
        },
        async execute(args) {
          await log.info(`Searching global memory for: ${args.query}`);
          const safeQuery = `"${args.query.replaceAll('"', '""')}"`;
          const result = await mnemoteca(
            "search",
            "--global",
            "--format",
            "plain",
            safeQuery,
          );
          return result.trim() || "No global memories found.";
        },
      }),

      memory_store: tool({
        description:
          "Store current durable decisions, preferences, constraints, rationale, or reusable lessons. Omit routine release/commit/PR receipts and test counts. Core is strong guidance, not authority over the user, docs, applicable plan, or implemented code.",
        args: {
          content: tool.schema.string().describe("Concise memory to store"),
          core: tool.schema.boolean().optional().describe(
            "If true, inject this memory as strong guidance in every session, without overriding the user or current project authorities. Use sparingly."
          ),
        },
        async execute(args) {
          await log.info(`Storing project memory: ${args.content}`);
          const cmdArgs = ["add", "--name", project];
          if (args.core) {
            cmdArgs.push("--tag", "core");
          }
          cmdArgs.push(args.content);
          return (
            await mnemoteca(...cmdArgs)
          ).trim();
        },
      }),

      memory_store_global: tool({
        description:
          "Store current durable cross-project preferences, decisions, or reusable lessons. Omit routine release/commit/PR receipts and test counts. Core is strong guidance; other memories are useful context. Neither overrides the user or current project authorities.",
        args: {
          content: tool.schema.string().describe("Global memory to store"),
          core: tool.schema.boolean().optional().describe(
            "If true, inject this memory as strong guidance in every session, without overriding the user or current project authorities. Use sparingly."
          ),
        },
        async execute(args) {
          await log.info(`Storing global memory: ${args.content}`);
          // Ensure the global collection exists.
          try {
            // @ts-ignore - Bun is globally available in the OpenCode environment.
            await Bun.spawn(["mnemoteca", "init", "--global"], {
              cwd: targetDir,
              stdout: "ignore", // Silence "collection already exists" logs.
              stderr: "pipe",   // Keep stderr for critical errors.
            }).exited;
            await log.info("Ensured global collection exists.");
          }
          catch (e) {
            await log.warn(`Failed to auto-init global collection: ${e}`);
          }
          const cmdArgs = ["add", "--global"];
          if (args.core) {
            cmdArgs.push("--tag", "core");
          }
          cmdArgs.push(args.content);
          return (await mnemoteca(...cmdArgs)).trim();
        },
      }),

      memory_delete: tool({
        description:
          "Delete an outdated or incorrect memory by its document ID (shown in [brackets] in recall/list results).",
        args: {
          id: tool.schema.number().describe("Document ID to delete"),
        },
        async execute(args) {
          await log.info(`Deleting memory document ID: ${args.id}`);
          return (await mnemoteca("delete", String(args.id))).trim();
        },
      }),
    },

    // Inject memory instructions into compaction so they survive context window resets.
    "experimental.session.compacting": async (_input, output) => {
      output.context.push(`## Persistent Memory (Mnemoteca)

You have persistent memory tools: memory_recall, memory_store, memory_delete,
memory_recall_global, memory_store_global.

Memory authority and quality:
- Core memories are strong guidance; other memories are useful, non-authoritative context. Neither overrides the user, current project documentation, the applicable plan, or code as evidence of implemented behavior. Resolve conflicts against those authorities and distinguish intended requirements from delivered behavior.
- Store only current, durable decisions, preferences, constraints, rationale, and reusable lessons. Do not store routine release dates, commit hashes, completed PR inventories, one-off test counts, or task-completion receipts. Extract a durable lesson when one exists; otherwise store nothing.
- Keep history only when it explains a still-relevant decision. State the current rule directly rather than quoting an obsolete claim beside a correction. Correct or remove outdated memories; do not present unverified recollections or proposed work as current facts.
- Search memory when past context would help answer the user's request. Project memories take precedence over global defaults within the authority limits above.
- Add and verify any current replacement before deleting its source. Recall results include document IDs in square brackets; pass the numeric ID to memory_delete.
- Use core only for critical, always-relevant guidance, and global variants for cross-project preferences. Neither scope nor injection changes authority.
- At session completion, store a memory only if new durable understanding meets this policy; otherwise store nothing.`);
    },
  };
};
