// The words the page shell, the properties, Share, Ctrl+K and the tree
// draw. A screen takes them as a function (ADR-0370 decision 3): each
// app keeps its own messages files and must hold every one of these.
import type { SlashWord } from "../editor/slash-menu";

export type Word =
  | SlashWord
  | "untitled"
  | "close"
  | "path"
  | "hereNow"
  | `save.${"saved" | "saving" | "failed" | "denied" | "stale" | "offline" | "conflict"}`
  | `leave.${"title" | "about" | "stay" | "go"}`
  | "save.retry"
  | "save.keepMine"
  | "save.keepTheirs"
  | `draft.${"kept" | "full" | "off" | "left" | "copy" | "discard"}`
  | "chat.aboutPage"
  | "share"
  | "share.everyone"
  | "share.everyonePlus"
  | "share.count"
  | "more"
  | "history"
  | "asMarkdown"
  | "applyMarkdown"
  | "saveTemplate"
  | "duplicate"
  | "wide"
  | "toTrash"
  | "viewing"
  | "backToNow"
  | "title"
  | "editedBy"
  | "readOnly"
  | "readOnlyWhy"
  | "ownerNamed"
  | "empty"
  | "ownTemplates"
  | "builtinTemplates"
  | "allTemplates"
  | "newTemplate"
  | "template.folder"
  | `template.${"meeting" | "todo" | "project" | "folder" | "weekly"}.about`
  | "templateFailed"
  | `template.${"replace" | "replaceYes" | "keep"}`
  | "templateUnsaved"
  | `template.${"meeting" | "todo" | "project" | "weekly" | "decisions"}`
  | `template.meeting.${"who" | "agenda" | "todos"}`
  | `template.project.${"goals" | "scope" | "schedule"}`
  | `template.weekly.${"done" | "next" | "blocked"}`
  | "fault.said"
  | "fault.again"
  | "scroll.back"
  | "scroll.more"
  | "justNow"
  | "minutesAgo"
  | "hoursAgo"
  | "daysAgo"
  | "formerMember"
  | `role.${"view" | "comment" | "edit" | "manage" | "none"}`
  | `status.${"planned" | "doing" | "waiting" | "review" | "done"}`
  | `kind.${"text" | "number" | "checkbox" | "date" | "person" | "status" | "select" | "people" | "relation" | "unknown"}`
  | "botChanged"
  | "noValue"
  | "newOption"
  | "rename"
  | "removeProp"
  | "propertyName"
  | "newProperty"
  | "addProperty"
  | "dateEnd"
  | "dateTime"
  | "dateNoTime"
  | "noDate"
  | "clearDate"
  | "timeOf"
  | "endEarly"
  | "share.title"
  | "share.about"
  | "share.add"
  | "share.onlyManage"
  | "share.unread"
  | "share.remove"
  | "share.restrictedHere"
  | "share.org"
  | "share.narrowed"
  | "share.narrowedAbove"
  | "share.orgDefault"
  | "share.inherited"
  | "share.orgDefaultWhere"
  | "share.reach"
  | "share.restrict"
  | "share.restrictAbout"
  | "share.publicLink"
  | "share.sameAsAbove"
  | "search"
  | "searchHint"
  | "linkTo"
  | "mention"
  | "trashEmpty"
  | "pages"
  | "make"
  | "newPageNamed"
  | "trash"
  | "restore"
  | "shareChanged"
  | "pageMenu"
  | "skills"
  | "moveUp"
  | "toLeftColumn"
  | "toRightColumn"
  | "moveDown"
  | "moveIn"
  | "moveOut"
  | "moveChangesAccess"
  | "newFolder"
  | "makeFolder"
  | "makePage"
  | "untitledFolder"
  | `section.${"newPage" | "upload" | "hide" | "hidden" | "show"}`
  | "moved.manager"
  | `folder.${"empty" | "writeAbout" | "find" | "noDirectories"}`
  | `folder.${"shareNote" | "showMore" | "new"}`
  | `folder.sort.${"order" | "title" | "changed" | "type" | "size"}`
  | `folder.way.${"asc" | "desc"}`
  | `folder.${"cards" | "list" | "views" | "filter" | "upload" | "dropHere"}`
  | "folder.pdfPages"
  | "folder.holds"
  | `folder.kind.${"all" | "page" | "folder" | "document" | "photo" | "web" | "sheet"}`
  | `tree.${"sending" | "notSent"}`
  | `row.${"more" | "move" | "moveTo" | "top"}`
  | "viewAs"
  | "makeDefaultView"
  | `view.${"list" | "table" | "board" | "calendar"}`
  | "newPage"
  | "open"
  | "botEdited"
  | "prevMonth"
  | "today"
  | "nextMonth"
  | "emptyLine"
  | "typeSlash"
  | "noFiles"
  | `file.${"open" | "download" | "notDownloaded" | "startOnly" | "replace"}`
  | `file.${"pdfPage" | "noOutside" | "reload" | "pageAt" | "fold" | "unfold"}`
  | `file.${"sending" | "progress" | "left" | "cancel" | "retry"}`
  | `file.${"tooMany" | "reserved" | "none" | "notRead"}`
  | `file.${"notSent" | "notCancelled" | "denied" | "tooLarge" | "full" | "returning" | "onPC"}`
  | "lineMenu"
  | "dragToMove"
  | "turnInto"
  | "removeLine"
  | "linesPicked"
  | "todo.tick"
  | "todo.untick"
  | "canvas.empty"
  | "canvas.hint"
  | "canvas.undo"
  | "botCursor"
  | "askBot"
  | "botSwitch"
  | "botWorking"
  | "botDone"
  | "botLines"
  | "lineUnit"
  | "undo"
  | "historyNone"
  | "errand.wrote"
  | `history.${"new" | "changed" | "gone" | "restored" | "for" | "fold" | "unfold" | "working" | "name" | "namePlaceholder" | "restoreTree" | "revertAuthor" | "restoredToast" | "revertedToast"}`
  | "restoreVersion";
