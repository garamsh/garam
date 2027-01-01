import type { linuxEn } from "./messages.linux.en";

export const linuxKo: Record<keyof typeof linuxEn, string> = {
  "linux.title": "봇을 쓸 준비를 해 주세요",
  "linux.body":
    "봇은 이 PC의 파일과 분리된 공간에서 일합니다. 처음 한 번만 {size}를 받습니다.",
  "linux.only": "봇은 이 PC의 파일과 분리된 공간에서 일합니다.",
  "linux.bodyRoom": "디스크에 빈 자리가 {need} 이상 있어야 합니다.",
  "linux.start": "준비하기",
  "linux.low": "디스크에 빈 자리가 모자라 봇이 새 일을 시작하지 못합니다",
  "linux.lowAbout":
    "하던 일도 지금 실행 중인 명령까지만 합니다. {more}를 더 비우면 봇이 다시 일할 수 있습니다.",
  "linux.full": "디스크가 거의 차서 봇을 껐습니다",
  "linux.fullAbout": "{more}를 더 비우면 봇이 저절로 다시 켜집니다.",
  "linux.here": "이 PC에서도 봇을 쓸 준비를 해 주세요",
  "linux.hereAbout":
    "봇은 이 PC의 파일과 분리된 공간에서 일합니다. 처음 한 번만 {size}를 받습니다.",
  "linux.doing": "봇을 쓸 준비를 하는 중입니다",
  "linux.got": "{done} / {all}",
  "linux.stop": "그만두기",
  "linux.starting": "켜는 중…",
  "linux.failed": "봇을 쓸 준비를 마치지 못했습니다",
  "linux.again": "다시 시도",
  "linux.offline":
    "인터넷에 연결할 수 없습니다. 연결을 확인하고 다시 시도해 주세요.",
  "linux.room":
    "디스크에 빈 자리가 모자랍니다. {more}를 더 비우고 다시 시도해 주세요.",
  "linux.unverified":
    "받은 파일이 garam이 만든 것으로 확인되지 않아 지웠습니다. 다시 시도하면 새로 받습니다.",
  "linux.notStarted":
    "봇이 일할 분리된 공간이 켜지지 않았습니다. 다시 시도해 주세요.",
  "linux.appTooOld": "garam을 업데이트한 뒤 다시 시도해 주세요.",
  "linux.notEnded":
    "봇이 쓰던 분리된 공간을 끄지 못했습니다. 거둔 권한이 아직 쓰일 수 있습니다. 다시 끄는 중입니다.",
  "linux.row": "봇이 일하는 분리된 공간",
  "linux.rowGet": "처음 한 번만 {size}를 받습니다.",
  "linux.rowReady": "준비됨, {size}",
  "linux.max": "봇이 쓸 수 있는 디스크 크기",
  "linux.maxAbout":
    "처음부터 이만큼 차지하지는 않고, 봇이 쓰면서 이 크기까지 커집니다. 늘릴 수만 있고 줄일 수는 없습니다.",
  "linux.maxNone":
    "처음부터 이만큼 차지하지는 않고, 봇이 쓰면서 이 크기까지 커집니다. 지금은 이 PC에 빈 자리가 모자라 더 늘릴 수 없습니다.",
  "linux.maxAsk": "디스크 크기를 {size}로 늘릴까요?",
  "linux.maxWarn":
    "한번 늘리면 {now}로 다시 줄일 수 없습니다. 늘리는 동안 봇이 잠시 멈춥니다.",
  "linux.maxGrow": "늘리기",
  "linux.growing": "늘리는 중…",
  "linux.growFailed": "크기를 늘리지 못했습니다. 다시 시도해 주세요.",
  "linux.keep": "이 PC에 로그인하면 봇도 일하기",
  "linux.keepAbout": "끄면 garam을 열 때까지 봇이 일하지 않습니다.",
  "linux.keepBlocked":
    "macOS가 막아 두어 garam을 열 때까지 봇이 일하지 않습니다. 시스템 설정의 일반 > 로그인 항목에서 garam을 켜 주세요.",
  "linux.keepOpen": "시스템 설정 열기",
  "linux.shutTitle": "AI 로그인을 열 수 없어 봇을 켜지 않았습니다",
  "linux.shutBody":
    "로그인을 여는 키가 이 PC에 없거나 맞지 않습니다. 새로 로그인하면 봇이 다시 일합니다. 봇이 하던 일은 그대로 있고, 예전 로그인은 지우지 않고 따로 둡니다.",
  "linux.shutSign": "새로 로그인하기",
  "linux.old": "열 수 없는 예전 AI 로그인",
  "linux.oldAbout": "{date}에 따로 둠, {size}",
  "linux.oldRemove": "지우기",
  "linux.wipe": "이 PC에서 봇의 것 모두 지우기",
  "linux.wipeAbout":
    "이 PC의 봇과 봇이 하던 일의 파일, AI 로그인, 분리된 공간을 지웁니다.",
  "linux.wipeOpen": "모두 지우기",
  "linux.wipeAsk": "이 PC에서 봇의 것을 모두 지울까요?",
  "linux.wipeWarn": "일하던 봇은 멈추고, 지운 것은 되돌릴 수 없습니다.",
  "linux.wipeWork": "이 PC의 봇과 봇이 하던 일의 파일",
  "linux.wipeLogins": "AI 로그인",
  "linux.wipeSpace": "분리된 공간",
  "linux.wipeOrgs":
    "이 Mac에서 일하던 조직 봇 {count}개는 다시 가져올 때까지 일하지 않습니다.",
  "linux.wipeStays":
    "봇과 나눈 채팅, 내 문서, garam 계정과 조직의 것은 그대로 남습니다.",
  "linux.cancel": "취소",
  "linux.wiping": "지우는 중…",
  "linux.stuck": "다 지우지 못했습니다. 다시 시도해 주세요.",
  "linux.stuckBots":
    "다 지우지 못했습니다. 남은 봇: {names}. 다시 시도해 주세요.",
  "linux.andMore": "{names} 외 {count}개",
};
