// What keeps the folders of src/ (ADR-0456). `pnpm boundaries` runs it.

// A folder imports only folders named before it, so no two folders come
// to import each other. The imports that go against this today are in
// .dependency-cruiser-known-violations.json.
const ORDER = [
  "core",
  "lib",
  "components",
  "menu",
  "skills",
  "cowork",
  "tasks",
  "linux",
  "engines",
  "computer",
  "auth",
  "teams",
  "far",
  "bots",
  "orgs",
  "chat",
  "inbox",
  "store",
  "settings",
  "frame",
  "testing",
];
// Everything in these is there for the others to import.
const OPEN = ["core", "lib", "components"];
// The files of every other folder that another may import.
const DOORS = {
  menu: "AppNotices|Commands|ListColumn|Shell|SpaceMenu|messages.shell.en|messages.shell.ko|places|shellMenu|shortcuts|useLinkOpening|useSearchFinds|useWayBack",
  skills: "Skills|botSkills|libraryPort|skillsPort",
  cowork:
    "Cowork|CoworkItem|CoworkPageScreen|CoworkPicker|PagePicker|canvasImages|coworkDrafts|coworkFiles|liveEditor|messages.canvas.en|messages.canvas.ko|messages.comments.en|messages.comments.ko|messages.cowork.en|messages.cowork.ko|messages.coworkUi.en|messages.coworkUi.ko|messages.tasks.en|messages.tasks.ko|coworkKept|coworkRefusal|taskFrame|useOwnLock|useTaskScreenEnv",
  tasks:
    "NewTaskHere|PageTasksFrame|TasksPage|messages.tasks.en|messages.tasks.ko|taskPort",
  linux:
    "Bar|LinuxRows|SetupBots|Wipe|useLinux|messages.linux.en|messages.linux.ko|words",
  engines:
    "GetEngine|InstallOrGet|card|messages.engines.en|messages.engines.ko",
  computer:
    "Advanced|CloseGuard|EarlierMode|KeyringNotice|PlaceState|UnsavedDialog|UpdateNotice|VersionChange|updates",
  auth: "AccountMenu|AiAccounts|ClaudeLogin|EngineInstall|Profile|SignIn|SignIns|accounts|useSession",
  teams:
    "SeatBring|Teams|messages.seats.en|messages.seats.ko|seatsPort|useSeatAccounts",
  far: "FarConversation|FarFace|FarLost|Named|messages.far.en|messages.far.ko|useFars",
  bots: "AskDialog|Automations|BotList|BotProfile|BotsContent|FirstBot|NewBotCard|NotIsolated|OrgBots|ScreenIndicator|madeParts|WorkspaceDefault|botAI|botKeys|botModels|messages.bots.en|messages.bots.ko|placedState|state|useBotList|workspaceKind",
  orgs: "Computers|Groups|JoinOrg|Members|OrgAccess|OrgGeneral|OrgHome|OrgInvitations|OrgPeople|Permissions|messages.org.en|messages.org.ko|orgAlone|orgPresence|useOrganizations",
  chat: "Chat|KeptNotices|MessageToasts|Transcript|cardsPort|drafts|messages.chat.en|messages.chat.ko|works",
  inbox:
    "ArrivalsPage|OrgFilter|SeatLinkDialog|SiteAddress|applications|messages.arrivals.en|messages.arrivals.ko|messages.email.en|messages.email.ko|messages.inbox.en|messages.inbox.ko|useArrivalsCalls|waiting",
  store: "OProducts|Store|messages.store.en|messages.store.ko",
  settings:
    "InSettings|Settings|consoleScreens|messages.settings.en|messages.settings.ko|theme",
  frame:
    "CoworkColumn|CoworkRecent|CoworkTasks|Head|TeamPeople|TeamSkills|flag|messages.frame.en|messages.frame.ko",
  testing: "",
};
// What opens the app, and the words every folder draws from.
const WORDS = "i18n\\.tsx|messages\\.(en|ko)\\.ts";
const ROOT = `^src/(${WORDS}|(App|main|prefixed|vitest\\.setup|refuse-drop|undo-writing|webkit-drags)\\.tsx?|runtimeKey\\.js|fonts\\.css|primary\\.css)$`;
const AT_ROOT = "^src/[^/]+$";

const UNLISTED = {
  path: "^src/[^/]+/",
  pathNot: `^src/(${ORDER.join("|")})/[^/]+$`,
};

const rule = (name, comment, from, to) => ({
  name,
  comment,
  severity: "error",
  from,
  to,
});

export default {
  forbidden: [
    rule(
      "root-imports",
      "A new file goes in the folder of its subject.",
      { path: AT_ROOT, pathNot: ROOT },
      {},
    ),
    rule(
      "root-imported",
      "A new file goes in the folder of its subject.",
      {},
      { path: AT_ROOT, pathNot: ROOT },
    ),
    {
      name: "root-alone",
      comment: "A new file goes in the folder of its subject.",
      severity: "error",
      from: { orphan: true, path: AT_ROOT, pathNot: ROOT },
      to: {},
    },
    rule(
      "folder-imports-root",
      "A folder imports only the words from the bottom of src/.",
      { path: "^src/[^/]+/" },
      { path: AT_ROOT, pathNot: `^src/(${WORDS})$` },
    ),
    rule(
      "unlisted-imports",
      "Folders are the listed ones, one level deep.",
      UNLISTED,
      {},
    ),
    rule(
      "unlisted-imported",
      "Folders are the listed ones, one level deep.",
      {},
      UNLISTED,
    ),
    {
      name: "unlisted-alone",
      comment: "Folders are the listed ones, one level deep.",
      severity: "error",
      from: { orphan: true, ...UNLISTED },
      to: {},
    },
    ...ORDER.filter((folder) => !OPEN.includes(folder)).map((folder) =>
      rule(
        `inside-${folder}`,
        "Another folder imports only the files DOORS lists.",
        { pathNot: `^src/${folder}/` },
        {
          path: `^src/${folder}/`,
          pathNot: `^src/${folder}/(${DOORS[folder] ?? ""})\\.tsx?$`,
        },
      ),
    ),
    ...ORDER.slice(0, -1).map((folder, at) =>
      rule(
        `order-${folder}`,
        "A folder imports only folders named before it in ORDER.",
        { path: `^src/${folder}/` },
        { path: `^src/(${ORDER.slice(at + 1).join("|")})/` },
      ),
    ),
  ],
  options: {
    tsPreCompilationDeps: true,
    tsConfig: { fileName: "tsconfig.json" },
    // Tests reach inside what they test.
    exclude: "\\.test\\.tsx?$",
    doNotFollow: { path: "node_modules|^bindings|^\\.\\./" },
  },
};
