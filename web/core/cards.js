// Drift: hello's people list in its short form (internal/chat/protocol.go,
// compactCard): each card is an array in a fixed order, which made a
// newcomer's hello less than half the size. cardFromCompact turns one back
// into the same Card object presence frames carry.

const MEMBER = 1;
const HAS_PHOTO = 2;
const MODERATOR = 4;
const ADMIN = 8;

const roleOf = (flags) => {
  if (flags & ADMIN) return 'admin';
  if (flags & MODERATOR) return 'moderator';
  return 'user';
};

// cardFromCompact rebuilds a Card. Fields the server leaves out of a Card
// when empty (gender when hidden, about, location, country, has_photo,
// online_since, knocks_from) stay absent here too.
export function cardFromCompact(a) {
  const [id, name, gender, age, onlineSince, avatarURL, tier, flags, tags = null, about, location, country, knocksFrom] = a;
  const card = { id, kind: flags & MEMBER ? 'member' : 'guest', role: roleOf(flags), name, age, tags, avatar_url: avatarURL, avatar_tier: tier };
  if (gender) card.gender = gender;
  if (onlineSince) card.online_since = onlineSince;
  if (flags & HAS_PHOTO) card.has_photo = true;
  if (about) card.about = about;
  if (location) card.location = location;
  if (country) card.country = country;
  if (knocksFrom) card.knocks_from = knocksFrom;
  return card;
}
