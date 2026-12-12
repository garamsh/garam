# ADR 0075: A chat message carries files the daemon keeps and puts in the Bot's workspace for its task

> Status: accepted
> Date: 2026-12-12

## Context

The desktop's chat lets the owner attach files to a message, and its core keeps them (garam#2533). A Bot's task could not read them: a message reaches the daemon as text of at most 1 MiB, and no interface carried a file to the host or into the Bot's workspace. The owner's files are as large as 10 MiB each and 25 MiB in all.

The alternatives were to chunk the files over several calls before the message, which leaves a window where files exist with no message and a message must wait for files of another call; to have the host child write the files itself, which interface 7 does not allow, since its reach into a workspace is 64 KiB of token files under one directory and a release may not widen it (REACH-1); and to put the bytes in the inbox file, which is text the host reads whole and the harness is given as its input.

## Decision

1. **A message carries its files.** Interface 12 release 0.12.0 adds `files` to the body that gives a message (MSG-10): at most 10, each at most 10 MiB and all at most 25 MiB, each with a name, a media type and its bytes in base64. They go in the same `PUT` as the content, so a message is never held before its files. That one route's body is read up to 36 MiB; every other route keeps 1 MiB (T-7).
2. **A name is one path component.** MSG-10 refuses a name that is empty, over 255 bytes, invalid UTF-8, `.` or `..`, or holds a separator, a control character or a format character, and a name two files of a message share. The daemon keeps each file under its position in a directory of the message, so no name a client gave is a path of the state directory, and a refused message is not held. A refusal names a file's position and never its name or content.
3. **The daemon holds the bytes on disk.** It writes them under `attachments/<bot>/<message>/` of its state directory, mode 0600 in a 0700 directory, before the message reaches the inbox, so a restart does not lose a message's files, and drops them when the message's task is done, the message is taken or its Bot is deleted. A start sweeps the files of a message it no longer holds, and a write cut short leaves nothing.
4. **The host asks the daemon to put them in the workspace.** Interface 9 release 0.5.0 adds `PUT .../bots/{name}/messages/{message}/files` (FILES-1 to FILES-4). The daemon writes each file at `/workspace/attachments/<message>/<name>` in the home of the Bot's first attachment's workspace through interface 3's `WriteFile`, which is to follow no link at any component of the path (FILE-3; the naru Machine provider does not until naru#455, and there a planted link is followed) and creates the directories, and answers each file's path and size. The call is repeatable and answers none, with no workspace needed, for a message without files. The host reads a server's 404 as none, gives no task while the call fails, ends the message rejected where the Bot has no workspace (`no_home`), and tells the harness in the task's input where each file is. Interface 2 and the adapters do not change.

## Consequences

A Bot's code reads a file as an ordinary file of its workspace. The daemon holds up to 25 MiB per message on its disk until the message's task is done, and a client that never takes a message keeps its files until its Bot is deleted. The files in the workspace are the Bot's own after the call: nothing removes them, and the workspace's volume bounds them, so a Bot given many messages with files fills its volume until its owner clears it. The harness's own account can read what it is given, and a harness may change or remove a file. The daemon holds its lock while it keeps or reads a message's files, and the call writes them again each time the host gives the task. A daemon of an earlier release drops `files` as an unknown member, which a client avoids by reading interface 12's release first (VER-3).

## Signs the decision was wrong

Messages commonly carry files near the bounds and the 36 MiB body or the daemon's lock held while a message is kept stalls the API; the volume fills with files no one reads and the daemon must remove them; or a cluster's host needs files and a second path to them is built beside this one.
