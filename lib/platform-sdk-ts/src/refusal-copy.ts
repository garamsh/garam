/**
 * The sentences a person reads when garam refuses a request or cannot
 * be reached, and the one place they are written. A refusal is matched
 * by the fields `api/openapi.yaml` gives every error a stable
 * meaning — the HTTP status and the `kind` beside it — never by the
 * English of `message`, which garam may reword at any release.
 *
 * A refusal carrying a `reason` garam documents reads that reason's
 * sentence first: it names the rule that refused, which the status and
 * kind cannot. Where the same status and kind mean different things to
 * different operations, the operation that asked supplies the sentence.
 * What no entry covers falls through to a generic sentence that quotes
 * the server's text, so an unmapped refusal still says something true.
 */

/**
 * An error answer as the seam received it. `reason` and `path` are the
 * optional stable code and JSON Pointer `api/openapi.yaml`
 * `Error` carries where the kind alone does not say which refusal it
 * was.
 */
export type RefusalAnswer = {
  status: number;
  kind: string;
  message: string;
  reason?: string;
  path?: string;
};

/**
 * The operations whose refusals read differently from the generic ones.
 * An operation not listed here takes the generic sentences only.
 */
export type RefusalOperation =
  | "acceptInvitation"
  | "registerPassword"
  | "requestEmailCode"
  | "verifyEmailCode"
  | "decideDeviceCode"
  | "revokeSession"
  | "placeOrder";

/** `status kind`, the stable pair a refusal is matched by. */
type RefusalKey = `${number} ${string}`;

const INVITATION_NOT_FOUND =
  "This invitation link isn't valid. Check that you opened the whole link, or ask for a new invitation.";

// garam answers an accepted invitation and an expired one with the same
// status and kind (`failed_precondition`), so one sentence covers both.
const INVITATION_SPENT =
  "This invitation can no longer be used: it was already accepted or it has expired. Ask an admin of the organization for a new one.";

const BY_OPERATION: Record<
  RefusalOperation,
  Partial<Record<RefusalKey, string>>
> = {
  decideDeviceCode: {
    "404 not_found":
      "That code isn't waiting for approval. Check it against your terminal, or run garam login again: a code lasts ten minutes.",
  },
  revokeSession: {
    "404 not_found": "That session has already ended.",
  },
  // garam answers an order past a limit with 429 for two reasons the
  // status and kind do not tell apart: the maker takes no more orders
  // from the person today, or no more this month, or its bots have spent
  // the month's hours. The maker sets each.
  placeOrder: {
    "429 resource_exhausted":
      "This order wasn't placed: the maker takes no more orders from you today, or no more this month, or its bots have spent the hours it allows. Try again later.",
  },
  acceptInvitation: {
    "404 not_found": INVITATION_NOT_FOUND,
    "409 failed_precondition": INVITATION_SPENT,
    "409 already_exists": "You're already a member of this organization.",
  },
  registerPassword: {
    "404 not_found": INVITATION_NOT_FOUND,
    "409 failed_precondition": INVITATION_SPENT,
    "409 already_exists": "That username is taken. Choose another one.",
  },
  requestEmailCode: {
    "429 resource_exhausted":
      "Too many codes were asked for. Wait a while and try again.",
  },
  verifyEmailCode: {},
};

/**
 * What a reason reads as where the operation that asked needs other
 * words than `BY_REASON`'s: mail that carries a code to sign up with is
 * nobody's invitation, and an address just added resets no password.
 */
const REASON_BY_OPERATION: Partial<
  Record<RefusalOperation, Record<string, string>>
> = {
  requestEmailCode: {
    mail_failed: "The email couldn't be sent. Try again in a moment.",
    mail_suppressed:
      "garam cannot send mail to this address. Use another one, or contact garam.",
    mail_unconfigured:
      "This garam doesn't send email, so an account can't be made with an address here.",
  },
  verifyEmailCode: {
    way_added_recently:
      "This email can reset the password seven days after it was added. Sign in with your username and password.",
  },
};

/**
 * The sentences every operation shares. Exported so a form's tests can
 * name which one it rendered; the words themselves are this file's.
 */
export const REFUSAL_COPY = {
  unauthenticated: "Your session has ended. Sign in again to continue.",
  permissionDenied:
    "You don't have permission to do this. An owner or admin of the organization can grant it.",
  notFound:
    "This no longer exists. It may have been deleted — reload the page to see what's there now.",
  alreadyExists: "That already exists, so nothing was changed.",
  tooManyRequests:
    "garam is receiving too many requests. Wait a moment and try again.",
  unreachable: "garam can't be reached right now. Try again in a moment.",
  invitationNotFound: INVITATION_NOT_FOUND,
  invitationSpent: INVITATION_SPENT,
} as const;

const GENERIC: Partial<Record<RefusalKey, string>> = {
  "401 unauthenticated": REFUSAL_COPY.unauthenticated,
  "403 permission_denied": REFUSAL_COPY.permissionDenied,
  "404 not_found": REFUSAL_COPY.notFound,
  "409 already_exists": REFUSAL_COPY.alreadyExists,
  "429 resource_exhausted": REFUSAL_COPY.tooManyRequests,
  "503 unavailable": REFUSAL_COPY.unreachable,
};

/** What a person reads when garam could not be reached at all. */
export const UNREACHABLE_COPY = REFUSAL_COPY.unreachable;

/** The generic sentence for a refusal no entry maps, quoting garam. */
export function unmappedRefusalCopy(message: string): string {
  return `garam couldn't complete this request. It answered: “${message}”`;
}

/**
 * The sentence each documented reason reads as. A reason garam adds
 * later and this file does not know is read by its status and kind
 * instead.
 */
const BY_REASON: Record<string, () => string> = {
  account_absent: () =>
    "No account uses this address. Enter a name to create one.",
  account_closing: () =>
    "This account is set to be deleted. Sign in and keep it to go on.",
  account_elsewhere: () =>
    "You already have an account with this email. Sign in to it to add another way to sign in.",
  account_erasing: () => "This account is being deleted.",
  account_exists: () => "An account already uses this address.",
  age_unconfirmed: () =>
    "Confirm that you are 14 or older to create an account.",
  bot_not_connected: () =>
    "The cluster this bot runs on isn't connected to garam right now. It reconnects by itself; try again in a moment.",
  change_not_applied: () =>
    "Your change is saved but not yet in effect. Wait a moment and check again; don't repeat the request.",
  change_refused: () =>
    "Your change is saved but the policy service refused it, so it will not take effect on its own. Don't repeat the request; ask whoever runs garam to look at it.",
  "chat.answered": () => "This was already answered.",
  "chat.call_card": () => "Answer this with the buttons on the card itself.",
  "chat.card_changed": () => "What this asks has changed. Look at it again.",
  "chat.card_withdrawn": () => "The bot asked again and took this one back.",
  "connection.blocked": () => "Blocked by a rule.",
  "connection.call_changed": () =>
    "What this asks has changed. Look at it again.",
  "connection.no_value": () =>
    "garam cannot ask before this bot uses this connection.",
  "connection.not_allowed": () =>
    "This connection is not open to this bot. An administrator can change that.",
  "connection.reconnect_needed": () => "Connect this app again first.",
  "connection.same_service": () =>
    "This bot already has this service another way. Remove that one first.",
  cluster_subscription: () =>
    "A bot that runs on a cluster reaches its model with an API key. Set it to sign in with an API key.",
  cluster_update_needed: () =>
    "This bot's cluster isn't known to carry interface 1 release 0.18.0. Whoever runs the cluster updates its connector.",
  code_rejected: () =>
    "That code isn't right or is no longer good. Check it, or send another.",
  email_required: () => "Sign up with an email address, Google or Apple.",
  invitation_accepted: () =>
    "This invitation has already been used. Ask an admin of the organization for a new one.",
  invitation_expired: () =>
    "This invitation has expired. Ask an admin of the organization to send you a new one.",
  invitation_other_account: () =>
    "This invitation was sent to a different email address than the one this account signs in with. Sign in with the account for that address to accept it.",
  key_issuance_unconfigured: () =>
    "This garam doesn't issue operator keys: its machine token URL isn't set. Whoever runs garam sets it.",
  last_owner: () =>
    "An organization keeps at least one owner. Make another member an owner first, or delete the organization.",
  last_way: () => "The only method cannot be removed.",
  mail_failed: () =>
    "The invitation email couldn't be sent, so no invitation was made. Try again, or create a link instead.",
  mail_rate_limited: () =>
    "This organization has sent as many invitation emails as it can for now. Try again in an hour, or create a link instead.",
  mail_suppressed: () =>
    "Email to this address bounced or was reported as spam, so garam doesn't send to it. Create a link instead.",
  mail_unconfigured: () =>
    "This garam doesn't send email. Copy the invitation link and send it yourself.",
  "name.unseen": () => "The name has a character it can't hold.",
  no_model_route: () =>
    "Register a model route and its key on the cluster first. The bot reaches its model through them, so it isn't made without one.",
  org_export_busy: () =>
    "There is no room to prepare another file right now. Try again later.",
  "email.address_reserved": () => "This name is reserved. Choose another.",
  "email.address_used": () =>
    "This address was already given out. Choose another.",
  "email.confirmation_limit": () =>
    "Too many confirmation emails today. Try again tomorrow.",
  "email.domain_in_use": () =>
    "This domain already receives mail. Use a subdomain so that mail is not interrupted.",
  "email.domain_limit": () =>
    "No more domains can be added now. Remove one, or try again later.",
  "email.attachment": () => "Attach a page or a file of this organization.",
  "email.domain_name": () => "This domain can't be connected. Check the name.",
  "email.domain_state": () =>
    "The domain isn't ready for this. Check its records.",
  "email.has_responsible": () =>
    "Someone is responsible for this email. Only they can change it.",
  "email.looked_recently": () =>
    "The records were just checked. Try again in a minute.",
  "email.off": () => "Email is off for this bot.",
  "email.registration_ended": () =>
    "This bot's registration ended. An administrator names who reads its email.",
  "email.reader": () => "Only active members and teams can be added.",
  "email.recipient_reported": () =>
    "This address reported an email as spam. It can't be written to again.",
  "email.recipient_returned": () =>
    "An email to this address came back. An administrator can allow it again.",
  "email.recipient_self": () => "This address forwards to the bot itself.",
  "email.responsible": () =>
    "This person can't be responsible for the bot's email.",
  "email.send_changed": () =>
    "This email changed. Read it again before you answer.",
  "email.send_limit": () => "Too many emails in 24 hours. Try again later.",
  "email.send_state": () => "This email was already answered.",
  "email.settings_changed": () =>
    "Someone changed these settings. Look at them again.",
  "email.sending_stopped": () =>
    "Sending is stopped for your organization. Contact support.",
  "email.too_large": () =>
    "Too many recipients, or the attachments are too large.",
  email_unconfigured: () => "Email isn't set up here.",
  org_export_limit: () =>
    "3 files were already started in the last 24 hours. Try again later.",
  org_export_preparing: () =>
    "A file is already being prepared. Wait for it, or cancel it first.",
  org_export_state: () =>
    "This file has changed meanwhile. Look at the list again.",
  org_export_unconfigured: () =>
    "This garam can't make a file of the company's data: it keeps no files. Whoever runs garam sets it up.",
  preview_unconfigured: () =>
    "This garam doesn't serve previews of a bot's ports. Whoever runs garam sets it up.",
  "order.maker_deleted": () =>
    "The organization that made this was deleted, so nobody answers this order any more.",
  "org.busy": () =>
    "The organization was being changed, so nothing was done. Try again in a moment.",
  "org.changed": () =>
    "The organization's members, the organizations using its connectors or a cluster's connection changed meanwhile. Read what the deletion takes again.",
  "org.clusters_busy": () =>
    "The clusters are still removing the organization's bots and their storage. Delete it again in a moment.",
  "org.deleting": () =>
    "This organization is being deleted, so nobody joins it and nothing is added to it.",
  plugins_unsupported: () =>
    "This bot's cluster doesn't take workspace plugins yet: its definitions are older than interface 1 release 0.15.0, or garam can't tell which they are. Whoever runs the cluster upgrades them.",
  "remote.approval_over": () =>
    "The two minutes for approving a device are over. Start again on a device you already use.",
  "remote.box_full": () =>
    "Too much is waiting for your devices already, so garam takes no more until they have taken some.",
  "remote.list_moved": () =>
    "Your devices changed meanwhile. Look at what changed, then confirm again.",
  "remote.no_approval": () =>
    "No device is being approved right now. Start on a device you already use.",
  "remote.unlisted": () => "That device is no longer one of your devices.",
  sign_in_again: () => "Sign in again to do this.",
  "automation.email_off": () => "Turn on this bot's email first.",
  "automation.email_on": () =>
    "Another automation on new email is on. Turn it off first.",
  "automation.trigger": () => "Choose either a schedule or new email.",
  "automation.changed": () =>
    "The automation changed meanwhile. Read what's there now.",
  "automation.maker": () => "Only who made an automation can change it.",
  "automation.schedule": () =>
    "Choose a time that comes round at most every five minutes.",
  "automation.too_many": () =>
    "You have 20 automations with this bot. Delete one first.",
  "bot.answerer": () =>
    "Choose an active member. A registered bot's owner answers for it.",
  "bot.run_over": () => "This work ended already.",
  "bot.run_state": () =>
    "Only work that was cut off or set aside can be started again.",
  "bot.subscription": () =>
    "This bot runs on a person's subscription. Only that person can let it start work by itself.",
  "bot.work_by_hand": () =>
    "Who may give this bot work is written in a policy of its own. Change it there.",
  "bot.work_changed": () =>
    "Who may give this bot work changed meanwhile. Read what's there now.",
  sign_in_other_way: () =>
    "This cannot be removed now. Sign in another way first to remove it.",
  "skill.changed": () =>
    "The skill or its page changed meanwhile. Read what's there now.",
  "skill.exists": () => "This organization has that skill already.",
  "skill.page_exists": () =>
    "The skill's page is still there, or in the trash. Delete the page for good first.",
  "skill.text": () =>
    "The bots can't be given this text. Make sure it isn't empty or too long and has no hidden characters.",
  "skill.too_many": () => "50 skills are on. Switch one off first.",
  slack_account_taken: () =>
    "Another member has already linked this Slack account.",
  slack_bot_on_computer: () =>
    "This bot runs on its owner's computer, so it can't be called from Slack yet.",
  slack_channel_not_found: () =>
    "garam can't find this channel for you. If it is private, link the Slack account that is in it and invite @garam there.",
  slack_channel_shared: () =>
    "This channel is shared with another company, so bots cannot be called here.",
  slack_connected: () =>
    "Your organization already connected a Slack workspace. Disconnect it before you connect another.",
  slack_denied: () => "Slack did not allow it, so your account was not linked.",
  slack_enterprise: () =>
    "garam can't be installed over a whole Enterprise organization of Slack yet. Install it in one workspace.",
  slack_link_expired: () =>
    "This took too long, so your account was not linked. Link it again.",
  slack_linked: () =>
    "You already linked a Slack account. End that link before you link another.",
  slack_no_answer: () =>
    "Slack did not answer, so your account was not linked. Try again in a moment.",
  slack_not_connected: () =>
    "Your organization has not connected Slack. An administrator can connect it.",
  slack_not_given: () =>
    "This bot can't be called there. Give it Slack and this channel first.",
  slack_other_workspace: () =>
    "You signed in to a Slack workspace that your organization did not connect. Sign in to your organization's workspace.",
  slack_workspace_taken: () =>
    "This Slack workspace is already connected to garam. Whoever looks after the workspace can remove garam's app in Slack, and then you connect again.",
  staff_grant_over: () =>
    "This access has ended. Allow it again if it is still needed.",
  suspend_self: () =>
    "You can't suspend yourself. Ask another owner or admin to do it.",
  "cowork.tasks_moving": () =>
    "This organization's tasks are being moved. Try again in a moment.",
  "inbox.your_turn": () =>
    "This still waits for your answer. Answer it before you put it away.",
  "org.services_busy": () =>
    "Some of the organization's services are still erasing it. Delete it again in a moment.",
  "org.tasks_not_moved": () =>
    "This organization's tasks haven't been moved yet, so its services can't be switched.",
  "service.off": () =>
    "This service is switched off for the organization. An owner or admin can switch it on.",
  "task.answer": () =>
    "Pick one of the buttons, or write an answer of up to 2,000 characters.",
  "task.answered": () => "This was already answered.",
  "task.changed": () => "The task changed meanwhile. Read what's there now.",
  "task.comment": () => "Write a comment of up to 8 KiB of text.",
  "task.comment_author": () =>
    "Only its writer can change a comment. Its writer or whoever asked for the task can delete it.",
  "task.comments": () => "This task holds as many comments as it can.",
  "task.due": () => "Enter a day, or a day with a time.",
  "task.errand_bot_off": () =>
    "That bot is switched off. Switch it on, then give it the task.",
  "task.errand_forbidden": () =>
    "You aren't allowed to give this organization's tasks to your own bot.",
  "task.errand_live": () =>
    "Another of your bots has this task. Take it back from that one first.",
  "task.errand_off": () =>
    "This organization doesn't let your own bot do its tasks.",
  "task.links": () => "A task holds a limited number of links, each once.",
  "task.mention": () => "You can mention only someone who is in the task.",
  "task.move": () => "The task can't do that now. Look at where it stands.",
  "task.moved": () => "The task has moved on. Look at where it stands.",
  "task.no_assignee": () => "Choose who the task is assigned to.",
  "task.no_person": () => "At least one person has to be in a task.",
  "task.org": () => "That person or bot isn't in the organization.",
  "task.party": () => "That step is for someone else in this task.",
  "task.question": () =>
    "Ask in up to 200 characters, with no more than 6 buttons that each read differently.",
  "task.question_withdrawn": () => "This question was taken back.",
  "task.readers": () =>
    "A task has a limited number of added readers, each once.",
  "task.reference": () =>
    "You can't open what this links to, or it no longer exists.",
  "task.text": () => "A task's text can't hold a file.",
  "task.text_long": () =>
    "The text is too long. Put the rest in a page and link it.",
  "task.title": () =>
    "Give the task a title on one line, up to 100 characters.",
  "task.to": () => "Choose someone else to give the task to.",
  "task.unknown": () =>
    "This task isn't there. It may have been deleted, or you're not in it.",
  "task.unknown_comment": () =>
    "That comment is no longer there. Read what's there now.",
  "task.unknown_question": () =>
    "That question is no longer there. Read what's there now.",
  "task.unreadable": () => "This task can't be opened, so nothing was changed.",
  way_added_recently: () =>
    "A method can remove others seven days after it was added.",
  way_elsewhere: () =>
    "This cannot be added. Another account uses it. Accounts cannot be merged.",
  way_exists: () => "You already sign in to this account this way.",
};

/** The reasons this file writes a sentence for. */
export const MAPPED_REASONS: readonly string[] = Object.keys(BY_REASON);

/**
 * Documented reasons this file reads by status and kind on purpose; a
 * code goes here, with why, rather than being missed. `chat.no_turn`
 * and `chat.asked` refuse a bot's card, and no screen is told.
 * `bot.no_asker`, `bot.no_run`, `bot.outside_words`, `bot.started`,
 * `bot.too_deep`, `bot.limit`, `bot.asker_limit`, `wait.time` and
 * `wait.too_many` refuse a bot, or the place that runs it, and no screen
 * is told. So do
 * `connection.arguments_too_large`, `connection.asked_first`,
 * `connection.call_limit`,
 * `connection.no_token`, `connection.nobody_answers`,
 * `connection.not_given`, `connection.person_only`,
 * `connection.request_reused` and
 * `connection.too_many_asks`, which refuse a bot or its gateway.
 * `email.send_reused` refuses a bot's send, and no screen is told.
 * `bot.run_restricted` refuses a bot's run, and no screen is told.
 * `other_site` refuses a cookie's write made from another origin, which
 * a screen of garam's own does not make.
 *
 * The `remote.` ones are between garam and an app that signs for its
 * device, and a person can do nothing about them. `remote.claim`,
 * `remote.entry`, `remote.envelope` and `remote.leaving` refuse a
 * document the app made wrongly. `remote.other_device` refuses an app
 * that asks for another device than its session is, and `remote.sequence`
 * a key document older than the last. `remote.part_given` and
 * `remote.part_order` refuse a step of an approval that the app takes
 * twice or too early. `remote.push` refuses a push token for a device
 * that is no phone, and `remote.reader` a reader token for one.
 * `remote.ask_limit`, `remote.listed` and `remote.pc_off` answer a phone that
 * asks a PC for its approval code, which the phone app words.
 * `remote.other_list` tells of a newer device list,
 * for which a device shows nothing on garam's word alone.
 *
 * `cowork.bot_writes`, `task.message` and `task.owner_question` refuse a
 * bot's write, and no screen is told. `task.id`, `task.note` and
 * `task.origin` refuse a request an app made wrongly.
 *
 * `id_token_rejected`, `invalid_dpop_proof` and `use_dpop_nonce` answer
 * garam's own app's sign-in, which no web screen calls.
 *
 * The `space.` ones answer the apps alone, which hold the person's own
 * documents and say them in their own words; no web screen calls those
 * routes (ADR-0522).
 *
 * `undo_changed` and `undo_none` refuse undoing a line of the access log,
 * which no screen offers yet; the screen that offers it writes their
 * sentences.
 */
export const UNMAPPED_REASONS: readonly string[] = [
  "bot.no_asker",
  "bot.no_run",
  "bot.limit",
  "bot.asker_limit",
  "bot.run_restricted",
  "bot.outside_words",
  "bot.started",
  "bot.too_deep",
  "chat.asked",
  "chat.no_turn",
  "connection.arguments_too_large",
  "connection.asked_first",
  "connection.call_limit",
  "connection.no_token",
  "connection.nobody_answers",
  "connection.person_only",
  "connection.not_given",
  "connection.request_reused",
  "connection.too_many_asks",
  "cowork.bot_writes",
  "email.send_reused",
  "id_token_rejected",
  "invalid_dpop_proof",
  "other_site",
  "remote.ask_limit",
  "remote.claim",
  "remote.entry",
  "remote.envelope",
  "remote.leaving",
  "remote.listed",
  "remote.other_device",
  "remote.other_list",
  "remote.part_given",
  "remote.part_order",
  "remote.pc_off",
  "remote.push",
  "remote.reader",
  "remote.sequence",
  "space.epoch",
  "space.file_digest",
  "space.file_incomplete",
  "space.file_missing",
  "space.file_part",
  "space.file_size",
  "space.file_used",
  "space.files_full",
  "space.files_unconfigured",
  "space.full",
  "space.item_size",
  "space.items",
  "space.kind",
  "space.not_open",
  "space.not_whole",
  "space.other_account",
  "space.pc_taken",
  "space.under",
  "space.write_used",
  "task.id",
  "task.message",
  "task.note",
  "task.origin",
  "task.owner_question",
  "undo_changed",
  "undo_none",
  "use_dpop_nonce",
  "wait.time",
  "wait.too_many",
];

/** The sentence for a refusal garam answered with. */
export function refusalCopy(
  answer: RefusalAnswer,
  operation?: RefusalOperation,
): string {
  // Own keys only: a reason is server text, and `constructor` is a key
  // every object answers.
  const own =
    operation === undefined ? undefined : REASON_BY_OPERATION[operation];
  if (
    own !== undefined &&
    answer.reason !== undefined &&
    Object.hasOwn(own, answer.reason)
  ) {
    return own[answer.reason];
  }
  const byReason =
    answer.reason !== undefined && Object.hasOwn(BY_REASON, answer.reason)
      ? BY_REASON[answer.reason]
      : undefined;
  if (byReason !== undefined) return byReason();
  const key: RefusalKey = `${answer.status} ${answer.kind}`;
  const mapped =
    (operation === undefined ? undefined : BY_OPERATION[operation][key]) ??
    GENERIC[key];
  if (mapped !== undefined) return mapped;
  return unmappedRefusalCopy(answer.message);
}
