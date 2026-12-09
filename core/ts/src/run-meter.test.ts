// The run's step count (NUR529): the TS twin of core/go/run_meter_test.go.
//
// core/spec's steps.tsv holds what a run does under a count — a run inside
// it answers, one past it is refused, and every scope's steps add up. What a
// row cannot show is the meter's life on the registry: that it starts with
// the run and ends with it, refused or not, so the next run has a count of
// its own; that a check pass the host runs starts none; and what the limit's
// setter makes of a count below one.

import { describe, it } from "node:test";
import { strict as assert } from "node:assert";

import { canon } from "./canon.ts";
import { Engine } from "./engine.ts";
import { BoruError } from "./error.ts";
import { Registry } from "./registry.ts";
import { TInteger } from "./type.ts";
import {
  newCloseParen,
  newInteger,
  newOpenParen,
  newWord,
  Value,
} from "./value.ts";

function fixture(): Registry {
  const r = new Registry();
  r.registerNativeFunc({
    name: "addq",
    signatures: [
      {
        args: [TInteger, TInteger],
        returns: [TInteger],
        barrierPos: 2,
        handler: (a: Value[]): Value[] => [
          newInteger(a[0]!.asInteger() + a[1]!.asInteger()),
        ],
      },
    ],
  } as never);
  return r;
}

/** `addq 1 2`: two steps — the word, then the answer it leaves. */
const call = (): Value[] => [newWord("addq"), newInteger(1n), newInteger(2n)];

/** `( addq 1 2 )` n times: each group a run of its own, nested in the one. */
function groups(n: number): Value[] {
  const out: Value[] = [];
  for (let i = 0; i < n; i++) out.push(newOpenParen(), ...call(), newCloseParen());
  return out;
}

const run = (r: Registry, input: Value[]): string =>
  canon(new Engine(r).run(input));

function refusal(r: Registry, input: Value[]): BoruError {
  try {
    run(r, input);
  } catch (e) {
    assert.ok(e instanceof BoruError);
    return e;
  }
  assert.fail("the run was not refused");
}

describe("the run's step count", () => {
  it("answers a run inside its count", () => {
    const r = fixture();
    r.setRunStepLimit(100);
    assert.equal(run(r, call()), "3");
  });

  it("refuses a run past its count, naming the run's limit", () => {
    const r = fixture();
    r.setRunStepLimit(1);
    const e = refusal(r, call());
    assert.equal(e.code, "evaluation_limit");
    assert.match(e.message, /run's step limit of 1\b/);
  });

  it("counts every scope's steps together", () => {
    // Each group is a run of its own, and takes a few steps; no group comes
    // near the count, and all of them together pass it.
    const r = fixture();
    r.setRunStepLimit(30);
    assert.equal(refusal(r, groups(30)).code, "evaluation_limit");
    r.setRunStepLimit(2000);
    assert.equal(run(r, groups(30)), Array(30).fill("3").join(" "));
  });

  it("gives each run a count of its own", () => {
    // The meter ends with the run that started it: three runs of two steps
    // each on one registry all answer under a count of five.
    const r = fixture();
    r.setRunStepLimit(5);
    for (let i = 0; i < 3; i++) assert.equal(run(r, call()), "3");
    assert.equal(r.meter, undefined);
  });

  it("ends the meter with a run it refused", () => {
    const r = fixture();
    r.setRunStepLimit(30);
    refusal(r, groups(30));
    assert.equal(r.meter, undefined);
    assert.equal(run(r, call()), "3");
  });

  it("bounds nothing by default, or below one", () => {
    const r = fixture();
    assert.equal(r.getRunStepLimit(), 0);
    assert.equal(run(r, groups(30)), Array(30).fill("3").join(" "));
    r.setRunStepLimit(-5);
    assert.equal(r.getRunStepLimit(), 0);
    r.setRunStepLimit(2.7);
    assert.equal(r.getRunStepLimit(), 2);
  });
});

describe("the run meter on the registry", () => {
  it("is started by the outermost run and shared by the runs in it", () => {
    const r = fixture();
    r.setRunStepLimit(10);
    r.enterRun();
    const m = r.meter;
    assert.deepEqual(m, { limit: 10, used: 0 });
    r.enterRun();
    assert.equal(r.meter, m, "a nested run starts no meter of its own");
    r.leaveRun();
    assert.equal(r.meter, m, "and its leaving does not end the run's");
    r.leaveRun();
    assert.equal(r.meter, undefined);
  });

  it("is started by no check pass the host runs", () => {
    const r = fixture();
    r.setRunStepLimit(10);
    const end = r.check.begin();
    r.enterRun();
    assert.equal(r.meter, undefined);
    r.leaveRun();
    end();
    r.enterRun();
    assert.notEqual(r.meter, undefined, "the program's run after it is metered");
    r.leaveRun();
  });

  it("is started by no run when no limit is set", () => {
    const r = fixture();
    r.enterRun();
    assert.equal(r.meter, undefined);
    r.leaveRun();
  });

  it("keeps the limit a run started with", () => {
    const r = fixture();
    r.setRunStepLimit(10);
    r.enterRun();
    r.setRunStepLimit(3);
    assert.equal(r.meter?.limit, 10);
    r.leaveRun();
    r.enterRun();
    assert.equal(r.meter?.limit, 3);
    r.leaveRun();
  });
});
