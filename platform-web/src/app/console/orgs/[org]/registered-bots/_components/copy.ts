import type { Locale } from "@/lib/locale";

/** The words of the registered-bot screens, one entry for each. */
const EN = {
  title: "Registered bots",
  description:
    "Personal bots members have offered this organization. Only a bot's SOUL crosses; nothing here blocks a bot for where it runs.",
  active: "Registered",
  requests: "Requests and invitations",
  none: "No bot is registered with this organization.",
  noneOpen: "No request or invitation is open.",
  colName: "Bot",
  colOwner: "Owner",
  colState: "State",
  colPlace: "Where it runs",
  colIsolation: "Isolation",
  colChanged: "Place changed",
  review: "Review",
  "state.requested": "Requested",
  "state.invited": "Invited",
  "state.active": "Active",
  "state.ended": "Ended",
  "runsOn.member_pc": "A member PC",
  "runsOn.cluster": "A cluster",
  "runsOn.unset": "Not said yet",
  "isolation.isolated": "Isolated",
  "isolation.on_this_pc": "On this PC as is",
  "isolation.unset": "Not said yet",
  "notice.member_pc":
    "Runs on a member PC; the PC owner and their personal bot can open it.",
  "notice.cluster":
    "Runs on a cluster; only the organization's admins can enter.",
  placeChanged: "Where it runs changed after it was accepted, on",
  invite: "Invite a member's bot",
  inviteTitle: "Invite a member to register a bot",
  inviteBody:
    "The member answers by attaching the bot's SOUL, and an administrator reads it before it is accepted.",
  inviteMember: "Member",
  inviteName: "Bot name",
  inviteConfirm: "Send invitation",
  invitePending: "Sending…",
  inviteDismiss: "Do not invite",
  inviteRefused: "Choose a member and name the bot.",
  soul: "SOUL",
  soulUnread: "The SOUL is not shown to you.",
  soulVersion: "SOUL version",
  accept: "Accept bot",
  acceptTitle: "Accept this bot?",
  acceptBody:
    "You accept SOUL version {version} as read here. If its owner revises it first, the acceptance is refused.",
  acceptPending: "Accepting…",
  acceptDismiss: "Not yet",
  refuse: "Refuse bot",
  refuseTitle: "Refuse this bot?",
  refuseBody: "The request ends. Its owner can offer the bot again.",
  refusePending: "Refusing…",
  refuseDismiss: "Keep it open",
  end: "End registration",
  endTitle: "End this registration?",
  endBody: "The bot stops being registered. Its record and mail are kept.",
  endPending: "Ending…",
  endDismiss: "Keep it",
  waitingOwner: "Waiting for the owner to answer the invitation.",
  readRefused: "You cannot read this organization's registered bots.",
  unreachable: "garam did not answer, so the bots are not shown.",
  noLonger: "This registration is not there.",
  back: "Registered bots",
} as const;

export type Copy = Record<keyof typeof EN, string>;

const KO: Copy = {
  title: "등록된 봇",
  description:
    "구성원이 이 조직에 제공한 개인 봇입니다. 봇의 SOUL만 넘어가며, 봇이 어디서 실행되는지를 이유로 막지 않습니다.",
  active: "등록됨",
  requests: "요청과 초대",
  none: "이 조직에 등록된 봇이 없습니다.",
  noneOpen: "열려 있는 요청이나 초대가 없습니다.",
  colName: "봇",
  colOwner: "소유자",
  colState: "상태",
  colPlace: "실행 위치",
  colIsolation: "격리",
  colChanged: "위치 변경",
  review: "검토",
  "state.requested": "요청됨",
  "state.invited": "초대함",
  "state.active": "활성",
  "state.ended": "종료됨",
  "runsOn.member_pc": "구성원의 PC",
  "runsOn.cluster": "클러스터",
  "runsOn.unset": "아직 알 수 없음",
  "isolation.isolated": "격리됨",
  "isolation.on_this_pc": "이 PC에서 그대로 실행",
  "isolation.unset": "아직 알 수 없음",
  "notice.member_pc":
    "구성원의 PC에서 실행됩니다. PC 소유자와 그의 개인 봇이 열 수 있습니다.",
  "notice.cluster":
    "클러스터에서 실행됩니다. 조직의 관리자만 들어갈 수 있습니다.",
  placeChanged: "수락한 뒤 실행 위치가 바뀐 때:",
  invite: "구성원의 봇 초대",
  inviteTitle: "구성원에게 봇 등록을 초대합니다",
  inviteBody:
    "구성원이 봇의 SOUL을 붙여 답하면, 관리자가 읽은 뒤에 수락합니다.",
  inviteMember: "구성원",
  inviteName: "봇 이름",
  inviteConfirm: "초대 보내기",
  invitePending: "보내는 중…",
  inviteDismiss: "초대하지 않음",
  inviteRefused: "구성원을 고르고 봇 이름을 입력하세요.",
  soul: "SOUL",
  soulUnread: "이 SOUL은 보여 드릴 수 없습니다.",
  soulVersion: "SOUL 버전",
  accept: "봇 수락",
  acceptTitle: "이 봇을 수락할까요?",
  acceptBody:
    "여기서 읽은 SOUL 버전 {version}을 수락합니다. 그 전에 소유자가 고치면 수락은 거절됩니다.",
  acceptPending: "수락하는 중…",
  acceptDismiss: "나중에",
  refuse: "봇 거절",
  refuseTitle: "이 봇을 거절할까요?",
  refuseBody: "요청이 끝납니다. 소유자는 봇을 다시 제공할 수 있습니다.",
  refusePending: "거절하는 중…",
  refuseDismiss: "열어 둠",
  end: "등록 종료",
  endTitle: "이 등록을 종료할까요?",
  endBody: "봇이 더는 등록된 상태가 아닙니다. 기록과 메일은 남습니다.",
  endPending: "종료하는 중…",
  endDismiss: "유지",
  waitingOwner: "소유자가 초대에 답하기를 기다리는 중입니다.",
  readRefused: "이 조직의 등록된 봇을 읽을 수 없습니다.",
  unreachable: "garam이 응답하지 않아 봇을 보여 드릴 수 없습니다.",
  noLonger: "이 등록은 없습니다.",
  back: "등록된 봇",
};

const COPY: Record<Locale, Copy> = { en: EN, ko: KO };

/** The words of one language. */
export function copyFor(locale: Locale): Copy {
  return COPY[locale];
}

/** A word with its `{name}` slots filled. */
export function fill(text: string, values: Record<string, string>): string {
  return text.replace(/\{(\w+)\}/g, (_, key: string) => values[key] ?? "");
}
