import { useCallback } from "react";

import type { HubCore } from "../core/hub";
import { drawnCard, useCardPort } from "../chat/cardsPort";
import { LIST_EVERY } from "../chat/works";
import { usePolled } from "../lib/usePolled";

// What waits for the owner's decision on this PC and in the cluster.
export function useWaitingReads(core: HubCore) {
  const held = usePolled(core.heldMessages);
  const heldTasks = usePolled(core.heldTasks);
  const heldComments = usePolled(core.heldComments);
  const addresses = usePolled(core.siteAddresses);
  const grants = usePolled(core.grantRequests);
  const asks = usePolled(core.ownerAsks);
  // The cards that wait, of this PC's bots and of cluster bots.
  const cards = usePolled(
    useCallback(async () => (await core.openCards()).map(drawnCard), [core]),
  );
  const orgCards = usePolled(
    useCallback(async () => (await core.orgCards()).map(drawnCard), [core]),
    LIST_EVERY,
  );
  const { refresh: refreshCards } = cards;
  const { refresh: refreshOrgCards } = orgCards;
  const cardAnswered = useCallback(() => {
    refreshCards();
    refreshOrgCards();
  }, [refreshCards, refreshOrgCards]);
  const cardPort = useCardPort(core, cardAnswered);
  return {
    held,
    heldTasks,
    heldComments,
    addresses,
    grants,
    asks,
    cards,
    orgCards,
    cardPort,
  };
}
