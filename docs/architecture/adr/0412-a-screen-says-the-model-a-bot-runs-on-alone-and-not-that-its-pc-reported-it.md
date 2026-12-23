# ADR 0412: a screen says the model a bot runs on alone, and not that its PC reported it

> Status: accepted; supersedes in part ADR-0394 decision 19
> Date: 2026-12-23

## Context

ADR-0394 decision 19 has the list of bots, the profile and the screen a
message is written on show the company and the model, and say of a PC's
bot that the PC reports it. The two apps drew them joined by a middle
dot, with a second line under a profile's. The owner decided on
2026-12-23 that a screen holds what there is to do now and its buttons,
and says nothing of how the product works.

## Decision

A screen says the AI a bot runs on as its model alone, and as the
engine's own choice, by the engine's name, where no model is set. No
screen says the company, or that the PC reported it or when.

The API and the record are unchanged: what a PC reports is still told
apart from what a declaration says, and garam still decides nothing by
it. The rest of decision 19 stands.

## Consequences

The bot lists, the profiles and a chat's message box are shorter. A
reader is no longer told on screen that a PC's model is the PC's own
word, nor which company runs a model whose name does not say it.

## Signs the decision was wrong

A person or an administrator needs the company of a bot's AI and cannot
tell it from the model's name, or acts on a PC's report as though garam
had checked it.
