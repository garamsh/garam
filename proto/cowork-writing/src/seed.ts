import type { Lang, T } from "./i18n";
import {
  type Block,
  block,
  day,
  emptyPage,
  ME,
  newId,
  type Page,
  type PropDef,
  type State,
  type Template,
  type Value,
} from "./model";

// The built-in templates, in the language the person reads. A template
// a person saves keeps the words it was saved with.
export function builtInTemplates(t: T, lang: Lang): Template[] {
  const ko = lang === "ko";
  const status: PropDef = {
    id: "tpl-status",
    name: t("kind.status"),
    kind: "status",
  };
  const who: PropDef = {
    id: "tpl-who",
    name: ko ? "담당" : "Assignee",
    kind: "person",
  };
  const due: PropDef = {
    id: "tpl-due",
    name: ko ? "날짜" : "Date",
    kind: "date",
  };
  return [
    {
      id: "tpl-meeting",
      name: { ko: "회의록", en: "Meeting notes" },
      builtIn: true,
      page: {
        blocks: [
          block("h2", ko ? "안건" : "Agenda"),
          block("bullet", ""),
          block("h2", ko ? "나온 이야기" : "Notes"),
          block("p", ""),
          block("h2", ko ? "할 일" : "Action items"),
          block("todo", ""),
        ],
        sheet: [],
        view: "list",
        collection: false,
      },
      children: [],
    },
    {
      id: "tpl-project",
      name: { ko: "프로젝트 보드", en: "Project board" },
      builtIn: true,
      page: {
        blocks: [
          block("p", ko ? "이 일의 목표를 한 줄로." : "The goal, in one line."),
        ],
        sheet: [status, who, due],
        view: "board",
        collection: true,
        group: status.id,
      },
      children: [
        {
          title: ko ? "범위 정하기" : "Settle the scope",
          values: { [status.id]: "doing" },
        },
        {
          title: ko ? "초안 쓰기" : "Write the draft",
          values: { [status.id]: "planned" },
        },
      ],
    },
    {
      id: "tpl-schedule",
      name: { ko: "일정", en: "Schedule" },
      builtIn: true,
      page: {
        blocks: [block("p", "")],
        sheet: [due, who],
        view: "calendar",
        collection: true,
        dateProp: due.id,
      },
      children: [],
    },
    {
      id: "tpl-doc",
      name: { ko: "문서", en: "Document" },
      builtIn: true,
      page: {
        blocks: [
          block(
            "quote",
            ko ? "이 문서가 답하는 질문" : "The question this answers",
          ),
          block("h2", ko ? "배경" : "Background"),
          block("p", ""),
          block("h2", ko ? "제안" : "Proposal"),
          block("p", ""),
        ],
        sheet: [],
        view: "list",
        collection: false,
      },
      children: [],
    },
  ];
}

// A page with its fields given, ordered under its parent.
const page = (
  parent: string | null,
  order: number,
  title: string,
  fields: Partial<Page> = {},
): Page => ({
  ...emptyPage(parent, order, fields.by ?? ME),
  title,
  at: Date.now() - 1000 * 60 * (order * 37 + 5),
  ...fields,
});

const blocks = (...made: Block[]) => made;

// The sample a first visit opens on: a getting-started page, a project
// shown as a board, meetings on a calendar and a reading list.
export function sample(t: T, lang: Lang): State {
  const ko = lang === "ko";
  const pages: Page[] = [];
  const add = (p: Page) => {
    pages.push(p);
    return p;
  };

  const start = add(
    page(null, 0, ko ? "시작하기" : "Getting started", {
      blocks: blocks(
        block(
          "p",
          ko
            ? "빈 곳을 누르면 바로 씁니다. 만들기 창도, 저장 버튼도 없습니다."
            : "Click anywhere empty and write. There is no form and no Save.",
        ),
        block(
          "todo",
          ko
            ? "줄 앞에서 <b>/</b> 를 눌러 블록, 표, 할 일, 연결, 봇을 불러 보세요"
            : "Press <b>/</b> on a line for blocks, tables, to-dos, links and bots",
        ),
        block(
          "todo",
          ko
            ? "줄을 옮겨 보세요: ⋮⋮ 를 끌거나 눌러 위·아래로, 키보드로는 Alt ↑↓"
            : "Move a line: drag ⋮⋮ or press it for up and down, or Alt ↑↓ on the keyboard",
        ),
        block(
          "todo",
          ko
            ? "<b>Ctrl K</b> 하나로 찾고, 가고, 만듭니다"
            : "<b>Ctrl K</b> finds, goes and makes",
        ),
        block(
          "todo",
          ko
            ? '글을 골라 굵게, 기울임, 코드, 링크로 바꿔 보세요. <a href="#/p/{board}">링크</a>는 누르면 열리고 Ctrl+클릭은 새 탭입니다'
            : 'Select some text to make it bold, italic, code or a link. A <a href="#/p/{board}">link</a> opens on a click, and in a tab on Ctrl+click',
        ),
        block(
          "todo",
          ko
            ? "파일은 페이지에 끌어 놓고, 그림은 <b>/캔버스</b>, 채팅방은 Chat에서 만듭니다"
            : "Drop a file on the page, draw with <b>/Canvas</b>, and make a chat room in Chat",
        ),
        block(
          "p",
          ko
            ? "이 줄은 로아가 썼습니다. 봇이 쓴 줄에 손을 올리면 오른쪽에 흐리게 이름이 보입니다."
            : "Loa wrote this line. Hover a line a bot wrote and its name shows, faintly, on the right.",
          "loa",
        ),
      ),
    }),
  );

  const status: PropDef = {
    id: newId("prop"),
    name: t("kind.status"),
    kind: "status",
  };
  const who: PropDef = {
    id: newId("prop"),
    name: ko ? "담당" : "Assignee",
    kind: "person",
  };
  const due: PropDef = {
    id: newId("prop"),
    name: ko ? "마감" : "Due",
    kind: "date",
  };
  const area: PropDef = {
    id: newId("prop"),
    name: ko ? "분류" : "Area",
    kind: "select",
    options: [
      { id: newId("opt"), name: ko ? "앱" : "App" },
      { id: newId("opt"), name: ko ? "문서" : "Docs" },
      { id: newId("opt"), name: ko ? "서버" : "Server" },
    ],
  };
  const project = add(
    page(null, 1, ko ? "출시 준비" : "Launch prep", {
      blocks: blocks(
        block(
          "p",
          ko
            ? "0.1 출시까지 남은 일. 카드를 다른 칸으로 끌면 상태가 바뀝니다."
            : "What is left before 0.1. Drag a card to another column to change its status.",
        ),
      ),
      sheet: [status, who, due, area],
      view: "board",
      collection: true,
      group: status.id,
      share: [
        { who: "team-design", role: "edit" },
        { who: "scout", role: "comment" },
      ],
    }),
  );
  const task = (
    order: number,
    title: string,
    s: string,
    person: string,
    d: number,
    a: number,
    by = ME,
  ) => {
    const values: Record<string, Value> = {
      [status.id]: s,
      [who.id]: person,
      [due.id]: day(d),
      [area.id]: area.options![a].id,
    };
    return add(
      page(project.id, order, title, {
        values,
        valueBy: Object.fromEntries(Object.keys(values).map((k) => [k, by])),
        by,
      }),
    );
  };
  task(
    0,
    ko ? "첫 화면 문장 다듬기" : "Polish the first screen",
    "doing",
    ME,
    1,
    0,
  );
  const guide = task(
    1,
    ko ? "설치 안내 쓰기" : "Write the install guide",
    "planned",
    "minji",
    4,
    1,
  );
  task(
    2,
    ko ? "릴리스 노트 초안" : "Draft the release notes",
    "doing",
    "loa",
    2,
    1,
    "loa",
  );
  task(
    3,
    ko ? "서버 이전 점검" : "Check the server move",
    "waiting",
    "scout",
    6,
    2,
    "scout",
  );
  task(4, ko ? "아이콘 정리" : "Tidy the icons", "done", "minji", -2, 0);

  const when: PropDef = {
    id: newId("prop"),
    name: ko ? "날짜" : "Date",
    kind: "date",
  };
  const people: PropDef = {
    id: newId("prop"),
    name: ko ? "참석" : "With",
    kind: "person",
  };
  const meetings = add(
    page(null, 2, ko ? "회의" : "Meetings", {
      blocks: blocks(block("p", "")),
      sheet: [when, people],
      view: "calendar",
      collection: true,
      dateProp: when.id,
    }),
  );
  const meeting = (order: number, title: string, d: number, p: string) =>
    add(
      page(meetings.id, order, title, {
        values: { [when.id]: day(d), [people.id]: p },
        valueBy: { [when.id]: ME, [people.id]: ME },
        blocks: blocks(
          block("h2", ko ? "안건" : "Agenda"),
          block("bullet", ko ? "지난주 돌아보기" : "Last week"),
          block("h2", ko ? "할 일" : "Action items"),
          block("todo", ""),
        ),
      }),
    );
  meeting(0, ko ? "주간 회의" : "Weekly sync", 0, "minji");
  meeting(1, ko ? "출시 점검" : "Launch review", 3, "loa");
  meeting(2, ko ? "회고" : "Retro", -5, "minji");

  const reading = add(
    page(null, 3, ko ? "읽을거리" : "Reading", {
      share: [{ who: "minji", role: "view" }],
      restricted: true,
      blocks: blocks(block("p", ko ? "나중에 읽을 것." : "To read later.")),
      collection: true,
    }),
  );
  add(
    page(
      reading.id,
      0,
      ko ? "좋은 빈 화면의 조건" : "What makes an empty state good",
    ),
  );
  add(
    page(
      reading.id,
      1,
      ko ? "끌어서 옮기기의 손맛" : "The feel of drag and drop",
    ),
  );

  // Each bot's place is a page like any other, at the top of Cowork:
  // who it is, what it does and what it remembers, the core lines
  // here and the rest in a page inside. Its work is ordinary items.
  const homes = add(
    page(null, 4, ko ? "봇 홈" : "Bot homes", {
      botHomes: true,
      blocks: blocks(
        block(
          "p",
          ko
            ? "봇마다 홈 페이지 하나. 봇의 기억도 페이지라서 판 기록으로 되돌릴 수 있습니다."
            : "One home page per bot. A bot's memory is a page too, so its history brings any of it back.",
        ),
      ),
    }),
  );
  const home = (
    bot: string,
    order: number,
    title: string,
    about: string,
    role: string,
    memory: string[],
    detail: string,
  ) => {
    const made = add(
      // Seen and changed by its owner and itself alone until the
      // owner shares it with the organization.
      page(homes.id, order, title, {
        home: bot,
        by: bot,
        blocks: [],
        share: [{ who: bot, role: "edit" }],
        restricted: true,
      }),
    );
    const more = add(
      page(
        made.id,
        0,
        ko ? `${title}의 자세한 기억` : `${title}'s longer memory`,
        // Its memory stays with its owner and itself even when the
        // home page is shared.
        {
          by: bot,
          blocks: blocks(block("p", detail, bot)),
          share: [{ who: bot, role: "edit" }],
          restricted: true,
        },
      ),
    );
    made.blocks = blocks(
      block("p", about, bot),
      block("h2", ko ? "맡는 일" : "What it does", bot),
      block("p", role, bot),
      block("h2", ko ? "기억" : "Memory", bot),
      ...memory.map((m) => block("bullet", m, bot)),
      block("page", "", bot, { ref: more.id }),
    );
    return made;
  };
  home(
    "loa",
    0,
    ko ? "로아" : "Loa",
    ko ? "글을 쓰고 다듬는 봇입니다." : "A bot that drafts and edits.",
    ko
      ? "릴리스 노트, 안내서, 회의록 초안. 끝나면 '사람 확인 필요'로 넘깁니다."
      : "Release notes, guides and meeting drafts, handed back as 'Needs a person'.",
    ko
      ? ["문장은 짧게, 한 줄에 한 가지.", "민지는 초안에 표보다 목록을 좋아함."]
      : [
          "Short sentences, one point a line.",
          "Minji prefers lists to tables in drafts.",
        ],
    ko
      ? "0.1 릴리스 노트는 사용자에게 보이는 변화만 적기로 했다(12월 18일)."
      : "The 0.1 release notes list only what users see (Dec 18).",
  );
  home(
    "scout",
    1,
    ko ? "스카우트" : "Scout",
    ko ? "찾고 점검하는 봇입니다." : "A bot that looks things up and checks.",
    ko
      ? "서버와 공급사 점검, 사용자 의견 묶기."
      : "Server and vendor checks, grouping user notes.",
    ko
      ? ["공급사 답은 보통 이틀 걸림."]
      : ["The vendor usually answers in two days."],
    ko
      ? "서버 이전은 DNS 바꾸기 전에 백업 복원을 한 번 해 본다."
      : "Before the DNS switch, try one restore from backup.",
  );

  const msg = (who: string, minutesAgo: number, text: string) => ({
    id: newId("msg"),
    who,
    text,
    at: Date.now() - minutesAgo * 60000,
  });

  for (const b of start.blocks) b.text = b.text.replace("{board}", project.id);
  const lunch = newId("room");
  return {
    pages: Object.fromEntries(pages.map((p) => [p.id, p])),
    rootSheet: [],
    templates: [],
    versions: {},
    orgDefault: "edit",
    presence: { [project.id]: ["minji"] },
    rooms: {
      [lunch]: {
        id: lunch,
        title: ko ? "점심 메뉴" : "Lunch",
        members: [ME, "minji", "loa"],
        at: Date.now() - 30 * 60000,
      },
    },
    chats: {
      [lunch]: [
        msg(
          "minji",
          30,
          ko ? "오늘 점심 어디로 갈까요?" : "Where shall we eat today?",
        ),
      ],
      [project.id]: [
        msg(
          "minji",
          50,
          ko
            ? "릴리스 노트는 로아한테 맡겼어요."
            : "I gave the release notes to Loa.",
        ),
        msg(
          "loa",
          42,
          ko
            ? "초안을 '릴리스 노트 초안'에 쓰고 있습니다. 끝나면 '사람 확인 필요'로 넘길게요."
            : "I'm writing the draft in 'Draft the release notes', and will hand it over as 'Needs a person' when finished.",
        ),
        msg(
          "scout",
          15,
          ko
            ? "서버 이전 점검은 공급사 답을 기다리는 중이라 '기다림'으로 두었습니다."
            : "The server move waits on the vendor, so I set it to 'Waiting'.",
        ),
      ],
    },
    inbox: [
      {
        id: newId("in"),
        from: "minji",
        text: ko
          ? "다음 주 디자인 리뷰 안건 정리"
          : "Agenda for next week's design review",
        at: Date.now() - 20 * 60000,
      },
      {
        id: newId("in"),
        from: "scout",
        text: ko
          ? "베타 사용자 의견 12건 묶음"
          : "Twelve notes from beta users, grouped",
        at: Date.now() - 65 * 60000,
      },
      {
        id: newId("in"),
        from: "loa",
        text: ko
          ? "'설치 안내 쓰기'의 마감이 나흘 남았습니다."
          : "'Write the install guide' is due in four days.",
        at: Date.now() - 3 * 3600000,
        page: guide.id,
      },
    ],
  };
}
