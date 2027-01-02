import type { enginesEn } from "./messages.engines.en";

export const enginesKo: Record<keyof typeof enginesEn, string> = {
  "getEngine.nameKept":
    "이름은 적어 두었습니다. 봇을 만들려면 AI를 하나 받아 주세요.",
  "getEngine.thenSignIn": "다 받으면 로그인으로 이어집니다.",
  "getEngine.get": "받기",
  "getEngine.one": "봇이 쓸 AI를 하나 받아 주세요.",
  "getEngine.from": "{maker}에서 {size}를 받습니다.",
  "getEngine.codex": "Codex와 연결 프로그램 {size}를 받습니다.",
  "getEngine.terms": "약관",
  "getEngine.getting": "{engine} 받는 중",
  "getEngine.got": "{done} / {all}",
  "getEngine.stop": "그만두기",
  "getEngine.installing": "설치하는 중…",
  "getEngine.offline":
    "인터넷에 연결할 수 없습니다. 연결을 확인하고 다시 시도해 주세요.",
  "getEngine.room":
    "디스크에 빈 자리가 모자랍니다. 자리를 비우고 다시 시도해 주세요.",
  "getEngine.unverified":
    "받은 파일을 확인하지 못해 지웠습니다. 다시 시도해 주세요.",
  "getEngine.failed": "{engine} 받기를 마치지 못했습니다. 다시 시도해 주세요.",
  "getEngine.refused":
    "받는 곳에서 파일을 받지 못했습니다. 잠시 뒤 다시 시도해 주세요.",
  "getEngine.update": "garam을 새 버전으로 업데이트하면 받을 수 있습니다.",
  "getEngine.cancel": "취소",
  "getEngine.again": "다시 시도",
  "getEngine.done": "다 받았습니다. 로그인하면 봇이 쓸 수 있습니다.",
  "getEngine.doneSwitch":
    "다 받았습니다. 이제 이 봇의 엔진으로 바꿀 수 있습니다.",
  "getEngine.needed": "받아야 함",
};
