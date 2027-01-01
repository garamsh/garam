import { expect, it } from "vitest";

import { AvailabilityStatus } from "../core/hub";
import { availabilityState } from "./placedState";

// The states the console draws for the same judgement.
it.each([
  [AvailabilityStatus.StatusTrue, "Available", "working"],
  [AvailabilityStatus.StatusTrue, "Running", "working"],
  [AvailabilityStatus.StatusFalse, "Queued", "starting"],
  [AvailabilityStatus.StatusFalse, "WaitingForWorkspace", "starting"],
  [AvailabilityStatus.StatusFalse, "DiskFull", "stopped"],
  [AvailabilityStatus.StatusFalse, "NotFromGaram", "stopped"],
  [AvailabilityStatus.StatusFalse, "Paused", "stopped"],
  [AvailabilityStatus.StatusFalse, "BotInvalid", "setupFailed"],
  [AvailabilityStatus.StatusFalse, "EgressLimit", "notResponding"],
  [AvailabilityStatus.StatusUnknown, "PlaceUnreachable", "placeOffline"],
  [AvailabilityStatus.StatusUnknown, "ReportStale", "notResponding"],
  [AvailabilityStatus.StatusUnknown, "NotReported", "noReport"],
])("shows %s for %s as %s", (status, reason, state) => {
  expect(availabilityState({ status, reason })).toBe(state);
});
