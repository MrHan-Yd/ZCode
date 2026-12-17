import assert from "node:assert/strict";
import test from "node:test";
import type { ArmsCustomEventPayload } from "@zcode/shared";
import {
  reportSessionOpenResult,
  setSessionOpenArmsReporter,
  type SessionOpenArmsReporter,
} from "../src/lib/sessionOpenArmsTelemetry.js";

test("会话打开结果上报 subscribe_ack_ms 且无 reporter 时 no-op", () => {
  setSessionOpenArmsReporter(null);
  assert.doesNotThrow(() =>
    reportSessionOpenResult({
      sessionOpenId: "open-1",
      sessionId: "session-1",
      openTrigger: "sidebar",
      openKind: "cold",
      clientMode: "desktop-continuous",
      status: "success",
      totalMs: 1234.6,
      subscribeAckMs: 2000.4,
    }),
  );

  const payloads: ArmsCustomEventPayload[] = [];
  const reporter: SessionOpenArmsReporter = {
    async reportArmsCustomEvent(payload) {
      payloads.push(payload);
      return undefined;
    },
  };
  setSessionOpenArmsReporter(reporter);
  try {
    reportSessionOpenResult({
      sessionOpenId: "open-2",
      sessionId: "session-1",
      openTrigger: "sidebar",
      openKind: "cold",
      clientMode: "desktop-continuous",
      status: "success",
      totalMs: 1234.6,
      subscribeAckMs: 2000.4,
    });
  } finally {
    setSessionOpenArmsReporter(null);
  }
  assert.equal(payloads.length, 1);
  assert.equal(payloads[0]?.properties?.subscribe_ack_ms, 2000);
  assert.equal(payloads[0]?.properties?.total_ms, 1235);
  assert.equal(payloads[0]?.properties?.renderer_prepare_ms, undefined);
});
