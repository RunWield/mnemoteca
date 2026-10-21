import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const root = fileURLToPath(new URL("../", import.meta.url));
const packages = [
    { name: "opencode-mnemoteca", required: ["dist/index.js", "dist/index.d.ts"] },
    { name: "pi-mnemoteca", required: ["index.ts"] },
];

for (const { name, required } of packages) {
    test(`${name} ships its entrypoints and license from the workspace`, () => {
        const packed = JSON.parse(execFileSync("npm", [
            "pack", "--workspace", name, "--dry-run", "--json", "--ignore-scripts",
        ], { cwd: root, encoding: "utf8" }));
        assert.equal(packed.length, 1);
        assert.equal(packed[0].name, name);
        const files = packed[0].files.map((file) => file.path);
        for (const path of [...required, "package.json", "README.md", "LICENSE"]) {
            assert.ok(files.includes(path), `${name} is missing ${path}`);
        }
        assert.ok(files.every((path) => !path.includes(".test.") && !path.startsWith("node_modules/")));
        const manifest = JSON.parse(readFileSync(join(root, "packages", name, "package.json"), "utf8"));
        assert.equal(manifest.repository.url, "git+https://github.com/RunWield/mnemoteca.git");
        assert.equal(manifest.repository.directory, `packages/${name}`);
    });
}

test("Claude skill installs from its package when called outside the repository", () => {
    const home = mkdtempSync(join(tmpdir(), "mnemoteca skill home "));
    try {
        const source = join(root, "packages", "claudecode-mnemoteca");
        execFileSync("bash", [join(source, "install.sh")], {
            cwd: home,
            env: { ...process.env, HOME: home },
            encoding: "utf8",
        });
        assert.equal(
            readFileSync(join(home, ".claude", "skills", "mnemoteca", "SKILL.md"), "utf8"),
            readFileSync(join(source, "skills", "mnemoteca", "SKILL.md"), "utf8"),
        );
    } finally {
        rmSync(home, { recursive: true, force: true });
    }
});
