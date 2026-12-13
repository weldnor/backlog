import { describe, expect, it } from "vitest";

import data from "../../testdata/tokens.json";
import { parseDraft, type ParsedDraft } from "./tokens";

// The cases live in testdata/tokens.json, which internal/tokens (Go) reads
// too, so the TUI's capture and the web UI's draft parse a line identically.
interface Fixture {
  name: string;
  input: string;
  want: ParsedDraft;
}

const fixtures: { capture: Fixture[] } = data;

describe("parseDraft", () => {
  it("has fixtures to run", () => {
    expect(fixtures.capture.length).toBeGreaterThan(0);
  });

  for (const f of fixtures.capture) {
    it(f.name, () => {
      expect(parseDraft(f.input)).toEqual(f.want);
    });
  }
});
