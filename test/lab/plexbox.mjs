// Runs inside the container beside the lab copy, see plexBeside() in test/lab.mjs: the pretend Plex, reachable by name on port 32400.
// A line on stdin is an account that typed the code it was given: "eve K7QF". Each line of the answer is one request that came, as JSON.
import net from 'node:net'; import readline from 'node:readline'; import {plex} from '../../tools/devhost/plex.mjs';
const p = await plex(JSON.parse(process.argv[2])), port = Number(new URL(p.url).port); let told = 0;
net.createServer(s => { const o = net.connect(port, '127.0.0.1'); s.pipe(o); o.pipe(s); for (const x of [s, o]) x.on('error', () => { s.destroy(); o.destroy(); }); }).listen(32400, () => console.log('ready'));
setInterval(() => { for (; told < p.requests.length; told++) console.log(JSON.stringify(p.requests[told])); }, 100);
readline.createInterface({input: process.stdin}).on('line', l => p.type(...l.split(' '))).on('close', () => process.exit());
