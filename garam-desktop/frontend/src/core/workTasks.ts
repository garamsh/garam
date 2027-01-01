import {
  CoworkTaskService,
  WorkTaskService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";

// The tasks of garam's own records (ADR-0475) as the core answers them.
// Which bots a task may be given to is still asked of the Cowork tasks'
// service, which reads the person's bots and writes no task.
export const workTaskCalls = {
  list: WorkTaskService.List,
  task: WorkTaskService.Task,
  create: WorkTaskService.Create,
  move: WorkTaskService.Move,
  setDue: WorkTaskService.SetDue,
  answer: WorkTaskService.Answer,
  comment: WorkTaskService.Comment,
  change: WorkTaskService.Change,
  withdraw: WorkTaskService.Withdraw,
  editComment: WorkTaskService.EditComment,
  deleteComment: WorkTaskService.DeleteComment,
  takeBack: WorkTaskService.TakeBack,
  unlink: WorkTaskService.Unlink,
  remove: WorkTaskService.Delete,
  link: WorkTaskService.Link,
  give: WorkTaskService.Give,
  share: WorkTaskService.Share,
  errandBots: CoworkTaskService.ErrandBots,
};

export type WorkTaskCalls = typeof workTaskCalls;
