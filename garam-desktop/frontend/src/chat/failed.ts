import type { Word } from "../messages.en";

// What an organization's bot's task failed for, by the reason its answer
// holds. Its key is the organization's, so the reader is sent to who
// keeps it.
const FAILED = {
  balanceEmpty: "transcript.orgBalanceEmpty",
  credentialRefused: "transcript.orgKeyRefused",
  usageLimit: "transcript.orgUsageLimit",
} as const;

// The words of a reason, none for one this app does not know.
export function failedWord(reason: string | undefined): Word | undefined {
  return FAILED[(reason ?? "") as keyof typeof FAILED];
}
