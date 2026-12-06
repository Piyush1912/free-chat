// Drift: redraws that travel up the import graph. Screens and panes are
// drawn by modules near the top (room/shell.js, room/chats.js, enter.js),
// while the code that changes what they show sits lower: a photo that
// finished loading, a marker added to a chat, a setting saved in a sheet,
// a session that ended. Importing the drawer from there would close an
// import cycle, so app.js registers each drawer here once at boot and
// lower modules call these names. Modules that can import a drawer
// directly do so; nothing else lives here.

const drawers = {};

export function registerDrawers(fns) {
  Object.assign(drawers, fns);
}

export const renderEnter = (message) => drawers.renderEnter(message);
export const renderSignedIn = () => drawers.renderSignedIn();
export const renderSide = () => drawers.renderSide();
export const redrawChatsSoon = () => drawers.redrawChatsSoon();
export const refreshPerson = (id) => drawers.refreshPerson(id);
export const refreshHereCount = () => drawers.refreshHereCount();
// The desk loads only when staff open it, and registers itself then; until
// that, there is no desk to refresh.
export const refreshDeskPeople = () => drawers.refreshDeskPeople?.();
