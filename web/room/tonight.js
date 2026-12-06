// Drift: who Tonight lists, and in what order. Pure functions over the
// cards online, so the rules are easy to read and to test
// (docs/design/tonight/README.md, "Tonight").
//
// Tonight shows the people in your city, newest first, with the people
// whose setting turns you away moved to the end. When the city is quiet
// the country follows below it; with nobody in either, everyone online.
// People who set "Nobody right now" are left off for everyone but staff.

// QUIET is how few people in your city count as quiet.
export const QUIET = 5;

const newestFirst = (a, b) => (b.online_since || 0) - (a.online_since || 0);

// inOrder puts the newest first and those who turn me away last.
export function inOrder(cards, isRefused) {
  const sorted = cards.toSorted(newestFirst);
  return [...sorted.filter((c) => !isRefused(c)), ...sorted.filter(isRefused)];
}

// whereIAm reads my places from hello: city first, then country. One
// place is the country alone (the city was not known).
export function whereIAm(places, country) {
  const list = places || [];
  if (list.length >= 2) return { city: list[0].name, countryName: list[1].name, country };
  return { city: '', countryName: list[0]?.name || '', country };
}

// placeSections splits the cards into the sections Tonight shows, not yet
// in order, and names the place the first one is about. Each section is
// { key, people }; key is city, country or all. Cards without a city (an
// older server) make the country the place, so the heading never names a
// city it did not check.
function placeSections(cards, where, showHidden) {
  const listed = cards.filter((c) => showHidden || c.knocks_from !== 'nobody');
  const hasCities = Boolean(where.city) && listed.some((c) => c.city);
  if (!hasCities && !where.country) return { place: '', sections: [{ key: 'all', people: listed }] };
  const place = hasCities ? where.city : where.countryName;
  const city = hasCities ? listed.filter((c) => c.city === where.city) : listed.filter((c) => c.country === where.country);
  const sections = [{ key: 'city', people: city }];
  if (city.length >= QUIET) return { place, sections };
  const country = hasCities ? listed.filter((c) => c.country === where.country && c.city !== where.city) : [];
  if (country.length) sections.push({ key: 'country', people: country });
  if (!city.length && !country.length && listed.length) sections.push({ key: 'all', people: listed });
  return { place, sections };
}

// tonightList is what Tonight shows: the sections, each in order.
export function tonightList(cards, where, { isRefused, showHidden }) {
  const { place, sections } = placeSections(cards, where, showHidden);
  return { place, sections: sections.map((x) => ({ key: x.key, people: inOrder(x.people, isRefused) })) };
}

// hereCount is how many Tonight counts as here now, me included: the
// first section, or everyone when there is no place. It skips the sort,
// since presence calls it on every change.
export function hereCount(cards, where, showHidden) {
  const first = placeSections(cards, where, showHidden).sections[0];
  return (first.key === 'all' ? cards.length : first.people.length) + 1;
}

// localHour names a UTC hour of today in the reader's own clock ("9 PM").
// now is passed in so tests can pin the day.
export function localHour(utcHour, now, locale) {
  const at = new Date(now);
  at.setUTCHours(utcHour, 0, 0, 0);
  return at.toLocaleTimeString(locale, { hour: 'numeric' });
}

// busyHours is the busy-hours line's facts: the place and the window in
// local time, or null when the server has no week of data for any of my
// places (it then sends no busy at all).
export function busyHours(busy, places, now, locale) {
  const place = busy && (places || []).find((p) => p.id === busy.place_id);
  if (!place) return null;
  return { place: place.name, from: localHour(busy.from_utc, now, locale), to: localHour(busy.to_utc, now, locale) };
}
