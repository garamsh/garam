// The roles a bot is made with: each one's words in both languages, the
// connectors it suggests and the automation it offers first. A role fills
// in a bot's name and instructions alone. What it suggests is given only
// where the person selects it.

export type Locale = "ko" | "en";

type Both = Record<Locale, string>;

export type RoleKey =
  | "support"
  | "sales"
  | "books"
  | "marketing"
  | "recruiting"
  | "research"
  | "operations"
  | "engineering"
  | "custom";

// The results a role's first automation may be allowed beside its
// answer. Mail is not among them: no role sends it by itself.
export type Output = "document" | "todo";

export interface Role {
  key: RoleKey;
  name: Both;
  line: Both;
  // Absent for the role a person writes.
  botName?: Both;
  instructions?: Both;
  // The skills of the public list the role suggests, by their ids there.
  skills: string[];
  // `key` is the service, in lower case; each app finds its own
  // connector of it.
  connectors: { key: string; name: string; line: Both }[];
  // `days` are of the week, Sunday 0; `at` is a time of the day.
  // `outputs` are what the task makes; `uses`, the `key` of each
  // connector it works with where the person selects it.
  automation?: {
    days: number[];
    at: string;
    when: Both;
    task: Both;
    outputs: Output[];
    uses: string[];
  };
}

export const ROLES: readonly Role[] = [
  {
    key: "support",
    name: { ko: "고객 응대", en: "Customer support" },
    line: {
      ko: "안내 문서를 보고 고객 질문에 답합니다",
      en: "Answers customer questions from your guides",
    },
    botName: { ko: "새봄", en: "support-desk" },
    instructions: {
      ko: "읽을 수 있는 문서를 보고 고객 질문에 답합니다. 확실하지 않으면 짐작하지 않습니다. 할 일로 담당자에게 넘기고, 고객에게는 언제까지 답할지 알립니다.",
      en: "Answer customer questions from the documents you can read. If you are not sure, do not guess. Hand the question to the support team as a task and tell the customer when to expect an answer.",
    },
    skills: ["support-refund", "support-weekly"],
    connectors: [
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "메시지를 받고 보냅니다",
          en: "Sends and receives messages",
        },
      },
      {
        key: "hubspot",
        name: "HubSpot",
        line: {
          ko: "고객과 거래를 찾아봅니다",
          en: "Look up contacts and deals",
        },
      },
      {
        key: "notion",
        name: "Notion",
        line: { ko: "안내 문서를 읽습니다", en: "Read the support guides" },
      },
    ],
    automation: {
      days: [1, 2, 3, 4, 5],
      at: "09:00",
      when: { ko: "평일 09:00", en: "Every weekday at 9:00 AM" },
      task: {
        ko: "어제 들어온 질문을 정리합니다",
        en: "Summarize the questions that came in since yesterday",
      },
      outputs: [],
      uses: ["slack", "hubspot"],
    },
  },
  {
    key: "sales",
    name: { ko: "영업", en: "Sales" },
    line: {
      ko: "견적서를 쓰고 문의한 회사에 다시 연락합니다",
      en: "Drafts quotes and follows up with leads",
    },
    botName: { ko: "한결", en: "sales-desk" },
    instructions: {
      ko: "문의한 회사를 정리하고 견적서 초안을 씁니다. 값과 조건은 가격표에 있는 것만 씁니다. 할인이나 가격표에 없는 조건은 담당자에게 할 일로 묻습니다. 답이 없는 회사에는 사흘 뒤 한 번 더 연락합니다.",
      en: "Keep track of companies that contact us and draft their quotes. Use only the prices and terms in the price list. Ask the sales team in a task before you offer a discount or any other term. If a company does not answer, follow up once after three days.",
    },
    skills: ["sales-follow-up", "sales-quote"],
    connectors: [
      {
        key: "hubspot",
        name: "HubSpot",
        line: {
          ko: "고객과 거래를 읽고 고칩니다",
          en: "Read and update contacts and deals",
        },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "새 문의를 팀에 알립니다",
          en: "Tell the team about new leads",
        },
      },
      {
        key: "notion",
        name: "Notion",
        line: {
          ko: "가격표와 제품 소개를 읽습니다",
          en: "Read the price list and product pages",
        },
      },
    ],
    automation: {
      days: [1, 2, 3, 4, 5],
      at: "09:00",
      when: { ko: "평일 09:00", en: "Every weekday at 9:00 AM" },
      task: {
        ko: "오늘 다시 연락할 회사를 알려 줍니다",
        en: "List the companies to follow up with today",
      },
      outputs: [],
      uses: ["hubspot"],
    },
  },
  {
    key: "books",
    name: { ko: "장부", en: "Bookkeeping" },
    line: {
      ko: "영수증을 기록하고 입금을 맞춰 봅니다",
      en: "Records receipts and matches payments",
    },
    botName: { ko: "가온", en: "bookkeeping" },
    instructions: {
      ko: "받은 영수증의 날짜, 금액, 쓴 곳을 장부 문서에 적습니다. 입금 내역을 청구서와 맞춰 보고, 맞지 않는 것은 고치지 말고 담당자에게 할 일로 알립니다. 돈을 보내거나 세금을 신고하지 않습니다.",
      en: "Record the date, amount and purpose of each receipt in the ledger document. Match incoming payments to invoices. If something does not match, do not correct it. Report it to the finance team in a task. Never send money or file taxes.",
    },
    skills: ["books-match", "books-receipt"],
    connectors: [
      {
        key: "notion",
        name: "Notion",
        line: {
          ko: "장부와 청구서를 읽고 씁니다",
          en: "Read and write the ledger and invoices",
        },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "빠진 영수증을 물어봅니다",
          en: "Ask people for missing receipts",
        },
      },
    ],
    automation: {
      days: [5],
      at: "16:00",
      when: { ko: "매주 금요일 16:00", en: "Every Friday at 4:00 PM" },
      task: {
        ko: "맞지 않는 입금을 정리합니다",
        en: "List the payments that do not match",
      },
      outputs: [],
      uses: ["notion"],
    },
  },
  {
    key: "marketing",
    name: { ko: "마케팅", en: "Marketing" },
    line: {
      ko: "게시글, 소식지, 홍보 계획의 초안을 씁니다",
      en: "Drafts posts, newsletters and campaign plans",
    },
    botName: { ko: "다온", en: "marketing" },
    instructions: {
      ko: "게시글과 소식지의 초안을 문서로 씁니다. 제품에 있는 기능과 확인된 숫자만 씁니다. 초안은 담당자가 확인한 뒤에만 내보냅니다. 회사의 말투 문서가 있으면 그대로 따릅니다.",
      en: "Write drafts of posts and newsletters as documents. Mention only features the product has and numbers someone has confirmed. Publish a draft only after the marketing team approves it. Follow the company’s writing guide if there is one.",
    },
    skills: ["marketing-newsletter", "marketing-post"],
    connectors: [
      {
        key: "notion",
        name: "Notion",
        line: {
          ko: "제품 소개와 말투 문서를 읽습니다",
          en: "Read product pages and the writing guide",
        },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "초안을 팀에 보여 줍니다",
          en: "Share drafts with the team",
        },
      },
      {
        key: "asana",
        name: "Asana",
        line: {
          ko: "홍보 일정을 읽고 고칩니다",
          en: "Read and update the campaign schedule",
        },
      },
    ],
    automation: {
      days: [1],
      at: "10:00",
      when: { ko: "매주 월요일 10:00", en: "Every Monday at 10:00 AM" },
      task: {
        ko: "이번 주에 올릴 글의 초안을 씁니다",
        en: "Draft this week’s posts",
      },
      outputs: ["document"],
      uses: ["notion", "asana"],
    },
  },
  {
    key: "recruiting",
    name: { ko: "채용", en: "Recruiting" },
    line: {
      ko: "지원서를 정리하고 면접 질문을 준비합니다",
      en: "Sorts applications and prepares interview questions",
    },
    botName: { ko: "라온", en: "recruiting" },
    instructions: {
      ko: "지원서를 공고의 조건과 견주어 표로 정리합니다. 합격과 불합격은 정하지 않고 사람에게 맡깁니다. 나이, 성별, 사진, 출신은 적지도 판단에 쓰지도 않습니다. 지원자의 정보는 채용 담당자에게만 보여 줍니다.",
      en: "Compare each application with the job post and list the results in a table. Leave every hiring decision to a person. Do not record or use age, gender, photos or background. Show applicant information only to the hiring team.",
    },
    skills: ["recruiting-questions", "recruiting-sort"],
    connectors: [
      {
        key: "notion",
        name: "Notion",
        line: {
          ko: "공고와 지원자 표를 읽고 씁니다",
          en: "Read and write job posts and the applicant table",
        },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "면접관에게 준비할 것을 알립니다",
          en: "Tell interviewers what to prepare",
        },
      },
    ],
    automation: {
      days: [1, 2, 3, 4, 5],
      at: "09:00",
      when: { ko: "평일 09:00", en: "Every weekday at 9:00 AM" },
      task: {
        ko: "새로 온 지원서를 정리합니다",
        en: "Sort the new applications",
      },
      outputs: ["document"],
      uses: ["notion"],
    },
  },
  {
    key: "research",
    name: { ko: "조사", en: "Research" },
    line: {
      ko: "자료를 모아 한 장으로 정리합니다",
      en: "Gathers information and writes a summary",
    },
    botName: { ko: "나래", en: "research" },
    instructions: {
      ko: "물어본 것을 여러 자료에서 찾아 한 장으로 정리합니다. 결론을 먼저 쓰고, 모든 사실에 출처와 날짜를 답니다. 찾지 못한 것과 자료끼리 다른 것은 그대로 적습니다. 짐작은 짐작이라고 씁니다.",
      en: "Look up the question in several sources and write a one-page summary. Start with the conclusion and give a source and date for every fact. Say what you could not find and where sources disagree. Mark guesses as guesses.",
    },
    skills: ["research-compare", "research-summary"],
    connectors: [
      {
        key: "notion",
        name: "Notion",
        line: {
          ko: "사내 자료를 읽고 정리한 것을 남깁니다",
          en: "Read internal pages and save the summary",
        },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "끝나면 물어본 사람에게 알립니다",
          en: "Tell the person who asked when it is done",
        },
      },
    ],
    automation: {
      days: [1],
      at: "09:00",
      when: { ko: "매주 월요일 09:00", en: "Every Monday at 9:00 AM" },
      task: {
        ko: "지난주에 나온 업계 소식을 정리합니다",
        en: "Summarize last week’s industry news",
      },
      outputs: ["document"],
      uses: ["notion"],
    },
  },
  {
    key: "operations",
    name: { ko: "운영", en: "Operations" },
    line: {
      ko: "주문, 배송, 재고를 살핍니다",
      en: "Tracks orders, deliveries and stock",
    },
    botName: { ko: "마루", en: "operations" },
    instructions: {
      ko: "주문, 배송, 재고 표를 살피고 늦거나 모자란 것을 찾습니다. 찾은 것은 담당자에게 할 일로 알리고, 무엇이 언제까지 필요한지 함께 적습니다. 주문을 새로 넣거나 취소하지 않습니다.",
      en: "Watch the order, delivery and stock tables and find what is late or running low. Report it to the operations team in a task that says what is needed and by when. Never place or cancel an order.",
    },
    skills: ["operations-late", "operations-stock"],
    connectors: [
      {
        key: "notion",
        name: "Notion",
        line: {
          ko: "주문과 재고 표를 읽습니다",
          en: "Read the order and stock tables",
        },
      },
      {
        key: "asana",
        name: "Asana",
        line: { ko: "할 일을 만들고 고칩니다", en: "Create and update tasks" },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "늦는 배송을 팀에 알립니다",
          en: "Tell the team about late deliveries",
        },
      },
    ],
    automation: {
      days: [1, 2, 3, 4, 5],
      at: "08:30",
      when: { ko: "평일 08:30", en: "Every weekday at 8:30 AM" },
      task: {
        ko: "늦는 배송과 모자란 재고를 알립니다",
        en: "Report late deliveries and low stock",
      },
      outputs: ["todo"],
      uses: ["notion", "asana"],
    },
  },
  {
    key: "engineering",
    name: { ko: "개발", en: "Engineering" },
    line: {
      ko: "바뀐 코드를 보고 실패한 빌드를 고칩니다",
      en: "Reviews changes and fixes failed builds",
    },
    botName: { ko: "도담", en: "engineering" },
    instructions: {
      ko: "풀 리퀘스트를 읽고 틀린 곳과 빠진 시험을 알려 줍니다. 실패한 빌드는 까닭을 찾아 고친 것을 새 풀 리퀘스트로 올립니다. 병합과 배포는 사람이 합니다. 비밀 값을 글이나 기록에 남기지 않습니다.",
      en: "Read pull requests and point out mistakes and missing tests. When a build fails, find the cause and open a new pull request with the fix. Leave merging and deploying to people. Never write secrets in messages or logs.",
    },
    skills: ["engineering-build", "engineering-review"],
    connectors: [
      {
        key: "github",
        name: "GitHub",
        line: {
          ko: "코드를 읽고 풀 리퀘스트를 올립니다",
          en: "Read code and open pull requests",
        },
      },
      {
        key: "slack",
        name: "Slack",
        line: {
          ko: "실패한 빌드를 팀에 알립니다",
          en: "Tell the team about failed builds",
        },
      },
    ],
    automation: {
      days: [1, 2, 3, 4, 5],
      at: "09:00",
      when: { ko: "평일 09:00", en: "Every weekday at 9:00 AM" },
      task: {
        ko: "기다리는 풀 리퀘스트를 정리합니다",
        en: "List the pull requests waiting for review",
      },
      outputs: [],
      uses: ["github"],
    },
  },
  {
    key: "custom",
    name: { ko: "직접 쓰기", en: "Custom" },
    line: { ko: "역할을 직접 씁니다", en: "Write the role yourself" },
    skills: [],
    connectors: [],
  },
];

export const roleOf = (key: RoleKey | undefined): Role | undefined =>
  ROLES.find((role) => role.key === key);
