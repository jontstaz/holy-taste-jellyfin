// Refreshes testdata/shows and testdata/movies from a lab HolyArrs. Public details of well-known titles only.
//   node tools/devhost/fetch-shows.mjs              every show again, from copy 0 (node tools/lab/lab.mjs up 0)
//   node tools/devhost/fetch-shows.mjs movies [n]   the movies that aren't there yet, from copy n, one at a time. It only reads
import fs from 'node:fs'; import {session} from '../lab/lab.mjs';
/** Descriptions belong to whoever wrote them, so a made-up one of the same length stands in, out of the title's themes. */
const blurb = d => { const l = d.keywords?.length > 3 ? d.keywords : [...d.genres ?? [], ...d.keywords ?? [], 'people', 'places']; let t = `A stand-in for what ${d.name} is about.`;
  for (let i = 0; t.length < (d.overview ?? '').length; i += 4) t += ` ${['Here it would mention', 'There is more to say on', 'Then come'][i / 4 % 3]} ${[0, 1, 2, 3].map(k => l[(i + k) % l.length]).join(', ')}.`; return t; };
// By TMDB number, because many movies share a name. The first two are whole film series.
const M = {
  matrix: '603 The Matrix|604 The Matrix Reloaded|605 The Matrix Revolutions|624860 The Matrix Resurrections',
  future: '105 Back to the Future|165 Back to the Future Part II|196 Back to the Future Part III',
  robots: '10681 WALL·E|10386 The Iron Giant|78 Blade Runner|335984 Blade Runner 2049|264660 Ex Machina|2048 I, Robot|644 A.I. Artificial Intelligence|218 The Terminator|280 Terminator 2: Judgment Day|5548 RoboCop|177572 Big Hero 6|198184 Chappie|2605 Short Circuit|1184918 The Wild Robot',
  space: '157336 Interstellar|62 2001: A Space Odyssey|348 Alien|679 Aliens|11 Star Wars|13475 Star Trek|154 Star Trek II: The Wrath of Khan|286217 The Martian|568 Apollo 13|49047 Gravity|17431 Moon|926 Galaxy Quest|118340 Guardians of the Galaxy|686 Contact|329865 Arrival|16320 Serenity|1272 Sunshine|18 The Fifth Element|5491 Battlefield Earth',
  crime: '238 The Godfather|240 The Godfather Part II|769 GoodFellas|680 Pulp Fiction|949 Heat|807 Se7en|1949 Zodiac|829 Chinatown|546554 Knives Out|392044 Murder on the Orient Express|210577 Gone Girl|275 Fargo|2118 L.A. Confidential|500 Reservoir Dogs|274 The Silence of the Lambs|567 Rear Window|11423 Memories of Murder|10528 Sherlock Holmes|146233 Prisoners|505026 Death on the Nile|945729 A Haunting in Venice|661374 Glass Onion: A Knives Out Mystery|15196 Clue|5279 Gosford Park|4638 Hot Fuzz|963 The Maltese Falcon|497582 Enola Holmes',
  spies: '36557 Casino Royale|2501 The Bourne Identity|49517 Tinker Tailor Soldier Spy|296098 Bridge of Spies|954 Mission: Impossible|213 North by Northwest|341013 Atomic Blonde|97630 Zero Dark Thirty|612 Munich|238713 Spy',
  children: '862 Toy Story|12 Finding Nemo|129 Spirited Away|269149 Zootopia|354912 Coco|378236 The Emoji Movie|601 E.T. the Extra-Terrestrial|771 Home Alone|324857 Spider-Man: Into the Spider-Verse|149 Akira|718789 Lightyear',
  family: '773 Little Miss Sunshine|9428 The Royal Tenenbaums|788 Mrs. Doubtfire|55721 Bridesmaids|639 When Harry Met Sally...|137 Groundhog Day|115 The Big Lebowski|1542 Office Space|9377 Ferris Bueller\'s Day Off|813 Airplane!',
  others: '1396 Mirror|13155 Return to Oz|278 The Shawshank Redemption|424 Schindler\'s List|497 The Green Mile|155 The Dark Knight|120 The Lord of the Rings: The Fellowship of the Ring|314 Catwoman',
  soon: '99000001 The Quiet Orbit'}; // made up by hand: the only one that isn't out yet
if (process.argv[2] === 'movies') {
  const s = await session(process.argv[3] ?? 0), groups = {}; fs.mkdirSync('testdata/movies', {recursive: true});
  const brief = x => ({tmdb_id: String(x.tmdb_id), kind: 'movie', name: x.name, year: x.year, poster: x.poster, backdrop: x.backdrop, genres: x.genres ?? []});
  for (const [g, l] of Object.entries(M)) for (const [, id, name] of l.split('|').map(x => x.match(/^(\d+) (.*)$/))) {
    const file = `testdata/movies/${id}.json`; (groups[g] ??= []).push('m' + id); if (fs.existsSync(file)) continue;
    const {status, body: d} = await s('GET', '/metadata/movie/' + id); await new Promise(r => setTimeout(r, 300)); if (status !== 200 || d.partial) { console.log('left out', name, status); continue; }
    fs.writeFileSync(file, JSON.stringify({tmdb_id: id, kind: 'movie', name: d.name, year: d.year, overview: blurb(d), poster: d.poster, backdrop: d.backdrop, genres: d.genres ?? [], keywords: d.keywords ?? [], runtime_minutes: d.runtime_minutes, status: d.status, score: d.score, votes: d.votes, in_library: false, never_add: false,
      ...(d.collection && {collection: {id: d.collection.id, name: d.collection.name, parts: d.collection.parts.map(brief)}}), similar: (d.similar ?? []).filter(x => x.kind === 'movie').map(brief)}, null, 1)); if (d.name !== name) console.log('named', name, '->', d.name, d.year);
  }
  fs.writeFileSync('testdata/movie-groups.json', JSON.stringify(groups, null, 1)); console.log(Object.entries(groups).map(([g, l]) => g + ' ' + l.length).join(', ')); process.exit();
}
const G = {
  spies: "Homeland|The Americans|Alias|Chuck|Killing Eve|Tom Clancy's Jack Ryan|The Blacklist|Burn Notice|Quantico|Spooks|Nikita|Covert Affairs|The Little Drummer Girl|Counterpart",
  space: 'Battlestar Galactica|Star Trek: Voyager|Star Trek: Discovery|The Mandalorian|Babylon 5|Lost in Space|For All Mankind|Farscape|Star Trek: Strange New Worlds|Red Dwarf|Dark Matter|Killjoys|Raised by Wolves|Star Trek: Picard',
  detectives: "Agatha Christie's Poirot|Midsomer Murders|Agatha Christie's Marple|Father Brown|Death in Paradise|Columbo|Murder, She Wrote|Monk|Endeavour|Only Murders in the Building|Grantchester|Vera|Elementary|Castle",
  sitcoms: "Friends|Seinfeld|Frasier|How I Met Your Mother|The Office|Modern Family|New Girl|Scrubs|Community|30 Rock|Cheers|Arrested Development|Two and a Half Men|That '70s Show",
  others: "Game of Thrones|Breaking Bad|The Wire|Grey's Anatomy|Downton Abbey|Vikings|The Crown|House|Outlander|Chernobyl"};
const s = await session(0), jobs = Object.entries(G).flatMap(([g, l]) => l.split('|').map(name => ({g, name}))), groups = {}; fs.mkdirSync('testdata/shows', {recursive: true});
await Promise.all(Array.from({length: 6}, async () => { for (let j; (j = jobs.shift());) try {
  const f = (await s('GET', '/shows/lookup?term=' + encodeURIComponent(j.name))).body.shows, hit = f.find(x => x.name === j.name) ?? f[0], id = hit.ids.tmdb, d = (await s('GET', '/metadata/show/' + id)).body;
  const o = {tmdb_id: id, kind: 'show', name: d.name, year: d.year, overview: blurb(d), poster: d.poster, backdrop: d.backdrop, genres: d.genres ?? [], keywords: d.keywords ?? [], votes: d.votes, in_library: false, never_add: false,
    seasons: (d.seasons ?? []).map(x => ({number: x.number, episode_count: x.episode_count})), similar: (d.similar ?? []).filter(x => x.kind === 'show').map(x => ({tmdb_id: String(x.tmdb_id), kind: 'show', name: x.name, year: x.year, poster: x.poster, backdrop: x.backdrop}))};
  fs.writeFileSync(`testdata/shows/${id}.json`, JSON.stringify(o, null, 1)); (groups[j.g] ??= []).push(String(id)); if (d.name !== j.name) console.log('named', j.name, '->', d.name, d.year);
} catch (e) { console.log('left out', j.name, e.message); } }));
fs.writeFileSync('testdata/groups.json', JSON.stringify(groups, null, 1)); console.log(Object.entries(groups).map(([g, l]) => g + ' ' + l.length).join(', '));
process.exit();
