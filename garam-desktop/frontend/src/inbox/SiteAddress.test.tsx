import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { GrantRequest, HubCore, Secret, SiteAddress } from "../core/hub";
import { SecretKind, SecretState } from "../core/hub";
import { GrantAsk } from "./GrantAsk";
import { Inbox } from "./Inbox";
import { Secrets } from "../settings/Secrets";
import { isOf } from "./SiteAddress";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const NAS: Secret = {
  id: "nas",
  name: "NAS",
  kind: SecretKind.KindHTTP,
  allowedModels: [],
  limits: { tokensPerDay: 0 },
  sites: ["nas.example:8443"],
  uses: [],
  unread: false,
};

const address = (over: Partial<SiteAddress>): SiteAddress => ({
  host: "nas.example",
  confirmed: [],
  found: [],
  barred: [],
  taken: false,
  ...over,
});

const changed = address({ confirmed: ["10.1.0.5"], found: ["10.1.0.6"] });
const fresh = address({ found: ["10.1.0.6"] });
const done = { state: SecretState.SecretDone, detail: "", secret: NAS };

// A hub whose list of addresses is all, until one of them is answered.
const hub = (all: SiteAddress[], over: Partial<HubCore> = {}) => {
  let kept = all;
  const answered = vi.fn(async (_host: string, _addresses?: string[]) => {
    kept = [];
  });
  return {
    answered,
    core: stubCore({
      siteAddresses: async () => kept,
      confirmSite: answered,
      siteTold: answered,
      ...over,
    }),
  };
};

const toNotifications = async () =>
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));

test("the Inbox shows the address before and now, and confirms the one shown", async () => {
  const { core, answered } = hub([changed]);
  render(<Inbox core={core} />);
  await toNotifications();
  fireEvent.click(
    await screen.findByRole("button", {
      name: /The address of nas.example changed/,
    }),
  );
  const opened = screen.getByRole("region", { name: "Opened" });
  expect(opened.textContent).toContain("Confirmed address10.1.0.5");
  expect(opened.textContent).toContain("Address now10.1.0.6");
  fireEvent.click(
    within(opened).getByRole("button", { name: "Confirm this address" }),
  );

  await waitFor(() =>
    expect(answered).toHaveBeenCalledWith("nas.example", ["10.1.0.6"]),
  );
  await waitFor(() =>
    expect(screen.queryByText("The address of nas.example changed")).toBeNull(),
  );
});

test("the Inbox lists no name that asks nothing of the owner", async () => {
  const { core } = hub([
    address({ confirmed: ["10.1.0.5"] }),
    address({ host: "blocked.example", barred: ["0.0.0.0"] }),
    fresh,
  ]);
  render(<Inbox core={core} />);
  await toNotifications();

  await screen.findByRole("button", {
    name: /Confirm the address of nas.example/,
  });
  expect(screen.queryByText(/The address for/)).toBeNull();
  expect(screen.queryByText(/Nothing can be sent/)).toBeNull();
});

test("a secret's card says what became of its sites' addresses", async () => {
  const { core, answered } = hub(
    [address({ confirmed: ["10.1.0.5"], taken: true })],
    { secrets: async () => [NAS] },
  );
  render(<Secrets core={core} />);
  const card = await screen.findByRole("article", { name: "NAS" });
  await within(card).findByText("The address for nas.example is set");
  fireEvent.click(within(card).getByRole("button", { name: "OK" }));

  await waitFor(() => expect(answered).toHaveBeenCalledWith("nas.example"));
});

test("an address no one can confirm has no button to confirm it", async () => {
  const { core } = hub([address({ barred: ["127.0.0.1"] })], {
    secrets: async () => [NAS],
  });
  render(<Secrets core={core} />);
  const card = await screen.findByRole("article", { name: "NAS" });
  await within(card).findByText("Nothing can be sent to nas.example");
  expect(within(card).queryByRole("button", { name: /Confirm|OK/ })).toBeNull();
});

test("what was taken is told though nothing can be sent there now", async () => {
  const { core, answered } = hub([
    address({ confirmed: ["10.1.0.5"], barred: ["0.0.0.0"], taken: true }),
  ]);
  render(<Inbox core={core} />);
  await toNotifications();
  fireEvent.click(
    await screen.findByRole("button", {
      name: /Nothing can be sent to nas.example/,
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "OK" }));

  await waitFor(() => expect(answered).toHaveBeenCalledWith("nas.example"));
});

test("the address of a service with no secret shows above the secrets", async () => {
  const { core } = hub(
    [address({ host: "service.example", found: ["10.1.0.9"] })],
    {
      secrets: async () => [NAS],
    },
  );
  render(<Secrets core={core} />);
  await screen.findByText("Confirm the address of service.example");
  expect(
    screen.getByRole("article", { name: "NAS" }).textContent,
  ).not.toContain("service.example");
});

test("adding a secret first shows the addresses inside a network", async () => {
  const addSecret = vi.fn(async () => done);
  const { core, answered } = hub([], {
    checkSites: async () => [fresh],
    addSecret,
  });
  render(<Secrets core={core} />);
  fireEvent.click(await screen.findByRole("button", { name: "New secret" }));
  const form = screen.getByRole("form", { name: "New secret" });
  const type = (label: string, value: string) =>
    fireEvent.change(within(form).getByLabelText(label), { target: { value } });
  type("Kind", SecretKind.KindHTTP);
  type("Name", "NAS");
  type("Value", "fake-test-value-not-a-key");
  type("Allowed sites", "nas.example:8443");
  fireEvent.click(within(form).getByRole("button", { name: "Add secret" }));

  await within(form).findByRole("button", {
    name: "Confirm the address and add",
  });
  expect(form.textContent).toContain("10.1.0.6");
  expect(addSecret).not.toHaveBeenCalled();
  // Other sites are looked up anew.
  type("Allowed sites", "nas.example");
  fireEvent.click(within(form).getByRole("button", { name: "Add secret" }));
  fireEvent.click(
    await within(form).findByRole("button", {
      name: "Confirm the address and add",
    }),
  );

  await waitFor(() =>
    expect(answered).toHaveBeenCalledWith("nas.example", ["10.1.0.6"]),
  );
  expect(addSecret).toHaveBeenCalledTimes(1);
});

test("changing a secret's sites first shows the addresses inside a network", async () => {
  const changeSecret = vi.fn(async () => done);
  const { core, answered } = hub([], {
    secrets: async () => [NAS],
    checkSites: async () => [fresh],
    changeSecret,
  });
  render(<Secrets core={core} />);
  const card = await screen.findByRole("article", { name: "NAS" });
  fireEvent.click(within(card).getByRole("button", { name: "Edit sites" }));
  fireEvent.click(within(card).getByRole("button", { name: "Save" }));
  const confirm = await within(card).findByRole("button", {
    name: "Confirm the address and save",
  });
  expect(changeSecret).not.toHaveBeenCalled();
  fireEvent.click(confirm);

  await waitFor(() =>
    expect(answered).toHaveBeenCalledWith("nas.example", ["10.1.0.6"]),
  );
  expect(changeSecret).toHaveBeenCalledTimes(1);
});

test("a bot is given a secret once the owner read its sites' addresses", async () => {
  const approveGrantRequest = vi.fn(async () => {});
  const checkSites = vi.fn(async () => [fresh]);
  const { core, answered } = hub([], {
    secrets: async () => [NAS],
    checkSites,
    approveGrantRequest,
  });
  const over = vi.fn();
  render(
    <GrantAsk
      core={core}
      request={
        {
          id: "r1",
          principal: "ada",
          action: "secret.use",
          resource: "nas",
        } as GrantRequest
      }
      title="Ada asks"
      done={over}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Grant" }));
  const confirm = await screen.findByRole("button", {
    name: "Confirm the address and grant",
  });
  expect(checkSites).toHaveBeenCalledWith(["nas.example:8443"]);
  expect(approveGrantRequest).not.toHaveBeenCalled();
  expect(over).not.toHaveBeenCalled();
  await waitFor(() =>
    expect((confirm as HTMLButtonElement).disabled).toBe(false),
  );
  fireEvent.click(confirm);

  await waitFor(() => expect(over).toHaveBeenCalled());
  expect(answered).toHaveBeenCalledWith("nas.example", ["10.1.0.6"]);
  expect(approveGrantRequest).toHaveBeenCalledWith("r1");
});

test("tells the name of a site from any other", () => {
  const of = (host: string, site: string) => isOf(address({ host }), [site]);
  expect(of("nas.example", "nas.example")).toBe(true);
  expect(of("nas.example", "nas.example:8443")).toBe(true);
  expect(of("a.nas.example", "*.nas.example")).toBe(true);
  expect(of("::1", "[::1]:8443")).toBe(true);
  expect(of("a.nas.example", "nas.example")).toBe(false);
  expect(of("nas.example", "*.nas.example")).toBe(false);
  expect(of("xnas.example", "*.nas.example")).toBe(false);
});
