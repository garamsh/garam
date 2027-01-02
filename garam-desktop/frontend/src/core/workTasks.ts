import {
  ErrandService,
  WorkTaskService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { PAGE_SHARED, telling } from "./tasks";

// A call that changes what is counted of the tasks.
const told =
  <A extends unknown[], R>(call: (...args: A) => Promise<R>) =>
  (...args: A) =>
    telling(call(...args));

// The tasks of garam's own records (ADR-0475) as the core answers them.
// Which bots a task may be given to is asked of the errands' service,
// which reads the person's bots.
export const workTaskCalls = {
  list: WorkTaskService.List,
  task: WorkTaskService.Task,
  create: told(WorkTaskService.Create),
  move: told(WorkTaskService.Move),
  setDue: told(WorkTaskService.SetDue),
  answer: told(WorkTaskService.Answer),
  comment: told(WorkTaskService.Comment),
  change: told(WorkTaskService.Change),
  withdraw: told(WorkTaskService.Withdraw),
  editComment: WorkTaskService.EditComment,
  deleteComment: told(WorkTaskService.DeleteComment),
  takeBack: told(WorkTaskService.TakeBack),
  unlink: WorkTaskService.Unlink,
  remove: told(WorkTaskService.Delete),
  link: WorkTaskService.Link,
  give: WorkTaskService.Give,
  // Told whatever was answered: a screen that shows the page's sharing
  // would otherwise write its older list over what was added.
  share: (...args: Parameters<typeof WorkTaskService.Share>) =>
    Promise.resolve(WorkTaskService.Share(...args)).finally(() =>
      dispatchEvent(new Event(PAGE_SHARED)),
    ),
  errandBots: ErrandService.ErrandBots,
  // What the person is called where they are signed in, else empty.
  ownName: WorkTaskService.OwnName,
  // The personal tasks made from chat messages.
  fromChat: WorkTaskService.FromChat,
  // A page's tasks, and those a body names.
  ofPage: WorkTaskService.OfPage,
  byIds: WorkTaskService.ByIDs,
  // The lines of the tasks made in a page.
  pageLines: WorkTaskService.PageLines,
};

export type WorkTaskCalls = typeof workTaskCalls;
