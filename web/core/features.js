// Drift: feature flags. Each message highlight, and the privacy curtain,
// turns on or off here, in one place, so trying a look is a one-line change.

// A room full of per-person colours, my lines and mentions of me at once
// was hard to read, so auras on messages are off for now; faces and cards
// keep their aura either way.
export const FEATURES = Object.freeze({
  messageAuras: false, // a sender's aura tints their room lines and private bubbles
  myLines: true,       // my own room lines get the amber band
  mentionLines: true,  // room lines that @mention me get the light band
  privacyCurtain: true, // private chats hide while the window is out of focus or the mouse is outside it
});

// messageAura is the aura a message shows: the sender's, while the flag is on.
export const messageAura = (person) => (FEATURES.messageAuras && person?.aura) || null;
