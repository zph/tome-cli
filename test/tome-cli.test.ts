import { describe, expect, test } from "bun:test";
import { $ } from "bun";
import { existsSync, rmSync } from "node:fs";

/*
 * TODO
 * - Add tests for compatibility mode
 * - Add tests for tome_ignore behavior
 */

const HOOK_MARKER_FILE = "/tmp/tome-hook-test.txt";

type RunResult = {
  code: number;
  out: string;
  lines: string[];
  asKeyVal: string[][];
  executable: string;
};

type Runner = (args: string) => Promise<RunResult>;

// Builds a runner for a CLI binary. `args` is parsed with shell quoting rules
// (e.g. `""` becomes an empty argument). stdout and stderr are combined, since
// cobra writes completion directives to stderr.
const runner = (executable: string, extraEnv: Record<string, string>): Runner => async (args) => {
  const v = await $`${{ raw: executable }} ${{ raw: args }} 2>&1`
    .env({ ...process.env, ...extraEnv } as Record<string, string>)
    .quiet()
    .nothrow();
  const out = v.stdout.toString().trimEnd();
  const lines = out.split("\n");
  return {
    code: v.exitCode,
    out,
    lines,
    asKeyVal: lines.map((l) => l.split("\t").map((t) => t.trim())),
    executable,
  };
};

const tome = runner("tome-cli", {
  TOME_ROOT: "examples",
  PATH: "bin:" + process.env.PATH,
});

const wrapper = runner("wrapper.sh", {
  TOME_ROOT: "examples",
  TOME_EXECUTABLE: "wrapper.sh",
  PATH: "test/bin:bin:" + process.env.PATH,
});

const runners: [string, Runner][] = [
  ["tome-cli", tome],
  ["wrapper.sh", wrapper],
];

for (const [executable, fn] of runners) {
  describe(executable, () => {
    test("top level -h", async () => {
      const { out } = await fn("-h");
      expect(out).toMatchSnapshot();
    });

    // SYMLINK-001: symlinked-foo SHALL appear in help listing
    test("top level help", async () => {
      const { lines } = await fn("help");
      expect(lines).toEqual([
        "folder bar: <arg1> <arg2>",
        "folder test-env-injection: ",
        "foo: <arg1> <arg2>",
        "symlinked-foo: <arg1> <arg2>",
        "test-hooks:",
      ]);
    });

    test("completion", async () => {
      const { asKeyVal } = await fn("__complete exec fo");
      expect(asKeyVal.slice(0, 2)).toEqual([
        ["folder", "directory"],
        ["foo", "<arg1> <arg2>"],
      ]);
    });

    test("completion folder", async () => {
      const { out } = await fn("__complete exec fold");
      expect(out).toMatchSnapshot();
    });

    test("completion nested script", async () => {
      const { out } = await fn("__complete exec folder bar");
      expect(out).toMatchSnapshot();
    });

    test("completion nested script arguments", async () => {
      const { out } = await fn(`__complete exec foo ""`);
      expect(out).toContain("--help");
    });

    test("completion for nested scripts in directory", async () => {
      const { out } = await fn(`__complete exec folder ""`);
      expect(out).toContain("test-env-injection");
      expect(out).toContain("bar");
    });

    test("completion nested script arguments if they implement --completion", async () => {
      const { lines } = await fn(`__complete exec foo ""`);
      expect(lines).toEqual([
        "--help\tHelp message for foo",
        "--query\tQuery message for foo",
        "an-argument\tArgument",
        ":4",
        "Completion ended with directive: ShellCompDirectiveNoFileComp",
      ]);
    });

    // Testing this because executing scripts is dangerous if they're not opted in
    test("completion nested script arguments does not execute script if not implementing --completion", async () => {
      const { code, lines } = await fn(`__complete exec folder bar ""`);
      expect(code).toBe(0);
      expect(lines).toEqual([
        ":4",
        "Completion ended with directive: ShellCompDirectiveNoFileComp",
      ]);
    });

    // SYMLINK-004: exec SHALL execute a symlinked script
    test("exec runs symlinked script", async () => {
      const { code, lines } = await fn("exec symlinked-foo");
      expect(code).toBe(0);
      expect(lines[0]).toBe("1");
    });

    // SYMLINK-005: help SHALL display usage for a symlinked script
    test("help shows symlinked script usage", async () => {
      const { code, out } = await fn("help symlinked-foo");
      expect(code).toBe(0);
      expect(out).toContain("<arg1> <arg2>");
      expect(out).toContain("This is a foo script");
    });

    // SYMLINK-006: completion SHALL include symlinked scripts
    test("completion includes symlinked scripts", async () => {
      const { out } = await fn("__complete exec sym");
      expect(out).toContain("symlinked-foo");
    });

    test("injects TOME_ROOT and TOME_EXECUTABLE into environment of script", async () => {
      const { code, lines } = await fn("exec folder test-env-injection");
      expect(code).toBe(0);
      expect(
        lines.filter((l) => l.startsWith("TOME_ROOT=") || l.startsWith("TOME_EXECUTABLE=")).sort(),
      ).toEqual([`TOME_ROOT=${process.cwd()}/examples`, `TOME_EXECUTABLE=${executable}`].sort());
    });

    test("hooks execute before script", async () => {
      rmSync(HOOK_MARKER_FILE, { force: true });

      const { code, lines } = await fn("exec test-hooks");
      expect(code).toBe(0);

      // Verify the test script passed (which means hooks ran successfully)
      const out = lines.join("\n");
      expect(out).toContain("SUCCESS: Sourced hook set environment variable");
      expect(out).toContain("SUCCESS: Hooks executed and created marker file");
      expect(out).toContain("All hooks tests passed!");
    });

    test("--skip-hooks flag skips hooks", async () => {
      rmSync(HOOK_MARKER_FILE, { force: true });

      // The test-hooks script should fail because HOOK_SET_VAR won't be set
      // (sourced hook didn't run)
      const { code } = await fn("exec --skip-hooks test-hooks");
      expect(code).toBe(1);

      // Marker file must not exist when hooks are skipped
      expect(existsSync(HOOK_MARKER_FILE)).toBe(false);
    });
  });
}

test("tome-cli: TOME_COMPLETION passed through as env", async () => {
  const { code, lines } = await tome(`__complete exec folder test-env-injection "a"`);
  expect(code).toBe(0);
  expect(lines.filter((l) => l.startsWith("TOME_COMPLETION"))).toEqual([
    'TOME_COMPLETION={"args":["folder","test-env-injection"],"last_arg":"test-env-injection","current_word":"a"}',
  ]);
});
