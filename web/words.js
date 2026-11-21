// Drift: the interface's words, looked up with t(), and the labels for the
// values the server sends (genders, auras, knock settings, report reasons).
// Kept apart so the copy reads as one voice and is reviewed in one place.

const WORDS = {
  heroA: 'Walk in.', heroB: 'Say hi.', heroC: 'Leave no trace.',
  heroP: 'Make a card, step into the room and talk to whoever is up right now. Everyone wears their face; a member\'s real photo shows only once you both choose to get closer.',
  point1: 'No email, no phone number, no download',
  point2: 'Real photos only when you both say so',
  point3: 'Your card and chats disappear when you leave',
  hereNow: 'here now',
  makeCard: 'Make your card',
  name: 'Name', namePh: 'What should people call you?',
  age: 'Age', gender: 'I am', tags: 'Here to',
  location: 'Location', locationPh: 'City, optional',
  about: 'About', aboutPh: 'One line about you (optional)',
  photo: 'Add a photo', photoHint: 'Optional. Shown only to people you both choose to get closer to.',
  enter: 'Enter the room',
  fine: 'Adults 18+ only. Kink-friendly, consent first: block or report anyone, any time. Reports are read by real people.',
  email: 'Email', password: 'Password', signIn: 'Sign in', back: 'Back',
  room: 'The Room', lastLines: 'Only the last 20 lines are kept',
  sayRoom: 'Say something to the room...', send: 'Send', sendPhoto: 'Send a photo',
  people: 'Here now', chats: 'Chats',
  knock: 'Knock', open: 'Open chat', leave: 'Leave', you: 'you',
  noKnocks: 'Not taking knocks', membersKnock: 'Takes knocks from members',
  nobody: 'Nobody matches right now. People drift in all night, check back in a minute.',
  noChats: 'No chats yet. Knock on someone in Here now to start one.',
  pickChat: 'Pick a chat on the left.',
  knockTitle: 'Knock on {name}',
  knockHelp: 'Your first message is a knock. Make it count: you get one until they reply.',
  knockPh: 'Write your knock...',
  knockSent: 'Knock sent', knockSentTo: 'You knocked on {name}',
  knockWait: 'You can write more once {name} replies.',
  knockIn: '{name} knocked',
  knockedAfterName: 'knocked',
  knockInHelp: 'Reply below to start talking.',
  replyPh: 'Reply to open the door...',
  msgPh: 'Message...',
  doorOpen: 'The door is open. Get closer when you both want to.',
  gone: '{name} left. This chat ends when either of you leaves.',
  ended: '{name} left. This chat has ended.',
  mentioned: '{name} mentioned you in the room',
  newLines: '{n} new messages', newLine: '1 new message',
  knocksWaiting: '{n} knocks waiting', seeAll: 'See all', answerNewest: 'Answer newest', knocked: 'Knocked', later: 'Later',
  decline: 'Decline', declined: '{name} passed on this chat.', declinedHelp: 'No hard feelings. Plenty of people are up tonight.',
  answer: 'Answer', stateBug: 'State bug: {move}',
  gif: 'GIF', gifPlay: 'Play', gifPause: 'Pause', gifTitle: 'Send a GIF or photo', recent: 'Recent', gifs: 'GIFs',
  gifSearch: 'Search GIFs', upload: 'Upload', more: 'More', mention: 'Mention',
  noRecents: 'Photos and GIFs you send land here, so you can send them again in one tap.',
  gifOff: 'GIF search is not switched on for this server yet. Upload your own, or pick from Recent.',
  gifNone: 'No GIFs for that. Try another word.',
  clearRecents: 'Clear recents', viewCard: 'View card',
  sounds: 'Sounds', soundsOn: 'Notification sounds', roomSounds: 'Room chatter',
  roomSoundsHelp: 'A soft blip for every room message. Mentions always chime.',
  vibrate: 'Vibrate on phones',
  knockSounds: 'Knocks', knockSoundsHelp: 'The wooden rap when someone knocks or wants to get closer. The tray still shows them.',
  block: 'Block', blockName: 'Block {name}', report: 'Report', reportPhoto: 'Report photo', remove: 'Remove', close: 'Close',
  reportTitle: 'Report', reportHelp: 'What is wrong? A moderator will see exactly what you saw.',
  note: 'Anything else (optional)', submit: 'Send report', reported: 'Thanks. A moderator will look at it.',
  reportFailed: 'Your report was not sent. {why} Your answers are still here.',
  blocked: 'Blocked. You will not see each other. You can undo this in your card.',
  blockedPeople: 'Blocked people', noBlocked: 'You have not blocked anyone.',
  unblock: 'Unblock', unblocked: '{name} is unblocked.', undo: 'Undo',
  editCard: 'Edit your card', save: 'Save', saved: 'Saved',
  settingFailed: 'Not saved. {why} Your old choice is back.',
  changePhoto: 'Change photo', removePhoto: 'Remove photo',
  filtered: 'filtered',
  desk: 'Control panel', reports: 'Reports', words: 'Banned words', audit: 'Audit log',
  backToChat: 'Back to chat',
  wordHelp: 'Changes reach every live chat within a second. Mask hides the word, Block stops the whole message.',
  wordPh: 'Word or phrase', addWord: 'Add word', mask: 'Mask', blockWord: 'Block',
  wordEmpty: 'Type a word or phrase first.', phraseMask: 'A phrase can only be blocked. Choose Block, or type one word.',
  wordAdded: '"{word}" added.', wordRemoved: '"{word}" removed. Add it again if that was a mistake.',
  noWords: 'No banned words yet. Add one above.',
  queueEmpty: 'Nothing waiting. Quiet night.',
  dismiss: 'Dismiss', kick: 'Kick', mute30: 'Mute 30 min', ban24: 'Ban 24h', banIP: 'Ban 24h + network',
  kicked: '{name} was removed from the chat. They can come back.', muted: '{name} is muted for 30 minutes.',
  banned: '{name} is banned for 24 hours.', unbanned: '{name} is no longer banned.',
  unmute: 'Unmute', unmuted: '{name} can write again.', mutedUntil: 'Muted until {time}',
  messageRemoved: 'Message removed.', photoRemoved: 'Photo removed.',
  reportDismissed: 'Report dismissed.', reportsDismissed: '{n} reports dismissed.',
  banTitle: 'Ban {name} for 24 hours?',
  banHelp: 'They leave the chat now and cannot come back for 24 hours. You can undo this from the audit log.',
  banIPHelp: 'They leave the chat now. For 24 hours they cannot come back, and nobody on the same internet connection can join either. You can undo the account ban from the audit log.',
  banConfirm: 'Ban {name}', banIPConfirm: 'Ban {name} and network',
  unban: 'Unban', loadFailed: 'Could not load {what}. {why}', tryAgain: 'Try again', loading: 'Loading {what}...',
  reconnecting: 'Reconnecting...',
  offline: 'Offline. Trying to reconnect...', tryNow: 'Try now',
  leftRoom: 'You left the room.',
  welcomeBack: 'Welcome back, {name}', continueAs: 'Continue as {name}',
  pastChat: 'Past chat', pastEnded: 'This chat has ended.', knockAgain: 'Knock again',
  elsewhere: 'Drift is open in another tab.', useHere: 'Use here', photoFailed: 'Your photo was saved, but the preview did not load.',
  tapToView: 'Tap to view',
  onceSealed: 'Photo, view once', onceTap: 'Tap to open', onceSent: 'Sent', onceOpened: 'Opened', onceOpening: 'Opening...',
  markedName: 'Marked with your name', secondsLeft: '{n} seconds',
  holdToView: 'Press and hold to view', holdTag: 'Hold to view', curtain: 'Hidden while you are away',
  captured: '{name} may have taken a screenshot of your photo',
  sendPhotoBtn: 'Send photo', sendTo: 'Send to {name}', sendToRoom: 'Send to the room', cancel: 'Cancel',
  blurFaces: 'Blur faces', viewOnce: 'View once',
  onceHelp: 'They can open it one time. Screenshots can\'t be blocked on the web, so every copy carries their name.',
  findingFaces: 'Finding faces...', facesBlurred: '{n} faces blurred. Check nothing was missed.',
  faceBlurred: '1 face blurred. Check nothing was missed.', noFaces: 'No faces found.',
  blurWhole: 'Blur the whole photo', wholeBlurred: 'Whole photo blurred.',
  reconsiderTitle: 'Send this as it is?', reconsiderHelp: 'Some of these words can land badly. They will be masked if you send it anyway.',
  edit: 'Edit', sendAnyway: 'Send anyway',
  reportThanks: 'A moderator acted on your report. Thank you.',
  ladder: 'Getting closer', stepFace: 'Face', stepTalk: 'Talk', stepPhotos: 'Photos',
  closer: 'Get closer', closerAccept: 'Get closer too', closerWaiting: 'Waiting for {name}. Your ask stays until they answer.',
  closerAsked: '{name} wants to get closer', closeDone: 'Photos are open',
  closeBanner: 'You both chose to get closer. Photos are open.',
  talkedBefore: 'You talked {when}, {n} messages', talkedBeforeOne: 'You talked {when}, one message',
  sharedTags: 'You are both into {tags}',
  selfNote: 'Note to self', selfNotePh: 'What you talked about, for next time', selfNoteHelp: 'Only you see this, on this device.',
  tomorrow: 'Pick this up tomorrow', tomorrowMine: 'You said you would pick this up tomorrow.',
  tomorrowTheirs: '{name} would like to pick this up tomorrow.', meToo: 'Me too',
  tomorrowSaved: 'Saved. You will hear when {name} is here.', promiseHere: '{name} is here. You said you would pick it up.',
  pickUp: 'pick up',
  letter: 'Write a letter', letterHelp: 'A letter takes a few hours to arrive. One at a time.',
  letterPh: 'Dear {name},', letterSend: 'Send letter', letterSent: 'Your letter is on its way. It arrives around {time}.',
  letterRefused: 'Not sent. {why}', noAnswer: 'Drift did not answer. Your words are still here. Try again.',
  letterIn: 'A letter from {name} arrived', letters: 'Letters', noLetters: 'No letters yet.',
  opener: 'Need an opener?',
  plain: 'Keep it plain', glowOn: 'Bring back the glow',
  aura: 'Aura', auraHelp: 'A soft glow around your face. Anyone can pick any colour.',
  knocksFrom: 'Who can knock', hideGender: 'Hide my gender from strangers',
  hideGenderHelp: 'People see it once you are talking.',
  seoTitle: 'Free chat with strangers',
  seoP: 'Drift is a free chat room for meeting strangers: random chat without registration, on your phone or laptop. Looking for an Omegle alternative or a Y99 alternative? Walk in, make a card and say hi. Drift is not affiliated with either.',
};

export const GENDERS = { female: 'Woman', male: 'Man', 'non-binary': 'Non-binary', femboy: 'Femboy', couple: 'Couple', other: 'Other' };
export const AURAS = { '': 'None', ember: 'Ember', rose: 'Rose', lantern: 'Lantern', peach: 'Peach', dusk: 'Dusk', sea: 'Sea' };
export const KNOCKS = { anyone: 'Anyone', members: 'Members only', nobody: 'Nobody for now' };
export const REASONS = { spam: 'Spam', harassment: 'Harassment', nudity: 'Nudity', violence: 'Violence', hate: 'Hate', underage: 'Under 18', scam: 'Scam', other: 'Other' };

export const KINDS = { guest: 'Guest', member: 'Member' };
export const STAFF_ROLES = { moderator: 'Moderator', admin: 'Admin' };
export const AUDIT_ACTIONS = {
  remove_message: 'Removed message', remove_media: 'Removed photo', kick: 'Kicked', mute: 'Muted', unmute: 'Unmuted', ban: 'Banned', unban: 'Unbanned',
  set_role: 'Changed role', add_word: 'Added word', remove_word: 'Removed word', dismiss_report: 'Dismissed report',
  auto_hide: 'Hidden by reports', view_media: 'Opened photo',
};

// t is the string for key, with {name}-style placeholders filled from vars.
export const t = (key, vars = {}) => (WORDS[key] ?? key).replace(/\{(\w+)\}/g, (_, k) => vars[k] ?? '');

export const genderLabel = (g) => GENDERS[g] ?? g;

// asSentence turns a server error ("you cannot moderate yourself") into a
// sentence people can read on its own.
export const asSentence = (text) => {
  const s = String(text || '').trim();
  if (!s) return '';
  return `${s[0].toUpperCase()}${s.slice(1)}${/[.!?]$/.test(s) ? '' : '.'}`;
};

// genderAge reads "Woman, 25", or "25" for someone who hides their gender.
export const genderAge = (person) => [genderLabel(person.gender), person.age].filter(Boolean).join(', ');
