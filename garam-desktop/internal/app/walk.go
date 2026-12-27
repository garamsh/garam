package app

// Walk is the event that says a side button of the mouse asked for the
// screen before, with -1, or the one after, with 1. It is sent where
// the web view gives the page no such press. frontend/src/core/place.ts
// spells it too.
const Walk = "history:walk"
